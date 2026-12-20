from __future__ import annotations

import json
from pathlib import Path
from typing import Any

import pytest

from fmind_dot.cli import app
from fmind_dot.errors import DotError
from fmind_dot.sync import merge_spec, parse_json_object, sync_configs
from tests.fakes import CliRunner


def _write_spec(directory: Path, name: str, payload: dict[str, Any]) -> Path:
    directory.mkdir(parents=True, exist_ok=True)
    path = directory / name
    path.write_text(json.dumps(payload, indent=2) + "\n", encoding="utf-8")
    return path


def test_parse_json_and_jsonc_handles_comments_commas_and_errors(tmp_path: Path) -> None:
    target = tmp_path / "settings.json"
    assert parse_json_object("   \n", target) == {}
    jsonc = (
        "// top comment\n"
        "{\n"
        '  /* block comment */ "url": "https://example.com/a//b/*c*/",\n'
        '  "escaped": "quote \\" // not a comment",\n'
        '  "arr": [1, 2,],\n'
        '  "big": 9007199254740993,\n'
        "}\n"
    )
    parsed = parse_json_object(jsonc, target, fmt="jsonc")
    assert parsed == {
        "url": "https://example.com/a//b/*c*/",
        "escaped": 'quote " // not a comment',
        "arr": [1, 2],
        "big": 9007199254740993,
    }
    with pytest.raises(DotError, match="invalid JSON"):
        parse_json_object(jsonc, target, fmt="json")
    with pytest.raises(DotError, match="unterminated block comment"):
        parse_json_object('{"a": /* unfinished', target, fmt="jsonc")
    for bad in ('{"unfinished":', "[]", "null", '"string"'):
        with pytest.raises(DotError):
            parse_json_object(bad, target, fmt="jsonc")


def test_merge_spec_precedence_path_tokens_and_convergence(tmp_path: Path) -> None:
    home = tmp_path / "home with spaces"
    home.mkdir()
    spec = _write_spec(
        tmp_path / "configs",
        "sample.json",
        {
            "target": "~/.demo/settings.json",
            "mode": "0600",
            "defaults": {"model": "auto", "nested": {"keep": 1, "override": "default"}},
            "managed": {
                "nested": {"override": "managed"},
                "dir": "${path:~/.demo/bin}",
                "flag": True,
            },
        },
    )

    # Fresh merge applies defaults and managed values and expands ${path:...}.
    rendered, status = merge_spec(spec, "", home=home, os_name="linux")
    assert status == "changed"
    assert rendered is not None
    fresh = json.loads(rendered)
    assert fresh["model"] == "auto"
    assert fresh["nested"] == {"keep": 1, "override": "managed"}
    assert fresh["dir"] == str(home / ".demo/bin")

    # Host overrides on default keys survive while managed keys are enforced.
    host_tightened = json.dumps({"model": "custom", "nested": {"keep": 2, "override": "host"}})
    tight_rendered, tight_status = merge_spec(spec, host_tightened, home=home, os_name="linux")
    assert tight_status == "changed"
    assert tight_rendered is not None
    assert json.loads(tight_rendered) == {
        "model": "custom",
        "nested": {"keep": 2, "override": "managed"},
        "dir": str(home / ".demo/bin"),
        "flag": True,
    }

    # Converged host formatting survives untouched (including 64-bit integer precision).
    converged_obj = dict(reversed(fresh.items()))
    converged_obj["hostCounter"] = 9007199254740993
    host_text = json.dumps(converged_obj, indent=4)
    assert merge_spec(spec, host_text, home=home, os_name="linux") == (None, "ok")

    # Bool vs int mismatch (1 vs True) triggers an update instead of falsely converging.
    int_instead_of_bool = dict(converged_obj, flag=1)
    fixed, fixed_status = merge_spec(spec, json.dumps(int_instead_of_bool), home=home, os_name="linux")
    assert fixed_status == "changed"
    assert fixed is not None
    assert json.loads(fixed)["flag"] is True

    # Unknown placeholder tokens fail closed.
    for bad_token in ("${python3}", "${sh:~/.demo/run.py}", "${env:DEMO_PROJECT}"):
        bad_spec = _write_spec(
            tmp_path / "configs",
            "bad-token.json",
            {"target": "~/.demo/bad.json", "managed": {"val": bad_token}},
        )
        with pytest.raises(DotError, match="unknown placeholder"):
            merge_spec(bad_spec, "", home=home, os_name="linux")


