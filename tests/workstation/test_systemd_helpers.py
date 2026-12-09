"""Exercise Linux systemd and macOS launchd helper scripts and plist templates."""

from __future__ import annotations

import os
import plistlib
import shutil
import subprocess
import sys
from pathlib import Path

import pytest

from repo_helpers import ROOT, chezmoi

SHARED_HELPERS = ROOT / "dot_local/libexec"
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
        ["/bin/sh", str(SHARED_HELPERS / "executable_agentsview-audit")],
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


def test_agentsview_audit_caps_oversized_macos_logs(tmp_path: Path) -> None:
    av = tmp_path / ".local/share/mise/installs/github-kenn-io-agentsview/latest/agentsview"
    av.parent.mkdir(parents=True)
    call_log = tmp_path / "calls.log"
    av.write_text('#!/bin/sh\nprintf "%s\\n" "$*" >> "${CALL_LOG}"\nexit 0\n', encoding="utf-8")
    av.chmod(0o755)
    fake_bin = tmp_path / "bin"
    fake_bin.mkdir()
    launchctl_log = tmp_path / "launchctl.log"
    launchctl = fake_bin / "launchctl"
    launchctl.write_text('#!/bin/sh\nprintf "%s\\n" "$*" >> "${LAUNCHCTL_LOG}"\nexit 0\n', encoding="utf-8")
    launchctl.chmod(0o755)
    logs_dir = tmp_path / "Library/Logs"
    logs_dir.mkdir(parents=True)
    big_log = logs_dir / "dev.fmind.agentsview.log"
    big_log.write_bytes(b"a" * 5_242_880 + b"z" * 1024)
    big_log.chmod(0o644)
    # Symlinked audit log must never overwrite its target and must not abort secrets scan.
    outside = tmp_path / "outside.txt"
    outside.write_bytes(b"keep" * 2_000_000)
    outside.chmod(0o644)
    (logs_dir / "dev.fmind.agentsview-audit.log").symlink_to(outside)

    uid = os.getuid()
    result = subprocess.run(
        ["/bin/sh", str(SHARED_HELPERS / "executable_agentsview-audit")],
        env={
            "HOME": str(tmp_path),
            "PATH": f"{fake_bin}{os.pathsep}{Path(sys.executable).parent}{os.pathsep}/usr/bin{os.pathsep}/bin",
            "CALL_LOG": str(call_log),
            "LAUNCHCTL_LOG": str(launchctl_log),
        },
        capture_output=True,
        text=True,
        timeout=10,
        check=False,
    )
    assert result.returncode == 0, result.stderr
    assert big_log.stat().st_size == 1_048_576
    assert big_log.read_bytes().endswith(b"z" * 1024)
    assert big_log.stat().st_mode & 0o777 == 0o600
    assert outside.stat().st_size == 8_000_000
    assert outside.stat().st_mode & 0o777 == 0o644
    assert not list(logs_dir.glob(".*.tmp"))
    assert call_log.read_text(encoding="utf-8").splitlines() == ["secrets scan --backfill", "friction run"]
    assert launchctl_log.read_text(encoding="utf-8").splitlines() == [
        f"print gui/{uid}/dev.fmind.agentsview",
        f"kickstart -k gui/{uid}/dev.fmind.agentsview",
    ]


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


def test_macos_launchd_plists_render_and_validate(tmp_path: Path) -> None:
    assert not (ROOT / "Library").exists()
    plists = {
        "dev.fmind.agentsview": ROOT / "private_Library/private_LaunchAgents/dev.fmind.agentsview.plist.tmpl",
        "dev.fmind.agentsview-audit": ROOT
        / "private_Library/private_LaunchAgents/dev.fmind.agentsview-audit.plist.tmpl",
    }
    for expected_label, template in plists.items():
        rendered = chezmoi(ROOT, "execute-template", "--file", str(template))
        data = plistlib.loads(rendered.encode("utf-8"))
        assert data["Label"] == expected_label
        assert data["EnvironmentVariables"] == {"AGENTSVIEW_TELEMETRY_ENABLED": "0"}
        assert data["Umask"] == 63
        assert Path(data["ProgramArguments"][0]).is_absolute()
        assert Path(data["WorkingDirectory"]).is_absolute()
        assert data["StandardOutPath"].endswith(f"/Library/Logs/{expected_label}.log")
        if expected_label == "dev.fmind.agentsview":
            assert data["RunAtLoad"] is True
            assert data["KeepAlive"] == {"SuccessfulExit": False}
            assert data["ThrottleInterval"] == 5
        else:
            assert data["StartCalendarInterval"] == {"Weekday": 0, "Hour": 5, "Minute": 0}
        if sys.platform == "darwin":
            out = tmp_path / f"{expected_label}.plist"
            out.write_text(rendered, encoding="utf-8")
            lint = subprocess.run(
                ["plutil", "-lint", str(out)], capture_output=True, text=True, check=False, timeout=10
            )
            assert lint.returncode == 0, lint.stdout + lint.stderr


