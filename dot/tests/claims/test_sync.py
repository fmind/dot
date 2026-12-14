"""Declarative Config & Skill Sync

Black-box verification of `dot sync` JSON/JSONC merging, managed shell blocks, skill links, and fail-closed checks.
"""

from __future__ import annotations

import json
import stat
from pathlib import Path
from typing import TYPE_CHECKING

from pytest_claims import claim, record, step

if TYPE_CHECKING:
    from tests.claims.conftest import RunCli


def _write_sync_source(root: Path) -> Path:
    source = root / "source"
    configs = source / "configs"
    configs.mkdir(parents=True)
    (configs / "tool.json").write_text(
        json.dumps(
            {
                "target": "~/.config/demo/settings.json",
                "mode": "0600",
                "format": "jsonc",
                "defaults": {"theme": "light", "editor": {"tabSize": 4}},
                "managed": {"telemetry": False, "cacheDir": "${path:~/.cache/demo}"},
            },
            indent=2,
        )
        + "\n",
        encoding="utf-8",
    )
    (configs / "shell.yaml").write_text(
        "- target: ~/.profile\n"
        "  mode: '0644'\n"
        "  blocks:\n"
        "    - name: demo-env\n"
        "      position: top\n"
        "      body: export DEMO_READY=1\n",
        encoding="utf-8",
    )
    skill = source / "skills/demo-skill"
    skill.mkdir(parents=True)
    (skill / "SKILL.md").write_text(
        "---\nname: demo-skill\ndescription: Demo skill.\n---\n\n# Demo\n",
        encoding="utf-8",
    )
    return source


@claim(id="SYNC-MERGE", tags=("sync", "cli"))
def test_sync_merges_configs_shell_blocks_and_skill_links_idempotently(run_dot: RunCli, clean_home: Path) -> None:
    """`dot sync` previews drift read-only, preserves host settings during merge, installs skill links, and converges to clean."""
    source = _write_sync_source(clean_home)
    settings = clean_home / ".config/demo/settings.json"
    settings.parent.mkdir(parents=True)
    settings.write_text(
        '// host comment\n{"theme": "custom", "hostOnly": true, "telemetry": true,}\n',
        encoding="utf-8",
    )
    profile = clean_home / ".profile"
    profile.write_text("export USER_CUSTOM=1\n", encoding="utf-8")

    with step("Verify --check and --diff report drift without modifying host files"):
        check_before = run_dot("sync", "--source", str(source), "--check", "--json")
        assert check_before.returncode == 1
        before_data = json.loads(check_before.stdout)
        assert before_data["schema"] == "dot.sync/v1"
        assert before_data["changed"] is True

        diff_res = run_dot("sync", "--source", str(source), "--diff")
        assert diff_res.returncode == 0, diff_res.stderr
        assert "telemetry" in diff_res.stdout
        assert "export DEMO_READY=1" in diff_res.stdout
        assert "host comment" in settings.read_text(encoding="utf-8")

    with step("Apply sync and confirm merged JSON, shell block preservation, and skill symlinks"):
        apply_res = run_dot("sync", "--source", str(source), "--json")
        assert apply_res.returncode == 0, apply_res.stderr
        merged = json.loads(settings.read_text(encoding="utf-8"))
        assert merged["theme"] == "custom"
        assert merged["hostOnly"] is True
        assert merged["editor"] == {"tabSize": 4}
        assert merged["telemetry"] is False
        assert merged["cacheDir"] == str(clean_home / ".cache/demo")
        assert stat.S_IMODE(settings.stat().st_mode) == 0o600

        profile_text = profile.read_text(encoding="utf-8")
        assert "# chezmoi: demo-env\nexport DEMO_READY=1\n# chezmoi: end demo-env" in profile_text
        assert "export USER_CUSTOM=1" in profile_text

        skill_link = clean_home / ".agents/skills/demo-skill"
        assert skill_link.is_symlink()
        assert skill_link.readlink() == source / "skills/demo-skill"
        host_link = clean_home / ".gemini/config/skills"
        assert host_link.is_symlink()
        assert host_link.readlink() == Path("../../.agents/skills")

    with step("Verify subsequent --check passes cleanly with zero drift"):
        check_after = run_dot("sync", "--source", str(source), "--check", "--json")
        assert check_after.returncode == 0, check_after.stderr
        after_data = json.loads(check_after.stdout)
        assert after_data["changed"] is False

    record("Verified read-only preview, merge preservation, and convergence", schema="dot.sync/v1", converged=True)


@claim(id="SYNC-REFUSE", tags=("sync", "security", "cli"))
def test_sync_refuses_flag_conflicts_symlinks_collisions_and_escapes(run_dot: RunCli, clean_home: Path) -> None:
    """`dot sync` rejects conflicting flags (exit 2), path-escaping specs, symlinked targets, and foreign skill links."""
    source = _write_sync_source(clean_home)

    with step("Reject --diff combined with --json or --quiet with exit code 2"):
        for extra in ("--json", "--quiet"):
            conflict = run_dot("sync", "--source", str(source), "--diff", extra)
            assert conflict.returncode == 2

    with step("Reject specs whose target escapes HOME"):
        escape_source = clean_home / "escape-src"
        (escape_source / "configs").mkdir(parents=True)
        (escape_source / "configs/bad.json").write_text(
            json.dumps({"target": "~/../escape.json", "managed": {"a": 1}}) + "\n",
            encoding="utf-8",
        )
        escape_res = run_dot("sync", "--source", str(escape_source))
        assert escape_res.returncode == 1
        assert "escapes home directory" in escape_res.stderr

    with step("Refuse overwriting a symlinked config target"):
        outside = clean_home / "outside.json"
        outside.write_text('{"keep": true}\n', encoding="utf-8")
        target = clean_home / ".config/demo/settings.json"
        target.parent.mkdir(parents=True)
        target.symlink_to(outside)
        sym_res = run_dot("sync", "--source", str(source))
        assert sym_res.returncode == 1
        assert outside.read_text(encoding="utf-8") == '{"keep": true}\n'
        target.unlink()

    with step("Refuse overwriting a foreign skill symlink"):
        foreign = clean_home / "foreign-skill"
        foreign.mkdir()
        catalog = clean_home / ".agents/skills"
        catalog.mkdir(parents=True)
        (catalog / "demo-skill").symlink_to(foreign, target_is_directory=True)
        collision = run_dot("sync", "--source", str(source))
        assert collision.returncode == 1
        assert "belongs to another source" in collision.stderr

    record("Verified fail-closed sync rejections", flag_conflict_exit=2, boundary_refusal_exit=1)
