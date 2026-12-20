"""CLI & Configuration Contracts

Top-level CLI entry behavior, completion protocol, and configuration precedence boundaries.
"""

from __future__ import annotations

import json
from pathlib import Path
from typing import TYPE_CHECKING

from pytest_claims import claim, record, step

if TYPE_CHECKING:
    from tests.claims.conftest import RunCli


@claim(id="CLI-ENTRY", tags=("cli", "contracts"))
def test_cli_entry_help_version_completion_and_no_color(run_dot: RunCli, clean_home: Path) -> None:
    """The `dot` CLI prints version, help, Fish completion candidates, and honors `--no-color` consistently."""
    with step("Check `--version` and root help output on stdout with zero stderr"):
        ver = run_dot("--version")
        assert ver.returncode == 0, ver.stderr
        assert ver.stdout.startswith("dot version ")
        assert ver.stderr == ""

        help_res = run_dot("--help")
        assert help_res.returncode == 0, help_res.stderr
        for subcommand in ("context", "doctor", "login", "privacy", "pull", "status", "sync", "trust"):
            assert subcommand in help_res.stdout

    with step("Verify `_DOT_COMPLETE` returns command and flag candidates"):
        top = run_dot(env={"_DOT_COMPLETE": ""})
        assert top.returncode == 0, top.stderr
        commands = sorted(line.split("\t", 1)[0] for line in top.stdout.splitlines() if line)
        assert commands == ["context", "doctor", "login", "privacy", "pull", "status", "sync", "trust"]

        sync_flags = run_dot("sync", env={"_DOT_COMPLETE": "--"})
        assert sync_flags.returncode == 0, sync_flags.stderr
        assert "--check" in sync_flags.stdout
        assert "--diff" in sync_flags.stdout

    with step("Confirm `--no-color` strips ANSI escapes even when `FORCE_COLOR` is set"):
        project = clean_home / "project"
        project.mkdir()
        plain = run_dot("--no-color", "context", "--project", str(project), env={"FORCE_COLOR": "1", "NO_COLOR": None})
        assert plain.returncode == 0, plain.stderr
        assert "\x1b[" not in plain.stdout

    record("Verified entry points, completions, and color override", subcommands=commands)


@claim(id="CLI-CONFIG", tags=("cli", "config", "security"))
def test_config_precedence_and_fail_closed_validation(run_dot: RunCli, clean_home: Path) -> None:
    """Explicit `--config` and `DOT_CONFIG_PATH` override `~/.config/dot.yaml`, invalid schemas fail closed, and config-free commands stay runnable."""
    default_cfg = clean_home / ".config/dot.yaml"
    default_cfg.parent.mkdir(parents=True, exist_ok=True)
    default_cfg.write_text("schema_version: 999\n", encoding="utf-8")

    project = clean_home / "workspace"
    project.mkdir()
    (project / "configs").mkdir()

    with step("Confirm config-free commands keep working even when `~/.config/dot.yaml` has an invalid schema"):
        ctx = run_dot("context", "--project", str(project), "--json")
        assert ctx.returncode == 0, ctx.stderr
        assert json.loads(ctx.stdout)["schema"] == "dot.context/v6"

        sync_res = run_dot("sync", "--source", str(project), "--json")
        assert sync_res.returncode == 0, sync_res.stderr
        assert json.loads(sync_res.stdout)["schema"] == "dot.sync/v1"

        privacy_res = run_dot("privacy", "--json", str(project))
        assert privacy_res.returncode == 0, privacy_res.stderr
        assert json.loads(privacy_res.stdout)["schema"] == "dot.privacy/v1"

        headroom_res = run_dot("doctor", "--headroom", "--json")
        assert headroom_res.returncode == 0, headroom_res.stderr
        assert json.loads(headroom_res.stdout)["schema"] == "dot.diagnostics/v1"

    with step("Verify config-backed commands fail closed on invalid schema, unknown keys, or missing explicit config"):
        bad_default = run_dot("status", "--json")
        assert bad_default.returncode == 1
        assert "validation error" in bad_default.stderr

        unknown_cfg = clean_home / "unknown.yaml"
        unknown_cfg.write_text("schema_version: 3\nlegacy_option: true\n", encoding="utf-8")
        bad_unknown = run_dot("-c", str(unknown_cfg), "status", "--json")
        assert bad_unknown.returncode == 1
        assert "legacy_option" in bad_unknown.stderr

        missing_cfg = clean_home / "does-not-exist.yaml"
        bad_missing = run_dot("-c", str(missing_cfg), "status", "--json")
        assert bad_missing.returncode == 1

    with step("Confirm explicit `--config` overrides `DOT_CONFIG_PATH` and `~/.config/dot.yaml`"):
        good_cfg = clean_home / "good.yaml"
        good_cfg.write_text(f"schema_version: 3\npull:\n  directories:\n    - {project}\n", encoding="utf-8")
        override = run_dot(
            "-c",
            str(good_cfg),
            "status",
            "--json",
            env={"DOT_CONFIG_PATH": str(unknown_cfg)},
        )
        assert override.returncode == 0, override.stderr
        assert json.loads(override.stdout)["schema"] == "dot.status/v1"

    record(
        "Verified precedence and fail-closed config validation",
        config_free_commands=["context", "doctor --headroom", "privacy", "sync"],
        invalid_exit_code=1,
    )