def test_launchd_reload_hook(tmp_path: Path) -> None:
    real_chezmoi = shutil.which("chezmoi")
    assert real_chezmoi is not None
    home = tmp_path / "home with spaces"
    home.mkdir()
    source = tmp_path / "source"
    plists_src = source / "private_Library/private_LaunchAgents"
    plists_src.mkdir(parents=True)
    for label in ("dev.fmind.agentsview", "dev.fmind.agentsview-audit"):
        (plists_src / f"{label}.plist").write_text(f"<plist>{label}</plist>\n", encoding="utf-8")
    libexec_src = source / "dot_local/libexec"
    libexec_src.mkdir(parents=True)
    shutil.copyfile(SHARED_HELPERS / "executable_agentsview-audit", libexec_src / "executable_agentsview-audit")
    shutil.copyfile(ROOT / "run_after_launchd-agents-reload.sh", source / "run_after_launchd-agents-reload.sh")
    chezmoi_cfg = tmp_path / "chezmoi.toml"
    chezmoi_cfg.write_text("", encoding="utf-8")
    state_db = tmp_path / "chezmoi-state.boltdb"

    agents_dir = home / "Library/LaunchAgents"
    av = home / ".local/share/mise/installs/github-kenn-io-agentsview/latest/agentsview"
    fake_bin = tmp_path / "bin"
    fake_bin.mkdir()
    log = tmp_path / "launchctl.log"
    fail_once_marker = tmp_path / "fail-once.marker"
    loaded_marker = tmp_path / "loaded.marker"
    launchctl = fake_bin / "launchctl"
    launchctl.write_text(
        "#!/bin/sh\n"
        'printf "%s\\n" "$*" >> "${LAUNCHCTL_LOG}"\n'
        'if [ "$1" = "print" ] && [ "${FAKE_NO_GUI:-0}" = "1" ]; then\n'
        "  exit 113\n"
        "fi\n"
        'if [ "$1" = "print" ]; then\n'
        '  case "$2" in\n'
        "    */*/*)\n"
        '      [ -f "${LOADED_MARKER}" ] || exit 113\n'
        "      ;;\n"
        "  esac\n"
        "fi\n"
        'if [ "$1" = "bootstrap" ] && [ "${FAKE_BOOTSTRAP_MODE:-}" = "retry" ]; then\n'
        '  if [ ! -f "${FAIL_ONCE_MARKER}" ]; then\n'
        '    : > "${FAIL_ONCE_MARKER}"\n'
        "    exit 5\n"
        "  fi\n"
        "fi\n"
        'if [ "$1" = "bootstrap" ] && [ "${FAKE_BOOTSTRAP_MODE:-}" = "fail-first" ]; then\n'
        '  case "$3" in\n'
        "    *dev.fmind.agentsview.plist) exit 5 ;;\n"
        "  esac\n"
        "fi\n"
        'if [ "$1" = "bootstrap" ]; then\n'
        '  : > "${LOADED_MARKER}"\n'
        "fi\n",
        encoding="utf-8",
    )
    launchctl.chmod(0o755)
    sleep_stub = fake_bin / "sleep"
    sleep_stub.write_text("#!/bin/sh\nexit 0\n", encoding="utf-8")
    sleep_stub.chmod(0o755)

    uid = os.getuid()
    base_env = {
        "HOME": str(home),
        "PATH": f"{fake_bin}{os.pathsep}{Path(sys.executable).parent}{os.pathsep}/usr/bin{os.pathsep}/bin",
        "LAUNCHCTL_LOG": str(log),
        "FAIL_ONCE_MARKER": str(fail_once_marker),
        "LOADED_MARKER": str(loaded_marker),
        "AV_VERSION": "agentsview 0.50.0",
    }

    def _apply(**extra: str) -> subprocess.CompletedProcess[str]:
        log.unlink(missing_ok=True)
        return subprocess.run(
            [
                real_chezmoi,
                "--source",
                str(source),
                "--destination",
                str(home),
                "--config",
                str(chezmoi_cfg),
                "--persistent-state",
                str(state_db),
                "apply",
                "--force",
            ],
            env=base_env | extra,
            capture_output=True,
            text=True,
            check=False,
            timeout=30,
        )

    # Bare apply before agentsview exists skips cleanly without poisoning state.
    assert _apply().returncode == 0
    assert not log.exists()

    av.parent.mkdir(parents=True)
    av.write_text('#!/bin/sh\nprintf "%s\\n" "${AV_VERSION}"\n', encoding="utf-8")
    av.chmod(0o755)

    # Headless SSH session skips cleanly without writing stamp.
    assert _apply(FAKE_NO_GUI="1").returncode == 0
    assert log.read_text(encoding="utf-8").splitlines() == [f"print gui/{uid}"]

    # Active GUI session reloads both plists, caps oversized logs AFTER bootout, and pre-creates 0600 audit log.
    existing_log = home / "Library/Logs/dev.fmind.agentsview.log"
    existing_log.parent.mkdir(parents=True)
    existing_log.write_bytes(b"x" * (5_242_880 + 512))
    existing_log.chmod(0o644)
    active = _apply()
    assert active.returncode == 0, active.stderr
    assert existing_log.stat().st_size == 1_048_576
    assert existing_log.stat().st_mode & 0o777 == 0o600
    audit_log = home / "Library/Logs/dev.fmind.agentsview-audit.log"
    assert audit_log.is_file()
    assert audit_log.stat().st_mode & 0o777 == 0o600
    assert log.read_text(encoding="utf-8").splitlines() == [
        f"print gui/{uid}",
        f"print gui/{uid}/dev.fmind.agentsview",
        f"print gui/{uid}/dev.fmind.agentsview-audit",
        f"bootout gui/{uid}/dev.fmind.agentsview",
        f"bootout gui/{uid}/dev.fmind.agentsview-audit",
        f"bootstrap gui/{uid} {agents_dir / 'dev.fmind.agentsview.plist'}",
        f"bootstrap gui/{uid} {agents_dir / 'dev.fmind.agentsview-audit.plist'}",
    ]

    # Second unchanged apply short-circuits via stamp + loaded check without reloading.
    assert _apply().returncode == 0
    assert log.read_text(encoding="utf-8").splitlines() == [
        f"print gui/{uid}",
        f"print gui/{uid}/dev.fmind.agentsview",
        f"print gui/{uid}/dev.fmind.agentsview-audit",
    ]

    # Upgrading agentsview invalidates the stamp and retries transient bootstrap failure once.
    retried = _apply(AV_VERSION="agentsview 0.51.0", FAKE_BOOTSTRAP_MODE="retry")
    assert retried.returncode == 0, retried.stderr
    assert log.read_text(encoding="utf-8").splitlines() == [
        f"print gui/{uid}",
        f"print gui/{uid}/dev.fmind.agentsview",
        f"print gui/{uid}/dev.fmind.agentsview-audit",
        f"bootout gui/{uid}/dev.fmind.agentsview",
        f"bootout gui/{uid}/dev.fmind.agentsview-audit",
        f"bootstrap gui/{uid} {agents_dir / 'dev.fmind.agentsview.plist'}",
        f"bootstrap gui/{uid} {agents_dir / 'dev.fmind.agentsview.plist'}",
        f"bootstrap gui/{uid} {agents_dir / 'dev.fmind.agentsview-audit.plist'}",
    ]

    # Persistent bootstrap failure returns non-zero while still attempting the second label and keeping stamp stale.
    failed = _apply(AV_VERSION="agentsview 0.52.0", FAKE_BOOTSTRAP_MODE="fail-first")
    assert failed.returncode != 0
    assert log.read_text(encoding="utf-8").splitlines() == [
        f"print gui/{uid}",
        f"print gui/{uid}/dev.fmind.agentsview",
        f"print gui/{uid}/dev.fmind.agentsview-audit",
        f"bootout gui/{uid}/dev.fmind.agentsview",
        f"bootout gui/{uid}/dev.fmind.agentsview-audit",
        f"bootstrap gui/{uid} {agents_dir / 'dev.fmind.agentsview.plist'}",
        f"bootstrap gui/{uid} {agents_dir / 'dev.fmind.agentsview.plist'}",
        f"bootstrap gui/{uid} {agents_dir / 'dev.fmind.agentsview-audit.plist'}",
    ]