def test_sync_configs_filters_permissions_symlinks_and_validation(tmp_path: Path) -> None:
    home = tmp_path / "home"
    source = tmp_path / "source"
    home.mkdir()
    _write_spec(source / "configs", "01-main.json", {"target": "~/.app/settings.json", "managed": {"a": 1}})
    _write_spec(
        source / "configs",
        "02-mac.json",
        {"target": "~/.app/mac.json", "os": "darwin", "managed": {"c": 3}},
    )

    first = sync_configs(source, home=home, os_name="linux", write=True)
    assert [(r.spec, r.status) for r in first] == [
        ("01-main.json", "changed"),
        ("02-mac.json", "skipped"),
    ]
    main_target = home / ".app/settings.json"
    assert main_target.stat().st_mode & 0o777 == 0o600
    assert main_target.parent.stat().st_mode & 0o777 == 0o700
    assert not (home / ".app/mac.json").exists()

    # Second run is converged.
    second = sync_configs(source, home=home, os_name="linux", write=True)
    assert [(r.spec, r.status) for r in second] == [
        ("01-main.json", "ok"),
        ("02-mac.json", "skipped"),
    ]

    # Mode drift on converged content is detected and repaired without rewriting JSONC bytes.
    jsonc_source = tmp_path / "jsonc-source"
    _write_spec(
        jsonc_source / "configs",
        "jsonc.json",
        {"target": "~/.app/jsonc.json", "format": "jsonc", "mode": "0600", "managed": {"k": 1}},
    )
    jsonc_target = home / ".app/jsonc.json"
    commented = '// keep me\n{\n  "k": 1,\n}\n'
    jsonc_target.write_text(commented, encoding="utf-8")
    jsonc_target.chmod(0o644)
    checked = sync_configs(jsonc_source, home=home, os_name="linux", write=False)
    assert checked[0].status == "changed"
    assert "0644 -> 0600" in checked[0].reason
    assert "0644 -> 0600" in checked[0].diff
    assert jsonc_target.stat().st_mode & 0o777 == 0o644
    repaired = sync_configs(jsonc_source, home=home, os_name="linux", write=True)
    assert repaired[0].status == "changed"
    assert jsonc_target.stat().st_mode & 0o777 == 0o600
    assert jsonc_target.read_text(encoding="utf-8") == commented
    assert sync_configs(jsonc_source, home=home, os_name="linux", write=False)[0].status == "ok"

    # Symlinked target file and symlinked ancestor directories are refused without writing outside $HOME.
    outside = tmp_path / "outside.json"
    outside.write_text("{}\n", encoding="utf-8")
    main_target.unlink()
    main_target.symlink_to(outside)
    with pytest.raises(DotError, match="refusing symlinked config file"):
        sync_configs(source, home=home, os_name="linux", write=True)
    main_target.unlink()

    outside_dir = tmp_path / "outside-dir"
    outside_dir.mkdir()
    link_source = tmp_path / "link-source"
    _write_spec(link_source / "configs", "nested.json", {"target": "~/.link/sub/cfg.json", "managed": {"x": 1}})
    (home / ".link").symlink_to(outside_dir)
    for write_flag in (False, True):
        with pytest.raises(DotError, match="refusing symlinked config directory"):
            sync_configs(link_source, home=home, os_name="linux", write=write_flag)
    assert not (outside_dir / "sub").exists()
    (home / ".link").unlink()

    (home / ".link").mkdir()
    (home / ".link/sub").symlink_to(outside_dir)
    for write_flag in (False, True):
        with pytest.raises(DotError, match="refusing symlinked config directory"):
            sync_configs(link_source, home=home, os_name="linux", write=write_flag)
    assert not (outside_dir / "cfg.json").exists()
    (home / ".link/sub").unlink()

    # Unknown and retired spec keys, invalid field types, and escaping paths fail closed.
    bad_source = tmp_path / "bad"
    for key in ("bogus", "union", "env_managed"):
        _write_spec(bad_source / "configs", "bad.json", {"target": "~/.x.json", key: {}})
        with pytest.raises(DotError, match="unknown spec keys"):
            sync_configs(bad_source, home=home, os_name="linux", write=False)
    _write_spec(bad_source / "configs", "bad.json", {"target": "~/.x.json", "os": ["darwin"]})
    with pytest.raises(DotError, match="unsupported os filter"):
        sync_configs(bad_source, home=home, os_name="linux", write=False)
    _write_spec(bad_source / "configs", "bad.json", {"target": "~/.x.json", "format": 123})
    with pytest.raises(DotError, match="unsupported config format"):
        sync_configs(bad_source, home=home, os_name="linux", write=False)
    _write_spec(bad_source / "configs", "bad.json", {"target": "~/../escape.json"})
    with pytest.raises(DotError, match="escapes home"):
        sync_configs(bad_source, home=home, os_name="linux", write=False)


