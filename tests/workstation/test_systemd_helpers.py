"""Exercise Linux systemd helper scripts under dot_local/libexec/systemd."""

from __future__ import annotations

import os
import shutil
import subprocess
import sys
from pathlib import Path

import pytest

from repo_helpers import ROOT

HELPERS = ROOT / "dot_local/libexec/systemd"


@pytest.mark.parametrize(
    ("friction_rc", "friction_out", "expected_rc", "expected_stdout", "expected_stderr"),
    [
        (0, "built 2 digests", 0, "built 2 digests\n", ""),
        (1, "fatal: friction run: HTTP 503: friction review is not enabled", 0, "", ""),
        (1, "fatal: friction run: database locked", 1, "", "fatal: friction run: database locked\n"),
    ],
    ids=["success-prints-output", "disabled-skips-cleanly", "other-error-fails"],
)
def test_agentsview_audit_helper(
    tmp_path: Path,
    friction_rc: int,
    friction_out: str,
    expected_rc: int,
    expected_stdout: str,
    expected_stderr: str,
) -> None:
    av = tmp_path / ".local/share/mise/installs/github-kenn-io-agentsview/latest/agentsview"
    av.parent.mkdir(parents=True)
    log = tmp_path / "calls.log"
    av.write_text(
        "#!/bin/sh\n"
        'printf "%s\\n" "$*" >> "${CALL_LOG}"\n'
        'if [ "$1" = "friction" ]; then\n'
        '  printf "%s\\n" "${FRICTION_OUT}" >&2\n'
        '  exit "${FRICTION_RC}"\n'
        "fi\n",
        encoding="utf-8",
    )
    av.chmod(0o755)
    env = {
        "HOME": str(tmp_path),
        "PATH": "/usr/bin:/bin",
        "CALL_LOG": str(log),
        "FRICTION_OUT": friction_out,
        "FRICTION_RC": str(friction_rc),
    }
    result = subprocess.run(
        ["/bin/sh", str(HELPERS / "executable_agentsview-audit")],
        env=env,
        capture_output=True,
        text=True,
        timeout=10,
        check=False,
    )
    assert result.returncode == expected_rc
    assert result.stdout == expected_stdout
    assert result.stderr == expected_stderr
    assert log.read_text(encoding="utf-8").splitlines() == ["secrets scan --backfill", "friction run"]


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
