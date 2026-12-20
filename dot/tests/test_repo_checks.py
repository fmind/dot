from __future__ import annotations

import json
import subprocess
from pathlib import Path

import pytest

from dot_tasks import repo_checks


def test_check_shell_yaml_lints_posix_and_bash_blocks(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    (tmp_path / "configs").mkdir()
    (tmp_path / "dot_config").mkdir()
    (tmp_path / "dot_config/shellcheckrc").write_text("", encoding="utf-8")
    (tmp_path / "configs/shell.yaml").write_text(
        "- target: ~/.bashrc\n"
        "  blocks:\n"
        "    - name: b\n"
        "      position: bottom\n"
        "      body: 'export X=1'\n"
        "- target: ~/.profile\n"
        "  blocks:\n"
        "    - name: p\n"
        "      position: bottom\n"
        "      body: 'export P=1'\n"
        "- target: ~/.zprofile\n"
        "  blocks:\n"
        "    - name: zp\n"
        "      position: bottom\n"
        "      body: 'export ZP=1'\n"
        "- target: ~/.zshrc\n"
        "  blocks:\n"
        "    - name: zr\n"
        "      position: bottom\n"
        "      body: 'export ZR=1'\n",
        encoding="utf-8",
    )

    calls: list[list[str]] = []

    def fake_run(cmd: list[str], **_kw: object) -> subprocess.CompletedProcess[bytes]:
        calls.append(cmd)
        return subprocess.CompletedProcess(cmd, 0)

    monkeypatch.setattr(repo_checks.subprocess, "run", fake_run)
    assert repo_checks.check_shell_yaml(tmp_path) == 0
    sh_calls = [c for c in calls if "--shell=sh" in c]
    assert len(sh_calls) == 3
    assert {Path(c[-1]).name for c in sh_calls} == {"profile.sh", "zprofile.sh", "zshrc.sh"}
    bash_calls = [c for c in calls if "--shell=sh" not in c]
    assert len(bash_calls) == 1
    assert Path(bash_calls[0][-1]).name == "bashrc.bash"


@pytest.mark.parametrize(
    ("vulns", "expected_rc", "expected_err"),
    [
        ([{"tool": "python", "version": "3.15.3", "id": "CVE-1", "fixed": []}], 0, "warn:"),
        ([{"tool": "yq", "version": "4.55.1", "id": "CVE-2", "fixed": ["4.55.2"]}], 1, "fail:"),
    ],
)
def test_check_mise_audit_warns_unfixed_and_fails_fixable(
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
    vulns: list[dict[str, object]],
    expected_rc: int,
    expected_err: str,
) -> None:
    def fake_run(cmd: list[str], **_kw: object) -> subprocess.CompletedProcess[str]:
        return subprocess.CompletedProcess(cmd, 1, stdout=json.dumps({"vulnerabilities": vulns}), stderr="")

    monkeypatch.setattr(repo_checks.subprocess, "run", fake_run)
    assert repo_checks.check_mise_audit(tmp_path) == expected_rc
    assert expected_err in capsys.readouterr().err


def test_check_mise_audit_fails_closed_on_bad_json(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    def fake_run(cmd: list[str], **_kw: object) -> subprocess.CompletedProcess[str]:
        return subprocess.CompletedProcess(cmd, 0, stdout="not-json", stderr="")

    monkeypatch.setattr(repo_checks.subprocess, "run", fake_run)
    assert repo_checks.check_mise_audit(tmp_path) == 1