def test_sync_cli_diff_check_apply_json_and_usage_errors(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    home = tmp_path / "home"
    source = tmp_path / "source"
    home.mkdir()
    monkeypatch.setenv("HOME", str(home))
    _write_spec(source / "configs", "app.json", {"target": "~/.app/config.json", "managed": {"k": "v"}})

    runner = CliRunner()
    # Conflicting flags exit 2.
    assert runner.invoke(app, ["sync", "--source", str(source), "--diff", "--json"]).exit_code == 2
    assert runner.invoke(app, ["sync", "--source", str(source), "--diff", "--quiet"]).exit_code == 2

    # --diff is read-only and prints a unified diff.
    diff_res = runner.invoke(app, ["sync", "--source", str(source), "--diff"])
    assert diff_res.exit_code == 0
    assert '+  "k": "v"' in diff_res.stdout
    assert not (home / ".app/config.json").exists()

    # --check --json reports drift and exits 1 without writing.
    chk_res = runner.invoke(app, ["sync", "--source", str(source), "--check", "--json"])
    assert chk_res.exit_code == 1
    payload = json.loads(chk_res.stdout)
    assert payload["schema"] == "dot.sync/v1"
    assert payload["changed"] is True
    assert not (home / ".app/config.json").exists()

    # Default apply writes the file; subsequent --check exits 0 and --diff is empty.
    apply_res = runner.invoke(app, ["sync", "--source", str(source)])
    assert apply_res.exit_code == 0
    assert "updated" in apply_res.stdout
    assert json.loads((home / ".app/config.json").read_text(encoding="utf-8")) == {"k": "v"}

    assert runner.invoke(app, ["sync", "--source", str(source), "--check"]).exit_code == 0
    assert runner.invoke(app, ["sync", "--source", str(source), "--diff"]).stdout == ""
    assert runner.invoke(app, ["sync", "--source", str(source), "--quiet"]).stdout == ""

    # --quiet --json trims unchanged specs while preserving the envelope.
    quiet_json = runner.invoke(app, ["sync", "--source", str(source), "--quiet", "--json"])
    assert quiet_json.exit_code == 0
    assert json.loads(quiet_json.stdout)["results"] == []
    assert json.loads(quiet_json.stdout)["changed"] is False

    # Unresolvable --source or CHEZMOI_SOURCE_DIR exits cleanly without a RuntimeError traceback.
    bad_arg = runner.invoke(app, ["sync", "--source", "~no_such_user_fmind_test/chezmoi"])
    assert bad_arg.exit_code == 2
    monkeypatch.setenv("CHEZMOI_SOURCE_DIR", "~no_such_user_fmind_test/chezmoi")
    bad_env = runner.invoke(app, ["sync", "--check"])
    assert bad_env.exit_code == 1


def test_sync_configs_manages_shell_blocks_and_validates_schema(tmp_path: Path) -> None:
    home = tmp_path / "home"
    source = tmp_path / "source"
    home.mkdir()
    (source / "configs").mkdir(parents=True)
    (source / "configs/shell.yaml").write_text(
        "- target: ~/.bashrc\n"
        "  blocks:\n"
        "    - name: top-block\n"
        "      position: top\n"
        "      body: |\n"
        '        export TOP="1"\n'
        "    - name: bottom-block\n"
        "      position: bottom\n"
        "      body: |\n"
        '        export BOTTOM="1"\n'
        "- target: ~/.zprofile\n"
        "  os: darwin\n"
        "  blocks:\n"
        "    - name: mac-only\n"
        "      position: bottom\n"
        "      body: |\n"
        '        export MAC="1"\n',
        encoding="utf-8",
    )

    bashrc = home / ".bashrc"
    bashrc.write_text("export USER_LINE=1\n", encoding="utf-8")
    bashrc.chmod(0o640)

    # Dry-run diff does not modify files.
    preview = sync_configs(source, home=home, os_name="linux", write=False)
    assert [(r.spec, r.status) for r in preview] == [
        ("shell.yaml:~/.bashrc", "changed"),
        ("shell.yaml:~/.zprofile", "skipped"),
    ]
    assert '+export TOP="1"' in preview[0].diff
    assert bashrc.read_text(encoding="utf-8") == "export USER_LINE=1\n"

    # Apply inserts top and bottom blocks while preserving existing permissions and content.
    applied = sync_configs(source, home=home, os_name="linux", write=True)
    assert [(r.spec, r.status) for r in applied] == [
        ("shell.yaml:~/.bashrc", "changed"),
        ("shell.yaml:~/.zprofile", "skipped"),
    ]
    content = bashrc.read_text(encoding="utf-8")
    assert content.index("# chezmoi: top-block") < content.index("export USER_LINE=1")
    assert content.index("export USER_LINE=1") < content.index("# chezmoi: bottom-block")
    assert bashrc.stat().st_mode & 0o777 == 0o640
    assert not (home / ".zprofile").exists()

    # Second pass converges with no changes.
    again = sync_configs(source, home=home, os_name="linux", write=True)
    assert [(r.spec, r.status) for r in again] == [
        ("shell.yaml:~/.bashrc", "ok"),
        ("shell.yaml:~/.zprofile", "skipped"),
    ]

    # Symlinked shell target fails closed.
    outside = tmp_path / "outside.sh"
    outside.write_text("# outside\n", encoding="utf-8")
    bashrc.unlink()
    bashrc.symlink_to(outside)
    with pytest.raises(DotError, match="refusing symlinked shell config file"):
        sync_configs(source, home=home, os_name="linux", write=True)
    bashrc.unlink()

    # Invalid shell.yaml fails closed.
    bad_source = tmp_path / "bad-shell"
    (bad_source / "configs").mkdir(parents=True)
    for raw in (
        "not: a-list\n",
        "- target: ~/.bashrc\n  bogus: 1\n  blocks: []\n",
        "- target: ~/.bashrc\n  blocks:\n    - name: x\n      position: middle\n      body: echo 1\n",
        "- target: ~/../escape\n  blocks:\n    - name: x\n      position: top\n      body: echo 1\n",
    ):
        (bad_source / "configs/shell.yaml").write_text(raw, encoding="utf-8")
        with pytest.raises(DotError):
            sync_configs(bad_source, home=home, os_name="linux", write=False)


def test_sync_configs_manages_skill_links_atomically_and_reports_diffs(tmp_path: Path) -> None:
    home = tmp_path / "home"
    source = tmp_path / "source"
    home.mkdir()
    (source / "configs").mkdir(parents=True)
    (source / "skills/alpha").mkdir(parents=True)
    (source / "skills/alpha/SKILL.md").write_text("# Alpha\n", encoding="utf-8")
    (source / "skills/not-a-skill").mkdir(parents=True)

    # Read-only preview reports missing skill and host links without creating anything.
    preview = sync_configs(source, home=home, os_name="linux", write=False)
    assert [(r.spec, r.status) for r in preview] == [
        ("skills/alpha", "changed"),
        ("skills/.gemini", "changed"),
    ]
    assert "+ symlink ~/.agents/skills/alpha ->" in preview[0].diff
    assert "+ symlink ~/.gemini/config/skills -> ../../.agents/skills" in preview[1].diff
    assert not (home / ".agents").exists()
    assert not (home / ".gemini").exists()

    # Apply creates the skill link and host link with private ~/.gemini/config parents.
    applied = sync_configs(source, home=home, os_name="linux", write=True)
    assert [(r.spec, r.status) for r in applied] == [
        ("skills/alpha", "changed"),
        ("skills/.gemini", "changed"),
    ]
    assert (home / ".agents/skills/alpha").readlink() == (source / "skills/alpha").resolve()
    assert not (home / ".agents/skills/not-a-skill").exists()
    assert (home / ".gemini/config/skills").readlink() == Path("../../.agents/skills")
    assert (home / ".gemini/config").stat().st_mode & 0o777 == 0o700

    # Second run converges.
    again = sync_configs(source, home=home, os_name="linux", write=True)
    assert [(r.spec, r.status) for r in again] == [
        ("skills/alpha", "ok"),
        ("skills/.gemini", "ok"),
    ]

    # Conflict on a later link fails before mutating earlier missing links or retired links.
    (source / "skills/beta").mkdir(parents=True)
    (source / "skills/beta/SKILL.md").write_text("# Beta\n", encoding="utf-8")
    retired_link = home / ".agents/skills/retired"
    retired_link.symlink_to((source / "skills/retired").resolve(), target_is_directory=True)
    foreign_dangling = home / ".agents/skills/foreign-dangling"
    foreign_dangling.symlink_to(tmp_path / "elsewhere/missing", target_is_directory=True)
    (home / ".gemini/config/skills").unlink()
    (home / ".gemini/config/skills").mkdir()
    with pytest.raises(DotError, match=r"~/\.gemini/config/skills already exists"):
        sync_configs(source, home=home, os_name="linux", write=True)
    assert not (home / ".agents/skills/beta").exists()
    assert retired_link.is_symlink()
    assert foreign_dangling.is_symlink()

    # Once the host link conflict is resolved, retired self-owned links are pruned while foreign dangling links stay.
    (home / ".gemini/config/skills").rmdir()
    pruned = sync_configs(source, home=home, os_name="linux", write=True)
    assert any(
        r.spec == "skills/retired" and r.status == "changed" and r.reason == "removed retired link" for r in pruned
    )
    assert not retired_link.is_symlink()
    assert foreign_dangling.is_symlink()


def test_sync_remove_keys_and_skip_hooks_for_non_default_source(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    home = tmp_path / "home"
    home.mkdir()
    monkeypatch.setenv("HOME", str(home))
    source = tmp_path / "sandbox"
    (source / "configs").mkdir(parents=True)
    (source / "dot_agents/supagents").mkdir(parents=True)
    (source / "dot_agents/supagents/fmind-review-code.md").write_text("# Code\n", encoding="utf-8")
    (source / "configs/app.json").write_text(
        json.dumps({"target": "~/.config/app.json", "remove": ["legacy"], "managed": {"ok": True}}),
        encoding="utf-8",
    )
    target = home / ".config/app.json"
    target.parent.mkdir(parents=True)
    target.write_text(json.dumps({"legacy": 1, "keep": "yes"}), encoding="utf-8")

    calls: list[object] = []
    monkeypatch.setattr("fmind_dot.sync.sync_workstation_hooks", lambda *a, **kw: calls.append((a, kw)) or [])
    res = sync_configs(source, home=home, os_name="linux", write=True)
    assert json.loads(target.read_text(encoding="utf-8")) == {"keep": "yes", "ok": True}
    assert any(r.spec == "app.json" and r.status == "changed" for r in res)
    assert calls == []
    # Converges cleanly once removed key is gone.
    res_again = sync_configs(source, home=home, os_name="linux", write=True)
    assert any(r.spec == "app.json" and r.status == "ok" for r in res_again)