def test_systemd_reload_hook_recovers_after_bare_apply_and_upgrade(tmp_path: Path) -> None:
    home = tmp_path / "home with spaces"
    units = home / ".config/systemd/user"
    (units / "antigravity-cli-daemon.service.d").mkdir(parents=True)
    for rel in (
        "agentsview.service",
        "agentsview-audit.timer",
        "agentsview-audit.service",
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
        "AV_VERSION": "agentsview 0.50.0",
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

    # First run without agentsview reloads systemd and starts update timer only.
    assert _run() == [
        "--user show-environment",
        "--user daemon-reload",
        "--user start antigravity-cli-daemon-update.timer",
        "--user is-active --quiet antigravity-cli-daemon.service",
    ]
    # Unchanged second run short-circuits via stamp.
    assert _run() == ["--user show-environment"]

    # Installing agentsview invalidates stamp and starts agentsview service + audit timer.
    av = home / ".local/share/mise/installs/github-kenn-io-agentsview/latest/agentsview"
    av.parent.mkdir(parents=True)
    av.write_text('#!/bin/sh\nprintf "%s\\n" "${AV_VERSION}"\n', encoding="utf-8")
    av.chmod(0o755)
    assert _run() == [
        "--user show-environment",
        "--user daemon-reload",
        "--user restart agentsview.service",
        "--user start agentsview-audit.timer",
        "--user start antigravity-cli-daemon-update.timer",
        "--user is-active --quiet antigravity-cli-daemon.service",
    ]

    # Upgrading agentsview invalidates stamp and restarts agentsview.service.
    assert _run(AV_VERSION="agentsview 0.51.0") == [
        "--user show-environment",
        "--user daemon-reload",
        "--user restart agentsview.service",
        "--user start agentsview-audit.timer",
        "--user start antigravity-cli-daemon-update.timer",
        "--user is-active --quiet antigravity-cli-daemon.service",
    ]
