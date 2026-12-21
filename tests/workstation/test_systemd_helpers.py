"""Exercise Linux systemd daemon update helper script."""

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
    sleep_bin = shutil.which("sleep")
    assert sleep_bin is not None
    shutil.copy2(Path(sleep_bin).resolve(), fake_bin / "sleep")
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

    def run_helper(main_pid: int, *, server_status: str = "", status_exit: int = 0) -> subprocess.CompletedProcess[str]:
        return subprocess.run(
            ["/bin/sh", str(HELPERS / "executable_antigravity-cli-daemon-update")],
            env={
                "HOME": str(home),
                "PATH": f"{fake_bin}{os.pathsep}/usr/bin{os.pathsep}/bin",
                "FAKE_MAIN_PID": str(main_pid),
                "RESTART_LOG": str(restarts),
                "FAKE_SERVER_STATUS": server_status,
                "FAKE_STATUS_EXIT": str(status_exit),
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

        # Replace binary in place (unlinking running inode): defer while server has active turns.
        agy.unlink()
        agy.write_text(
            "#!/bin/sh\n"
            'if [ "$1" = "server" ] && [ "$2" = "status" ]; then\n'
            '  printf "%s\\n" "${FAKE_SERVER_STATUS}"\n'
            '  exit "${FAKE_STATUS_EXIT:-0}"\n'
            "fi\n"
            "exit 1\n",
            encoding="utf-8",
        )
        agy.chmod(0o755)
        assert run_helper(proc.pid, server_status="Status: running\nActive turns: 2\n").returncode == 0
        assert not restarts.exists()

        # Non-zero or unrecognized status fails closed (defers restart).
        assert run_helper(proc.pid, server_status="Active turns: 0\n", status_exit=1).returncode == 0
        assert not restarts.exists()
        assert run_helper(proc.pid, server_status="Status: unknown\n").returncode == 0
        assert not restarts.exists()

        # Restart once active turns drain to zero.
        assert run_helper(proc.pid, server_status="Status: running\nActive turns: 0\n").returncode == 0
        assert restarts.read_text(encoding="utf-8").splitlines() == [
            "--user try-restart antigravity-cli-daemon.service"
        ]
    finally:
        proc.terminate()
        proc.wait(timeout=5)
