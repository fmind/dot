"""Exercise Linux systemd helper scripts and reload hooks."""

from __future__ import annotations

import os
import shutil
import subprocess
import sys
from pathlib import Path

import pytest

from repo_helpers import ROOT

HELPERS = ROOT / "dot_local/libexec/systemd"


@pytest.mark.skipif(sys.platform != "linux", reason="compares /proc/<pid>/exe on Linux")
def test_antigravity_daemon_update_helper(tmp_path: Path) -> None:
    home = tmp_path / "home with spaces"
    agy = home / ".local/bin/agy"
    agy.parent.mkdir(parents=True)
    shell_bin = Path(shutil.which("dash") or shutil.which("bash") or "/bin/sh").resolve()
    shutil.copy2(shell_bin, agy)

    fake_bin = tmp_path / "bin"
    fake_bin.mkdir()
    restarts = tmp_path / "restarts.log"
    systemctl = fake_bin / "systemctl"
    systemctl.write_text(
        "#!/bin/sh\n"
        'if [ "$2" = "show" ]; then\n'
        '  printf "%s\\n" "${FAKE_MAIN_PID}"\n'
        "  exit 0\n"
        "fi\n"
        'printf "%s\\n" "$*" >> "${RESTART_LOG}"\n',
        encoding="utf-8",
    )
    systemctl.chmod(0o755)

    def run_helper(main_pid: int) -> subprocess.CompletedProcess[str]:
        return subprocess.run(
            ["/bin/sh", str(HELPERS / "executable_antigravity-cli-daemon-update")],
            env={
                "HOME": str(home),
                "PATH": f"{fake_bin}{os.pathsep}/usr/bin{os.pathsep}/bin",
                "FAKE_MAIN_PID": str(main_pid),
                "RESTART_LOG": str(restarts),
            },
            capture_output=True,
            text=True,
            timeout=10,
            check=False,
        )

    assert run_helper(0).returncode == 0
    assert not restarts.exists()

    proc = subprocess.Popen([str(agy), "-c", "sleep 30"])
    try:
        # Running current binary: skip restart.
        assert run_helper(proc.pid).returncode == 0
        assert not restarts.exists()

        # Replace binary in place (unlinking running inode): trigger try-restart.
        agy.unlink()
        shutil.copy2(shell_bin, agy)
        assert run_helper(proc.pid).returncode == 0
        assert restarts.read_text(encoding="utf-8").splitlines() == [
            "--user try-restart antigravity-cli-daemon.service"
        ]
    finally:
        proc.terminate()
        proc.wait(timeout=5)


