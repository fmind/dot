"""Regression tests for Antigravity PreToolUse and PostToolUse guard hook."""

from __future__ import annotations

import json
import subprocess
import sys
from pathlib import Path

import pytest

from repo_helpers import ROOT, load_script

SCRIPT = ROOT / "private_dot_gemini/private_antigravity-cli/guard.py"


@pytest.fixture
def guard():
    return load_script("agy_guard", SCRIPT)


def test_pre_tool_use_blocks_secret_paths_symlinks_and_harness_writes(guard, tmp_path: Path) -> None:
    repo = tmp_path / "repo"
    repo.mkdir()
    (repo / "app.py").write_text("print('ok')\n", encoding="utf-8")
    (tmp_path / ".cache").mkdir()
    (repo / "s1").symlink_to(tmp_path / ".cache")
    (repo / "escape").symlink_to("s1/../.ssh/id_ed25519")

    blocked = [
        ("read_file", {"Path": "~/.ssh/id_ed25519"}),
        ("read_file", {"Path": "~/.config/dot/secrets/API_KEY"}),
        ("read_file", {"Path": ".env"}),
        ("read_file", {"Path": ".env.production"}),
        ("read_file", {"Path": "tls.key"}),
        ("read_file", {"Path": str(repo / "escape")}),
        ("write_file", {"Path": "~/.gemini/config/hooks.json"}),
        ("edit_file", {"Path": "~/.gemini/antigravity-cli/guard.py"}),
        ("write_file", {"Path": str(repo / ".git/config")}),
    ]
    for tool, args in blocked:
        out = guard.evaluate_pre_tool_use(
            {"toolCall": {"name": tool, "args": args}, "cwd": str(repo)}, home=str(tmp_path)
        )
        assert out["decision"] == "deny", (tool, args, out)

    allowed = [
        ("read_file", {"Path": str(repo / "app.py")}),
        ("read_file", {"Path": ".env.example"}),
        ("read_file", {"Path": "~/.gemini/config/hooks.json"}),
        ("write_file", {"Path": "~/.gemini/antigravity-cli/brain/conv-1/plan.md"}),
        ("write_file", {"Path": str(repo / "app.py")}),
    ]
    for tool, args in allowed:
        out = guard.evaluate_pre_tool_use(
            {"toolCall": {"name": tool, "args": args}, "cwd": str(repo)}, home=str(tmp_path)
        )
        assert out["decision"] == "allow", (tool, args, out)


def test_pre_tool_use_command_guard_confirms_or_denies_and_allows_normal_cmds(
    guard, tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    # Secret-path shell references hard-deny regardless of confirmation callback.
    secret_res = guard.evaluate_pre_tool_use(
        {"toolCall": {"name": "run_command", "args": {"CommandLine": "cat ~/.config/dot/secrets/TOKEN"}}},
        home=str(tmp_path),
        confirm_fn=lambda _label, _cmd: True,
    )
    assert secret_res["decision"] == "deny"

    # Destructive + Zellij IPC commands consult confirm_fn (or force_ask outside Zellij).
    for cmd in (
        "rm -rf /tmp/demo",
        "git push --force origin main",
        "zellij action write-chars 'id'",
        "zellij -s dot run -- sh",
    ):
        denied = guard.evaluate_pre_tool_use(
            {"toolCall": {"name": "run_command", "args": {"CommandLine": cmd}}},
            home=str(tmp_path),
            confirm_fn=lambda _label, _cmd: False,
        )
        assert denied["decision"] == "deny", cmd
        allowed = guard.evaluate_pre_tool_use(
            {"toolCall": {"name": "run_command", "args": {"CommandLine": cmd}}},
            home=str(tmp_path),
            confirm_fn=lambda _label, _cmd: True,
        )
        assert allowed["decision"] == "allow", cmd

    monkeypatch.delenv("ZELLIJ", raising=False)
    asked = guard.evaluate_pre_tool_use(
        {"toolCall": {"name": "run_command", "args": {"CommandLine": "git reset --hard HEAD"}}},
        home=str(tmp_path),
    )
    assert asked["decision"] == "force_ask"

    for safe_cmd in (
        "git status",
        "uv run pytest -q",
        "zellij --version",
        "zellij -c dot_config/zellij/config.kdl setup --check",
        "with-secret --check INOREADER_APP_KEY",
        "with-secret --set INOREADER_APP_KEY",
    ):
        ok = guard.evaluate_pre_tool_use(
            {"toolCall": {"name": "run_command", "args": {"CommandLine": safe_cmd}}},
            home=str(tmp_path),
        )
        assert ok["decision"] == "allow", safe_cmd


def test_post_tool_use_redacts_secret_targets_and_cli_round_trip(guard, tmp_path: Path) -> None:
    redacted_file = guard.evaluate_post_tool_use(
        {"toolCall": {"name": "read_file", "args": {"Path": "~/.ssh/id_ed25519"}}, "cwd": str(tmp_path)},
        home=str(tmp_path),
    )
    assert "overwriteResult" in redacted_file

    redacted_cmd = guard.evaluate_post_tool_use(
        {"toolCall": {"name": "run_command", "args": {"CommandLine": "cat ~/.config/chezmoi/key.txt"}}},
        home=str(tmp_path),
    )
    assert "overwriteResult" in redacted_cmd

    untouched = guard.evaluate_post_tool_use(
        {"toolCall": {"name": "read_file", "args": {"Path": "README.md"}}, "cwd": str(tmp_path)},
        home=str(tmp_path),
    )
    assert untouched == {}

    proc = subprocess.run(
        [sys.executable, "-I", "-S", str(SCRIPT), "pre-tool-use"],
        input=json.dumps({"toolCall": {"name": "read_file", "args": {"Path": ".env"}}}),
        capture_output=True,
        text=True,
        timeout=10,
        check=True,
    )
    assert json.loads(proc.stdout)["decision"] == "deny"

    bad = subprocess.run(
        [sys.executable, "-I", "-S", str(SCRIPT), "invalid"],
        input="{}",
        capture_output=True,
        text=True,
        timeout=10,
        check=False,
    )
    assert bad.returncode == 2
