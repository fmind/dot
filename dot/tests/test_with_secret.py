from __future__ import annotations

import errno
import os
import shutil
import subprocess
import sys
from pathlib import Path

import pytest

from fmind_dot import __version__
from fmind_dot.with_secret import main


def _setup_secret(
    tmp_path: Path, name: str = "TEST_API_KEY", content: bytes = b"synthetic-secret\n", mode: int = 0o600
) -> Path:
    secrets = tmp_path / ".config/dot/secrets"
    secrets.mkdir(parents=True, mode=0o700, exist_ok=True)
    secrets.chmod(0o700)
    path = secrets / name
    path.write_bytes(content)
    path.chmod(mode)
    return path


def test_with_secret_injects_file_and_env_without_argv_leak(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.delenv("TEST_API_KEY", raising=False)
    monkeypatch.delenv("OTHER_API_KEY", raising=False)
    _setup_secret(tmp_path, "TEST_API_KEY", b"synthetic-0600\r\n", 0o600)
    _setup_secret(tmp_path, "READONLY_KEY", b"synthetic-0400\n", 0o400)
    calls: list[tuple[str, list[str], dict[str, str]]] = []

    def fake_exec(exe: str, argv: list[str], env: dict[str, str]) -> None:
        calls.append((exe, argv, env))

    main(["TEST_API_KEY", "--", sys.executable, "-c", "pass", "a b"], exec_fn=fake_exec)
    main(["READONLY_KEY", sys.executable, "-V"], exec_fn=fake_exec)

    assert len(calls) == 2
    assert calls[0][0] == shutil.which(sys.executable)
    assert calls[0][1] == [sys.executable, "-c", "pass", "a b"]
    assert all("synthetic-0600" not in arg for arg in calls[0][1])
    assert calls[0][2]["TEST_API_KEY"] == "synthetic-0600"
    assert calls[1][2]["READONLY_KEY"] == "synthetic-0400"

    monkeypatch.setenv("TEST_API_KEY", "synthetic-override")
    main(["TEST_API_KEY", "--", sys.executable, "-V"], exec_fn=fake_exec)
    assert calls[2][2]["TEST_API_KEY"] == "synthetic-override"

    monkeypatch.setattr(sys, "argv", ["with-secret", "TEST_API_KEY", sys.executable, "-V"])
    main(exec_fn=fake_exec)
    assert calls[3][2]["TEST_API_KEY"] == "synthetic-override"


def test_with_secret_check_validates_without_leaking_values(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    monkeypatch.delenv("TEST_API_KEY", raising=False)
    monkeypatch.setenv("ENV_API_KEY", "super-secret-env-value")
    _setup_secret(tmp_path, "TEST_API_KEY", b"super-secret-file-value\n", 0o600)

    with pytest.raises(SystemExit) as stopped:
        main(["--check", "TEST_API_KEY", "ENV_API_KEY"])
    assert stopped.value.code == 0
    captured = capsys.readouterr()
    assert captured.out == "TEST_API_KEY: ok (file)\nENV_API_KEY: ok (env)\n"
    assert captured.err == ""
    assert "super-secret" not in captured.out
    assert "super-secret" not in captured.err

    _setup_secret(tmp_path, "BAD_MODE_KEY", b"super-secret-bad-mode\n", 0o644)
    with pytest.raises(SystemExit) as bad_mode:
        main(["--check", "BAD_MODE_KEY"])
    assert bad_mode.value.code == 1
    bad_captured = capsys.readouterr()
    assert "chmod 600" in bad_captured.err
    assert "super-secret-bad-mode" not in bad_captured.out
    assert "super-secret-bad-mode" not in bad_captured.err

    with pytest.raises(SystemExit) as missing:
        main(["--check", "MISSING_KEY"])
    assert missing.value.code == 1
    assert "cannot read personal secret" in capsys.readouterr().err


@pytest.mark.parametrize(
    ("argv", "expected"),
    [
        ([], "usage:"),
        (["TEST_API_KEY"], "usage:"),
        (["bad-name", sys.executable], "uppercase environment variable name"),
        (["UV_PUBLISH_TOKEN", sys.executable], "Trusted Publishing"),
        (["TEST_API_KEY", "--"], "missing COMMAND"),
        (["--check"], "usage:"),
        (["--check", "bad-name"], "uppercase environment variable name"),
        (["--check", "UV_PUBLISH_TOKEN"], "Trusted Publishing"),
        (["--set"], "usage:"),
        (["--set", "A", "B"], "usage:"),
        (["--set", "bad-name"], "uppercase environment variable name"),
        (["--set", "UV_PUBLISH_TOKEN"], "Trusted Publishing"),
    ],
)
def test_with_secret_usage_errors(argv: list[str], expected: str, capsys: pytest.CaptureFixture[str]) -> None:
    with pytest.raises(SystemExit) as stopped:
        main(argv)
    assert stopped.value.code == 2
    assert expected in capsys.readouterr().err


@pytest.mark.parametrize(
    ("argv", "expected"),
    [
        (["-h"], "usage: with-secret [-h] [-V] NAME [--] COMMAND [ARGS...]"),
        (["--help"], "usage: with-secret [-h] [-V] NAME [--] COMMAND [ARGS...]"),
        (["-V"], f"with-secret version {__version__}"),
        (["--version"], f"with-secret version {__version__}"),
    ],
)
def test_with_secret_help_and_version(argv: list[str], expected: str, capsys: pytest.CaptureFixture[str]) -> None:
    with pytest.raises(SystemExit) as stopped:
        main(argv)
    assert stopped.value.code == 0
    captured = capsys.readouterr()
    assert expected in captured.out
    if argv[0] in {"-h", "--help"}:
        assert "Exit codes:" in captured.out
        assert "Examples:" in captured.out
    assert captured.err == ""


def test_with_secret_forwards_help_flag_after_name(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.delenv("TEST_API_KEY", raising=False)
    _setup_secret(tmp_path, "TEST_API_KEY", b"synthetic-help\n", 0o600)
    calls: list[list[str]] = []
    main(["TEST_API_KEY", "--", sys.executable, "--help"], exec_fn=lambda _exe, argv, _env: calls.append(argv))
    assert calls == [[sys.executable, "--help"]]


def test_with_secret_failures_and_security_checks(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    monkeypatch.delenv("TEST_API_KEY", raising=False)

    with pytest.raises(SystemExit) as stopped:
        main(["TEST_API_KEY", "--", "nonexistent-with-secret-command"])
    assert stopped.value.code == 1
    assert "required tools are missing" in capsys.readouterr().err

    for env_val in ("", "bad\nline"):
        monkeypatch.setenv("TEST_API_KEY", env_val)
        _setup_secret(tmp_path, "TEST_API_KEY", b"synthetic-personal\n", 0o600)
        with pytest.raises(SystemExit) as stopped:
            main(["TEST_API_KEY", "--", sys.executable, "-V"])
        assert stopped.value.code == 1
        err = capsys.readouterr().err
        assert "no personal fallback" in err
        assert "synthetic-personal" not in err
    monkeypatch.delenv("TEST_API_KEY", raising=False)

    secret = tmp_path / ".config/dot/secrets/TEST_API_KEY"
    secret.unlink()
    secrets_dir = secret.parent
    secrets_dir.rmdir()
    with pytest.raises(SystemExit) as stopped:
        main(["TEST_API_KEY", sys.executable])
    assert stopped.value.code == 1
    assert "cannot read personal secret" in capsys.readouterr().err

    real_dir = tmp_path / "real_secrets"
    real_dir.mkdir(mode=0o700)
    secrets_dir.symlink_to(real_dir)
    with pytest.raises(SystemExit) as stopped:
        main(["TEST_API_KEY", sys.executable])
    assert stopped.value.code == 1
    assert "chmod 700" in capsys.readouterr().err
    secrets_dir.unlink()

    secrets_dir.mkdir(mode=0o700)
    secrets_dir.chmod(0o755)
    with pytest.raises(SystemExit) as stopped:
        main(["TEST_API_KEY", sys.executable])
    assert stopped.value.code == 1
    assert "chmod 700" in capsys.readouterr().err
    secrets_dir.chmod(0o700)

    with pytest.raises(SystemExit) as stopped:
        main(["TEST_API_KEY", sys.executable])
    assert stopped.value.code == 1
    assert "cannot read personal secret" in capsys.readouterr().err

    target = tmp_path / "other"
    target.write_text("leak\n")
    secret.symlink_to(target)
    with pytest.raises(SystemExit) as stopped:
        main(["TEST_API_KEY", sys.executable])
    assert stopped.value.code == 1
    assert "chmod 600" in capsys.readouterr().err
    secret.unlink()

    cases: list[tuple[bytes, int, str]] = [
        (b"ok\n", 0o644, "chmod 600"),
        (b"ok\n", 0o700, "chmod 600"),
        (b"a" * 65_537, 0o600, "exceeds 64 KiB"),
        (b"a\x00b", 0o600, "NUL byte"),
        (b"\xff\xfe", 0o600, "UTF-8"),
        (b"\n", 0o600, "empty or contains a line break"),
        (b"a\nb\n", 0o600, "empty or contains a line break"),
    ]
    for payload, mode, msg in cases:
        _setup_secret(tmp_path, "TEST_API_KEY", payload, mode)
        with pytest.raises(SystemExit) as stopped:
            main(["TEST_API_KEY", sys.executable])
        assert stopped.value.code == 1
        assert msg in capsys.readouterr().err

    # Special mode bits (e.g., sticky 0o1700) on the secrets directory are also rejected.
    _setup_secret(tmp_path, "TEST_API_KEY", b"ok\n", 0o600)
    secrets_dir.chmod(0o1700)
    try:
        with pytest.raises(SystemExit) as stopped:
            main(["TEST_API_KEY", sys.executable])
        assert stopped.value.code == 1
        assert "chmod 700" in capsys.readouterr().err
    finally:
        secrets_dir.chmod(0o700)

    _setup_secret(tmp_path, "TEST_API_KEY", b"synthetic-valid\n", 0o600)

    def broken_exec(_exe: str, _argv: list[str], _env: dict[str, str]) -> None:
        raise OSError(errno.EACCES, "Permission denied")

    with pytest.raises(SystemExit) as stopped:
        main(["TEST_API_KEY", sys.executable], exec_fn=broken_exec)
    assert stopped.value.code == 1
    assert "failed to execute" in capsys.readouterr().err

    secret.unlink()
    secret.mkdir(mode=0o700)
    with pytest.raises(SystemExit) as stopped:
        main(["TEST_API_KEY", sys.executable])
    assert stopped.value.code == 1
    assert "chmod 600" in capsys.readouterr().err


@pytest.mark.parametrize("flag", ["--help", "--version"])
def test_with_secret_closed_stdout_pipe_exits_141_without_stderr_noise(
    flag: str, monkeypatch: pytest.MonkeyPatch
) -> None:
    env = os.environ | {"PYTHONPATH": str(Path(__file__).resolve().parents[1] / "src")}
    proc = subprocess.Popen(
        [sys.executable, "-c", "import sys; from fmind_dot.with_secret import main; main(sys.argv[1:])", flag],
        env=env,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
    )
    assert proc.stdout is not None
    proc.stdout.close()
    _out, err = proc.communicate(timeout=5)
    assert proc.returncode == 141
    assert err == b""

    monkeypatch.setattr(sys.stdout, "write", lambda _s: (_ for _ in ()).throw(BrokenPipeError()))
    with pytest.raises(SystemExit) as stopped:
        main([flag])
    assert stopped.value.code == 141

    class NoFilenoPipe:
        def write(self, _text: str) -> int:
            raise BrokenPipeError

    monkeypatch.setattr(sys, "stdout", NoFilenoPipe())
    with pytest.raises(SystemExit) as stopped_attr:
        main([flag])
    assert stopped_attr.value.code == 141


def test_with_secret_set_interactive_and_zellij_pane(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    # Interactive TTY prompt saves 0600 inside 0700 dir without echoing value.
    with pytest.raises(SystemExit) as saved:
        main(["--set", "DEMO_TOKEN"], prompt_fn=lambda _p: "super-secret-value")
    assert saved.value.code == 0
    captured = capsys.readouterr()
    assert "DEMO_TOKEN: saved (0600)" in captured.out
    assert "super-secret-value" not in captured.out
    assert "super-secret-value" not in captured.err
    secret = tmp_path / ".config/dot/secrets/DEMO_TOKEN"
    assert secret.read_bytes() == b"super-secret-value\n"
    assert (secret.stat().st_mode & 0o777) == 0o600
    assert (secret.parent.stat().st_mode & 0o777) == 0o700

    # Empty input or Ctrl-C cancels without modifying the existing secret.
    with pytest.raises(SystemExit) as empty_cancel:
        main(["--set", "DEMO_TOKEN"], prompt_fn=lambda _p: "")
    assert empty_cancel.value.code == 1
    assert "cancelled" in capsys.readouterr().err
    assert secret.read_bytes() == b"super-secret-value\n"

    def _raise_eof(_prompt: str) -> str:
        raise EOFError

    with pytest.raises(SystemExit) as eof_cancel:
        main(["--set", "DEMO_TOKEN"], prompt_fn=_raise_eof)
    assert eof_cancel.value.code == 1
    assert "cancelled" in capsys.readouterr().err

    # Symlink target is refused before prompting.
    target = tmp_path / "external"
    target.write_text("other\n", encoding="utf-8")
    link = tmp_path / ".config/dot/secrets/LINKED_TOKEN"
    link.symlink_to(target)
    with pytest.raises(SystemExit) as sym_err:
        main(["--set", "LINKED_TOKEN"], prompt_fn=lambda _p: "nope")
    assert sym_err.value.code == 1
    assert "symlink" in capsys.readouterr().err
    link.unlink()

    # Non-TTY outside Zellij fails closed with actionable hint.
    monkeypatch.setattr(sys.stdin, "isatty", lambda: False)
    monkeypatch.setattr(sys.stderr, "isatty", lambda: False)
    monkeypatch.delenv("ZELLIJ", raising=False)
    monkeypatch.delenv("WITH_SECRET_IN_PANE", raising=False)
    with pytest.raises(SystemExit) as headless:
        main(["--set", "HEADLESS_TOKEN"])
    assert headless.value.code == 1
    assert "with-secret --set HEADLESS_TOKEN" in capsys.readouterr().err

    # Non-TTY inside Zellij spawns a floating pane and verifies both status marker and secret file.
    fake_bin = tmp_path / "bin"
    fake_bin.mkdir()
    fake_zellij = fake_bin / "zellij"
    fake_zellij.write_text("#!/bin/sh\nexit 0\n", encoding="utf-8")
    fake_zellij.chmod(0o755)
    monkeypatch.setenv("ZELLIJ", "0")
    monkeypatch.setenv("PATH", f"{fake_bin}:{os.environ.get('PATH', '')}")

    seen_cmds: list[list[str]] = []

    def fake_pane_success(cmd: list[str]) -> int:
        seen_cmds.append(cmd)
        status_arg = next(a for a in cmd if a.startswith("WITH_SECRET_STATUS_FILE="))
        Path(status_arg.split("=", 1)[1]).write_text("ok\n", encoding="utf-8")
        _setup_secret(tmp_path, "PANE_TOKEN", b"pane-secret\n", 0o600)
        return 0

    with pytest.raises(SystemExit) as pane_ok:
        main(["--set", "PANE_TOKEN"], pane_fn=fake_pane_success)
    assert pane_ok.value.code == 0
    out = capsys.readouterr().out
    assert "PANE_TOKEN: saved (0600)" in out
    assert "pane-secret" not in out
    assert "--floating" in seen_cmds[0]
    assert "--block-until-exit" in seen_cmds[0]
    assert "Secret: PANE_TOKEN" in seen_cmds[0]

    # Closing the pane early without writing status fails closed even if an old secret existed.
    with pytest.raises(SystemExit) as pane_closed:
        main(["--set", "PANE_TOKEN"], pane_fn=lambda _cmd: 0)
    assert pane_closed.value.code == 1
    assert "cancelled or failed" in capsys.readouterr().err

    # Recursion guard inside Zellij pane fails closed.
    monkeypatch.setenv("WITH_SECRET_IN_PANE", "1")
    with pytest.raises(SystemExit) as recursion:
        main(["--set", "PANE_TOKEN"])
    assert recursion.value.code == 1
    assert "interactive terminal required" in capsys.readouterr().err


def test_with_secret_set_handles_non_dir_secrets_and_hardens_pane_status(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    # Existing regular file at ~/.config/dot/secrets exits cleanly with code 1 instead of FileExistsError.
    dot_dir = tmp_path / ".config/dot"
    dot_dir.mkdir(parents=True)
    (dot_dir / "secrets").write_text("not-a-dir\n", encoding="utf-8")
    with pytest.raises(SystemExit) as non_dir:
        main(["--set", "DEMO_TOKEN"], prompt_fn=lambda _p: "val")
    assert non_dir.value.code == 1
    assert "chmod 700" in capsys.readouterr().err
    (dot_dir / "secrets").unlink()

    # Ambient WITH_SECRET_STATUS_FILE outside with-secret tmpdir is never truncated even with WITH_SECRET_IN_PANE=1.
    decoy = tmp_path / "decoy.txt"
    decoy.write_text("keep-me\n", encoding="utf-8")
    decoy.chmod(0o600)
    monkeypatch.setenv("WITH_SECRET_STATUS_FILE", str(decoy))
    monkeypatch.setenv("WITH_SECRET_IN_PANE", "1")
    with pytest.raises(SystemExit) as saved:
        main(["--set", "DEMO_TOKEN"], prompt_fn=lambda _p: "secret-val")
    assert saved.value.code == 0
    assert decoy.read_text(encoding="utf-8") == "keep-me\n"
    monkeypatch.delenv("WITH_SECRET_IN_PANE", raising=False)

    # Zellij pane invocation always uses isolated `python -I -m fmind_dot.with_secret` and pins `--cwd`.
    fake_bin = tmp_path / "bin"
    fake_bin.mkdir()
    (fake_bin / "zellij").write_text("#!/bin/sh\nexit 0\n", encoding="utf-8")
    (fake_bin / "zellij").chmod(0o755)
    (fake_bin / "with-secret").write_text("#!/bin/sh\nexit 99\n", encoding="utf-8")
    (fake_bin / "with-secret").chmod(0o755)
    monkeypatch.setattr(sys.stdin, "isatty", lambda: False)
    monkeypatch.setattr(sys.stderr, "isatty", lambda: False)
    monkeypatch.setenv("ZELLIJ", "0")
    monkeypatch.setenv("PATH", str(fake_bin))
    captured_cmds: list[list[str]] = []

    def inspect_pane(cmd: list[str]) -> int:
        captured_cmds.append(cmd)
        return 1

    with pytest.raises(SystemExit) as pane_fail:
        main(["--set", "FALLBACK_TOKEN"], pane_fn=inspect_pane)
    assert pane_fail.value.code == 1
    assert captured_cmds
    cmd = captured_cmds[0]
    assert "-I" in cmd
    assert "-m" in cmd
    assert cmd.index("-I") < cmd.index("-m")
    assert "--cwd" in cmd
    assert str(fake_bin / "with-secret") not in cmd
