from __future__ import annotations

import subprocess
from pathlib import Path

import pytest

from dot_tasks import repo_checks


def test_check_shell_templates_lints_zprofile_and_zshrc_as_posix_sh(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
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
    assert repo_checks.check_shell_templates(tmp_path) == 0
    sh_calls = [c for c in calls if "--shell=sh" in c]
    assert len(sh_calls) == 3
    assert {Path(c[-1]).name for c in sh_calls} == {"profile.sh", "zprofile.sh", "zshrc.sh"}
    bash_calls = [c for c in calls if "--shell=sh" not in c]
    assert len(bash_calls) == 1
    assert Path(bash_calls[0][-1]).name == "bashrc.bash"


def test_check_fish_isolates_chezmoi_config_for_templates(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    fish_dir = tmp_path / "dot_config/fish"
    fish_dir.mkdir(parents=True)
    (fish_dir / "plain.fish").write_text("echo ok\n", encoding="utf-8")
    (fish_dir / "tpl.fish.tmpl").write_text("echo ok\n", encoding="utf-8")

    calls: list[tuple[list[str], object]] = []

    def fake_run(cmd: list[str], **kw: object) -> subprocess.CompletedProcess[bytes]:
        calls.append((cmd, kw.get("stdin")))
        return subprocess.CompletedProcess(cmd, 0, stdout=b"echo ok\n")

    monkeypatch.setattr(repo_checks.subprocess, "run", fake_run)
    assert repo_checks.check_fish(tmp_path) == 0
    assert calls[0][0][:4] == ["fish", "--no-config", "--no-execute", "--"]
    init_call = calls[1][0]
    assert init_call[:2] == ["chezmoi", "init"]
    assert "--promptDefaults" in init_call
    assert calls[1][1] is subprocess.DEVNULL
    tpl_call = calls[2][0]
    assert tpl_call[:2] == ["chezmoi", "execute-template"]
    assert "--config" in tpl_call
    assert "--persistent-state" in tpl_call
    assert calls[2][1] is subprocess.DEVNULL
