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

    def run_helper(main_pid: int, *, server_status: str = "") -> subprocess.CompletedProcess[str]:
        return subprocess.run(
            ["/bin/sh", str(HELPERS / "executable_antigravity-cli-daemon-update")],
            env={
                "HOME": str(home),
                "PATH": f"{fake_bin}{os.pathsep}/usr/bin{os.pathsep}/bin",
                "FAKE_MAIN_PID": str(main_pid),
                "RESTART_LOG": str(restarts),
                "FAKE_SERVER_STATUS": server_status,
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
            "  exit 0\n"
            "fi\n"
            "exit 1\n",
            encoding="utf-8",
        )
        agy.chmod(0o755)
        assert run_helper(proc.pid, server_status="Status: running\nActive turns: 2\n").returncode == 0
        assert not restarts.exists()

        # Restart once active turns drain to zero.
        assert run_helper(proc.pid, server_status="Status: running\nActive turns: 0\n").returncode == 0
        assert restarts.read_text(encoding="utf-8").splitlines() == [
            "--user try-restart antigravity-cli-daemon.service"
        ]
    finally:
        proc.terminate()
        proc.wait(timeout=5)


def test_systemd_reload_hook_recovers_after_bare_apply_and_unit_update(tmp_path: Path) -> None:
    import io

    from fmind_dot.sync_hooks import sync_workstation_hooks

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
        '  [ "${DAEMON_ACTIVE:-0}" = "1" ] && exit 0\n'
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

    def _run(**extra: str) -> tuple[list[str], str]:
        log.unlink(missing_ok=True)
        err = io.StringIO()
        sync_workstation_hooks(tmp_path, home=home, os_name="linux", write=True, env=base_env | extra, stderr=err)
        calls = log.read_text(encoding="utf-8").splitlines() if log.exists() else []
        return calls, err.getvalue()

    # Without user manager, skips cleanly without writing stamp.
    assert _run(NO_MANAGER="1") == (["--user show-environment"], "")

    # First run reloads systemd and starts the update timer.
    assert _run() == (
        [
            "--user show-environment",
            "--user daemon-reload",
            "--user start antigravity-cli-daemon-update.timer",
            "--user is-active --quiet antigravity-cli-daemon.service",
        ],
        "",
    )
    # Unchanged second run short-circuits via stamp.
    assert _run() == (["--user show-environment"], "")

    # Editing a unit invalidates the stamp, reloads again, and warns when daemon is active.
    (units / "antigravity-cli-daemon-update.timer").write_text("[Unit]\nDescription=updated\n", encoding="utf-8")
    calls, notice = _run(DAEMON_ACTIVE="1")
    assert calls == [
        "--user show-environment",
        "--user daemon-reload",
        "--user start antigravity-cli-daemon-update.timer",
        "--user is-active --quiet antigravity-cli-daemon.service",
    ]
    assert "systemctl --user restart antigravity-cli-daemon.service" in notice

    # daemon-reload failure fails closed instead of silently returning None.
    from fmind_dot.errors import DotError

    systemctl.write_text(
        "#!/bin/sh\n"
        'if [ "$2" = "daemon-reload" ]; then echo "bus error" >&2; exit 1; fi\n'
        'if [ "$2" = "start" ]; then [ "${START_FAIL:-0}" = "1" ] && exit 1; fi\n'
        'if [ "$2" = "is-active" ]; then exit 0; fi\n'
        "exit 0\n",
        encoding="utf-8",
    )
    systemctl.chmod(0o755)
    (units / "antigravity-cli-daemon-update.timer").write_text("[Unit]\nDescription=fail-reload\n", encoding="utf-8")
    with pytest.raises(DotError, match="daemon-reload failed"):
        _run(DAEMON_ACTIVE="1")

    # Failed timer start raises DotError without emitting the reload notice first.
    systemctl.write_text(
        "#!/bin/sh\n"
        'if [ "$2" = "start" ]; then echo "unit missing" >&2; exit 1; fi\n'
        'if [ "$2" = "is-active" ]; then exit 0; fi\n'
        "exit 0\n",
        encoding="utf-8",
    )
    systemctl.chmod(0o755)
    err = io.StringIO()
    with pytest.raises(DotError, match=r"start antigravity-cli-daemon-update\.timer failed"):
        sync_workstation_hooks(tmp_path, home=home, os_name="linux", write=True, env=base_env, stderr=err)
    assert err.getvalue() == ""


def test_stale_supagents_rejects_symlinked_directory(tmp_path: Path) -> None:
    from fmind_dot.errors import DotError
    from fmind_dot.sync_hooks import _stale_supagents

    outside = tmp_path / "outside"
    outside.mkdir()
    victim = outside / "fmind-review-old.md"
    victim.write_text("# victim\n", encoding="utf-8")

    home = tmp_path / "home"
    agents_dir = home / ".agents"
    agents_dir.mkdir(parents=True)
    (agents_dir / "supagents").symlink_to(outside)

    with pytest.raises(DotError, match="refusing symlinked supagents directory"):
        _stale_supagents(home, [])
    assert victim.exists()