def test_systemd_reload_hook_recovers_after_bare_apply_and_unit_update(tmp_path: Path) -> None:
    home = tmp_path / "home with spaces"
    units = home / ".config/systemd/user"
    (units / "antigravity-cli-daemon.service.d").mkdir(parents=True)
    for rel in (
        "antigravity-cli-daemon.service.d/path.conf",
        "antigravity-cli-daemon-update.timer",
        "antigravity-cli-daemon-update.service",
    ):
        (units / rel).write_text("[Unit]\n", encoding="utf-8")

    fake_bin = tmp_path / "bin"
    fake_bin.mkdir()
    log = tmp_path / "systemctl.log"
    systemctl = fake_bin / "systemctl"
    systemctl.write_text(
        "#!/bin/sh\n"
        'printf "%s\\n" "$*" >> "${SYSTEMCTL_LOG}"\n'
        'if [ "$2" = "show-environment" ] && [ "${NO_MANAGER:-0}" = "1" ]; then\n'
        "  exit 1\n"
        "fi\n"
        'if [ "$2" = "is-active" ]; then\n'
        "  exit 3\n"
        "fi\n"
        "exit 0\n",
        encoding="utf-8",
    )
    systemctl.chmod(0o755)
    base_env = {
        "HOME": str(home),
        "PATH": f"{fake_bin}{os.pathsep}/usr/bin{os.pathsep}/bin",
        "SYSTEMCTL_LOG": str(log),
    }

    def _run(**extra: str) -> list[str]:
        log.unlink(missing_ok=True)
        res = subprocess.run(
            ["/bin/sh", str(ROOT / "run_after_systemd-user-reload.sh")],
            env=base_env | extra,
            capture_output=True,
            text=True,
            check=False,
            timeout=10,
        )
        assert res.returncode == 0, res.stderr
        return log.read_text(encoding="utf-8").splitlines() if log.exists() else []

    # Without user manager, skips cleanly without writing stamp.
    assert _run(NO_MANAGER="1") == ["--user show-environment"]

    # First run reloads systemd, stops retired agentsview units, and starts update timer.
    assert _run() == [
        "--user show-environment",
        "--user daemon-reload",
        "--user stop agentsview.service agentsview-audit.timer",
        "--user start antigravity-cli-daemon-update.timer",
        "--user is-active --quiet antigravity-cli-daemon.service",
    ]
    # Unchanged second run short-circuits via stamp.
    assert _run() == ["--user show-environment"]

    # Editing a unit invalidates the stamp and reloads again.
    (units / "antigravity-cli-daemon-update.timer").write_text("[Unit]\nDescription=updated\n", encoding="utf-8")
    assert _run() == [
        "--user show-environment",
        "--user daemon-reload",
        "--user stop agentsview.service agentsview-audit.timer",
        "--user start antigravity-cli-daemon-update.timer",
        "--user is-active --quiet antigravity-cli-daemon.service",
    ]


def test_launchd_cleanup_hook_boots_out_only_removed_loaded_jobs(tmp_path: Path) -> None:
    home = tmp_path / "home with spaces"
    agents_dir = home / "Library/LaunchAgents"
    agents_dir.mkdir(parents=True)
    # Keep audit plist present to verify only removed plists are booted out.
    (agents_dir / "dev.fmind.agentsview-audit.plist").write_text("<plist/>", encoding="utf-8")

    fake_bin = tmp_path / "bin"
    fake_bin.mkdir()
    log = tmp_path / "launchctl.log"
    launchctl = fake_bin / "launchctl"
    launchctl.write_text(
        "#!/bin/sh\n"
        'printf "%s\\n" "$*" >> "${LAUNCHCTL_LOG}"\n'
        'if [ "$1" = "print" ] && [ "${NO_GUI:-0}" = "1" ]; then exit 1; fi\n'
        'if [ "$1" = "print" ]; then\n'
        '  case "$2" in\n'
        '    gui/*/*) [ "${LOADED:-0}" = "1" ] && exit 0 || exit 1 ;;\n'
        "    *) exit 0 ;;\n"
        "  esac\n"
        "fi\n"
        "exit 0\n",
        encoding="utf-8",
    )
    launchctl.chmod(0o755)
    base_env = {
        "HOME": str(home),
        "PATH": f"{fake_bin}{os.pathsep}/usr/bin{os.pathsep}/bin",
        "LAUNCHCTL_LOG": str(log),
    }

    def _run(**extra: str) -> list[str]:
        log.unlink(missing_ok=True)
        res = subprocess.run(
            ["/bin/sh", str(ROOT / "run_after_launchd-agents-cleanup.sh")],
            env=base_env | extra,
            capture_output=True,
            text=True,
            check=False,
            timeout=10,
        )
        assert res.returncode == 0, res.stderr
        return log.read_text(encoding="utf-8").splitlines() if log.exists() else []

    uid = os.getuid()
    assert _run(NO_GUI="1") == [f"print gui/{uid}"]
    assert _run(LOADED="0") == [f"print gui/{uid}", f"print gui/{uid}/dev.fmind.agentsview"]
    assert _run(LOADED="1") == [
        f"print gui/{uid}",
        f"print gui/{uid}/dev.fmind.agentsview",
        f"bootout gui/{uid}/dev.fmind.agentsview",
    ]
