from __future__ import annotations

import errno
import os
import shutil
import subprocess
import sys
from collections.abc import Callable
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
    ("argv", "expected"), [("-h", "usage:"), ("--help", "usage:"), ("-V", __version__), ("--version", __version__)]
)
def test_with_secret_help_and_version(argv: str, expected: str, capsys: pytest.CaptureFixture[str]) -> None:
    with pytest.raises(SystemExit) as stopped:
        main([argv])
    assert stopped.value.code == 0
    captured = capsys.readouterr()
    assert expected in captured.out
    assert captured.err == ""


def test_with_secret_real_execve_subcommand(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.delenv("EXEC_SECRET", raising=False)
    _setup_secret(tmp_path, "EXEC_SECRET", b"real-exec-secret\n", 0o600)
    env = os.environ | {"HOME": str(tmp_path), "PYTHONPATH": str(Path(__file__).resolve().parents[1] / "src")}
    env.pop("EXEC_SECRET", None)
    res = subprocess.run(
        [
            sys.executable,
            "-c",
            "import sys; from fmind_dot.with_secret import main; main(sys.argv[1:])",
            "EXEC_SECRET",
            "--",
            sys.executable,
            "-c",
            "import os, sys; print(os.environ['EXEC_SECRET'], sys.argv[1:])",
            "--flag",
            "a b",
        ],
        env=env,
        capture_output=True,
        text=True,
        timeout=15,
        check=False,
    )
    assert res.returncode == 0, res.stderr
    assert res.stdout.strip() == "real-exec-secret ['--flag', 'a b']"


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

    def _expect_fail(
        argv: list[str],
        msg: str,
        *,
        exec_fn: Callable[[str, list[str], dict[str, str]], object] = os.execve,
    ) -> str:
        with pytest.raises(SystemExit) as stopped:
            main(argv, exec_fn=exec_fn)
        assert stopped.value.code == 1
        err = capsys.readouterr().err
        assert msg in err
        return err

    _expect_fail(["TEST_API_KEY", "--", "nonexistent-with-secret-command"], "required tools are missing")

    for env_val in ("", "bad\nline"):
        monkeypatch.setenv("TEST_API_KEY", env_val)
        _setup_secret(tmp_path, "TEST_API_KEY", b"synthetic-personal\n", 0o600)
        assert "synthetic-personal" not in _expect_fail(
            ["TEST_API_KEY", "--", sys.executable, "-V"], "no personal fallback"
        )
    monkeypatch.delenv("TEST_API_KEY", raising=False)

    secret = tmp_path / ".config/dot/secrets/TEST_API_KEY"
    secrets_dir = secret.parent
    secret.unlink()
    secrets_dir.rmdir()
    _expect_fail(["TEST_API_KEY", sys.executable], "cannot read personal secret")

    real_dir = tmp_path / "real_secrets"
    real_dir.mkdir(mode=0o700)
    secrets_dir.symlink_to(real_dir)
    _expect_fail(["TEST_API_KEY", sys.executable], "chmod 700")
    secrets_dir.unlink()

    secrets_dir.mkdir(mode=0o700)
    secrets_dir.chmod(0o755)
    _expect_fail(["TEST_API_KEY", sys.executable], "chmod 700")
    secrets_dir.chmod(0o700)
    _expect_fail(["TEST_API_KEY", sys.executable], "cannot read personal secret")

    target = tmp_path / "other"
    target.write_text("leak\n")
    secret.symlink_to(target)
    _expect_fail(["TEST_API_KEY", sys.executable], "chmod 600")
    secret.unlink()

    for payload, mode, msg in (
        (b"ok\n", 0o644, "chmod 600"),
        (b"ok\n", 0o700, "chmod 600"),
        (b"a" * 65_537, 0o600, "exceeds 64 KiB"),
        (b"a\x00b", 0o600, "NUL byte"),
        (b"\xff\xfe", 0o600, "UTF-8"),
        (b"\n", 0o600, "empty or contains a line break"),
        (b"a\nb\n", 0o600, "empty or contains a line break"),
    ):
        _setup_secret(tmp_path, "TEST_API_KEY", payload, mode)
        _expect_fail(["TEST_API_KEY", sys.executable], msg)

    # Special mode bits (e.g., sticky 0o1700) on the secrets directory are also rejected.
    _setup_secret(tmp_path, "TEST_API_KEY", b"ok\n", 0o600)
    secrets_dir.chmod(0o1700)
    try:
        _expect_fail(["TEST_API_KEY", sys.executable], "chmod 700")
    finally:
        secrets_dir.chmod(0o700)

    def broken_exec(_exe: str, _argv: list[str], _env: dict[str, str]) -> None:
        raise OSError(errno.EACCES, "Permission denied")

    _expect_fail(["TEST_API_KEY", sys.executable], "failed to execute", exec_fn=broken_exec)

    secret.unlink()
    secret.mkdir(mode=0o700)
    _expect_fail(["TEST_API_KEY", sys.executable], "chmod 600")


def test_with_secret_closed_stdout_pipe_exits_141_without_stderr_noise(monkeypatch: pytest.MonkeyPatch) -> None:
    env = os.environ | {"PYTHONPATH": str(Path(__file__).resolve().parents[1] / "src")}
    with subprocess.Popen(
        [sys.executable, "-c", "import sys; from fmind_dot.with_secret import main; main(sys.argv[1:])", "--version"],
        env=env,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
    ) as proc:
        assert proc.stdout is not None
        proc.stdout.close()
        try:
            _out, err = proc.communicate(timeout=15)
        except subprocess.TimeoutExpired:
            proc.kill()
            proc.communicate()
            raise
    assert proc.returncode == 141
    assert err == b""

    monkeypatch.setattr(sys.stdout, "write", lambda _s: (_ for _ in ()).throw(BrokenPipeError()))
    with pytest.raises(SystemExit) as stopped:
        main(["--help"])
    assert stopped.value.code == 141

    class NoFilenoPipe:
        def write(self, _text: str) -> int:
            raise BrokenPipeError

    monkeypatch.setattr(sys, "stdout", NoFilenoPipe())
    with pytest.raises(SystemExit) as stopped_attr:
        main(["--version"])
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

    # Non-TTY fails closed with an actionable terminal hint.
    monkeypatch.setattr(sys.stdin, "isatty", lambda: False)
    monkeypatch.setattr(sys.stderr, "isatty", lambda: False)
    with pytest.raises(SystemExit) as headless:
        main(["--set", "HEADLESS_TOKEN"])
    assert headless.value.code == 1
    assert "with-secret --set HEADLESS_TOKEN" in capsys.readouterr().err

    # Existing regular file at ~/.config/dot/secrets exits cleanly with code 1 instead of FileExistsError.
    (tmp_path / ".config/dot/secrets/DEMO_TOKEN").unlink()
    (tmp_path / ".config/dot/secrets").rmdir()
    (tmp_path / ".config/dot/secrets").write_text("not-a-dir\n", encoding="utf-8")
    with pytest.raises(SystemExit) as non_dir:
        main(["--set", "DEMO_TOKEN"], prompt_fn=lambda _p: "val")
    assert non_dir.value.code == 1
    assert "chmod 700" in capsys.readouterr().err
