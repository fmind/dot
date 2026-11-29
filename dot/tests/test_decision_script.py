"""Unit tests for the dot_tasks.decision_script helper."""

from __future__ import annotations

import subprocess
from pathlib import Path
from typing import Any

import pytest

from dot_tasks import ROOT, decision_script


def test_run_action_check_and_audit(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    script_src = tmp_path / "executable_decision"
    lock_src = tmp_path / "decision.lock"
    script_src.write_text("#!/usr/bin/env python3\n", encoding="utf-8")
    lock_src.write_text("version = 1\n", encoding="utf-8")
    monkeypatch.setattr(decision_script, "_SCRIPT_SRC", script_src)
    monkeypatch.setattr(decision_script, "_LOCK_SRC", lock_src)

    calls: list[list[str]] = []

    def fake_run(
        cmd: list[str], *, env: dict[str, str] | None = None, capture: bool = False
    ) -> subprocess.CompletedProcess[str]:
        del env
        calls.append(cmd)
        stdout = "/usr/bin/python3\n" if capture else ""
        return subprocess.CompletedProcess(cmd, 0, stdout=stdout, stderr="")

    monkeypatch.setattr(decision_script, "_run", fake_run)

    decision_script.run_action("check")
    assert [cmd[:4] for cmd in calls] == [
        ["uv", "lock", "--check", "--no-config"],
        ["uv", "sync", "--locked", "--quiet"],
        ["uv", "python", "find", "--no-config"],
        ["uv", "run", "--locked", "--project"],
    ]
    assert "--python" in calls[3]
    assert "/usr/bin/python3" in calls[3]

    calls.clear()
    decision_script.run_action("audit")
    assert len(calls) == 1
    assert calls[0][:5] == ["uv", "audit", "--preview-features", "audit-command", "--locked"]


def test_run_action_lock_recreates_missing_lock_and_upgrade_writes_back(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    script_src = tmp_path / "executable_decision"
    lock_src = tmp_path / "decision.lock"
    script_src.write_text("#!/usr/bin/env python3\n", encoding="utf-8")
    monkeypatch.setattr(decision_script, "_SCRIPT_SRC", script_src)
    monkeypatch.setattr(decision_script, "_LOCK_SRC", lock_src)

    def fake_run(
        cmd: list[str], *, env: dict[str, str] | None = None, capture: bool = False
    ) -> subprocess.CompletedProcess[str]:
        del capture
        script_path = Path(cmd[-1])
        tag = "upgraded" if env and env.get("UV_MALWARE_CHECK") == "1" else "locked"
        (script_path.parent / "decision.lock").write_text(f"{tag}\n", encoding="utf-8")
        return subprocess.CompletedProcess(cmd, 0, stdout="", stderr="")

    monkeypatch.setattr(decision_script, "_run", fake_run)

    decision_script.run_action("lock")
    assert lock_src.read_text(encoding="utf-8") == "locked\n"

    decision_script.run_action("upgrade")
    assert lock_src.read_text(encoding="utf-8") == "upgraded\n"


def test_run_enforces_devnull_cwd_and_timeout(monkeypatch: pytest.MonkeyPatch) -> None:
    recorded: dict[str, Any] = {}

    def fake_subprocess_run(cmd: list[str], **kwargs: Any) -> subprocess.CompletedProcess[str]:
        recorded["cmd"] = cmd
        recorded["kwargs"] = kwargs
        return subprocess.CompletedProcess(cmd, 0, stdout="ok", stderr="")

    monkeypatch.setattr(subprocess, "run", fake_subprocess_run)
    result = decision_script._run(["uv", "--version"], capture=True)
    assert result.stdout == "ok"
    assert recorded["kwargs"]["cwd"] == ROOT
    assert recorded["kwargs"]["stdin"] is subprocess.DEVNULL
    assert recorded["kwargs"]["timeout"] == 300
    assert recorded["kwargs"]["check"] is True


def test_main_error_and_interrupt_exit_codes(
    monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    def raise_error(_action: str) -> None:
        raise subprocess.CalledProcessError(1, ["uv"])

    def raise_interrupt(_action: str) -> None:
        raise KeyboardInterrupt

    monkeypatch.setattr(decision_script, "run_action", raise_error)
    assert decision_script.main(["check"]) == 1
    assert "decision_script:" in capsys.readouterr().err

    monkeypatch.setattr(decision_script, "run_action", raise_interrupt)
    assert decision_script.main(["check"]) == 130
