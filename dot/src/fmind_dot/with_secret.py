"""Inject one validated secret into a child process environment without argv exposure."""

from __future__ import annotations

import getpass
import os
import re
import shutil
import stat
import subprocess
import sys
import tempfile
from collections.abc import Callable, Sequence
from pathlib import Path
from typing import Never

from fmind_dot.errors import suppress_broken_pipe_stdout
from fmind_dot.private_files import write_atomic_file

_NAME_RE = re.compile(r"^[A-Z_][A-Z0-9_]*$")
_MAX_SECRET_BYTES = 65_536
_SECRETS_REL = Path(".config/dot/secrets")


def _fail(message: str, code: int = 1) -> Never:
    sys.stderr.write(f"with-secret: error: {message}\n")
    raise SystemExit(code)


def _write_stdout(text: str) -> Never:
    try:
        sys.stdout.write(text)
        sys.stdout.flush()
    except BrokenPipeError:
        suppress_broken_pipe_stdout()
    raise SystemExit(0)


def _decode_secret(name: str, raw: bytes) -> str:
    if len(raw) > _MAX_SECRET_BYTES:
        _fail(f"{name}: personal secret exceeds 64 KiB")
    if b"\x00" in raw:
        _fail(f"{name}: personal secret contains a NUL byte")
    try:
        text = raw.decode("utf-8")
    except UnicodeDecodeError:
        _fail(f"{name}: personal secret is not valid UTF-8")
    val = text.rstrip("\r\n")
    if not val or "\r" in val or "\n" in val:
        _fail(f"{name}: personal secret is empty or contains a line break")
    return val


def _read_secret_file(name: str) -> str:
    secrets_dir = Path.home() / _SECRETS_REL
    try:
        dir_fd = os.open(secrets_dir, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
    except FileNotFoundError:
        _fail(f"{name}: cannot read personal secret; configure ~/.config/dot/secrets/{name}")
    except OSError:
        _fail(f"{name}: personal secret directory must be an owner-only directory (chmod 700)")
    try:
        dir_st = os.fstat(dir_fd)
        if dir_st.st_uid != os.getuid() or (stat.S_IMODE(dir_st.st_mode) & ~0o700) != 0:
            _fail(f"{name}: personal secret directory must be an owner-only directory (chmod 700)")
        try:
            fd = os.open(name, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=dir_fd)
        except FileNotFoundError:
            _fail(f"{name}: cannot read personal secret; configure ~/.config/dot/secrets/{name}")
        except OSError:
            _fail(f"{name}: personal secret must be an owner-only regular file (chmod 600)")
        try:
            st = os.fstat(fd)
            if not stat.S_ISREG(st.st_mode) or st.st_uid != os.getuid() or (stat.S_IMODE(st.st_mode) & ~0o600) != 0:
                _fail(f"{name}: personal secret must be an owner-only regular file (chmod 600)")
            chunks: list[bytes] = []
            remaining = _MAX_SECRET_BYTES + 1
            while remaining > 0 and (chunk := os.read(fd, remaining)):
                chunks.append(chunk)
                remaining -= len(chunk)
            raw = b"".join(chunks)
        finally:
            os.close(fd)
    finally:
        os.close(dir_fd)
    return _decode_secret(name, raw)


def _validate_name(name: str) -> None:
    if not _NAME_RE.fullmatch(name):
        _fail("NAME: expected an uppercase environment variable name", 2)
    # PyPI packages publish through Trusted Publishing in CI, not a personal token.
    if name == "UV_PUBLISH_TOKEN":
        _fail("NAME: PyPI publishing uses Trusted Publishing, not a personal token", 2)


def _resolve_secret(name: str) -> str:
    if name in os.environ:
        val = os.environ[name]
        if not val or "\r" in val or "\n" in val:
            _fail(f"{name}: credential is empty or contains a line break; no personal fallback was used")
        return val
    return _read_secret_file(name)


def _verify_presence(name: str) -> bool:
    """Validate credential readability without returning its value; True if from env, False if from file."""
    if name in os.environ:
        _resolve_secret(name)
        return True
    _read_secret_file(name)
    return False


def _ensure_secrets_dir(name: str) -> Path:
    home = Path.home()
    current = home
    for part in _SECRETS_REL.parts[:-1]:
        current = current / part
        if current.is_symlink():
            _fail(f"{name}: refusing symlinked config directory: {current}")
        try:
            current.mkdir(exist_ok=True)
        except OSError:
            _fail(f"{name}: cannot create config directory: {current}")
    secrets_dir = home / _SECRETS_REL
    if secrets_dir.is_symlink():
        _fail(f"{name}: personal secret directory must be an owner-only directory (chmod 700)")
    try:
        secrets_dir.mkdir(mode=0o700, exist_ok=True)
    except OSError:
        _fail(f"{name}: personal secret directory must be an owner-only directory (chmod 700)")
    try:
        dir_fd = os.open(secrets_dir, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
    except OSError:
        _fail(f"{name}: personal secret directory must be an owner-only directory (chmod 700)")
    try:
        dir_st = os.fstat(dir_fd)
        if dir_st.st_uid != os.getuid() or (stat.S_IMODE(dir_st.st_mode) & ~0o700) != 0:
            _fail(f"{name}: personal secret directory must be an owner-only directory (chmod 700)")
    finally:
        os.close(dir_fd)
    return secrets_dir


def _inspect_set_target(secrets_dir: Path, name: str) -> bool:
    target = secrets_dir / name
    try:
        info = target.lstat()
    except FileNotFoundError:
        return False
    except OSError:
        _fail(f"{name}: unable to inspect target secret file")
    if stat.S_ISLNK(info.st_mode):
        _fail(f"{name}: refusing to overwrite symlinked secret file")
    if not stat.S_ISREG(info.st_mode):
        _fail(f"{name}: personal secret must be a regular file")
    if info.st_uid != os.getuid():
        _fail(f"{name}: personal secret must be owned by current user")
    return True


def _mark_pane_saved() -> None:
    if os.environ.get("WITH_SECRET_IN_PANE") != "1":
        return
    status_file = os.environ.get("WITH_SECRET_STATUS_FILE")
    if not status_file:
        return
    path = Path(status_file)
    try:
        tmp_root = Path(tempfile.gettempdir()).resolve()
        if (
            not path.is_absolute()
            or path.name != "status"
            or not path.parent.name.startswith("with-secret-")
            or path.parent.parent.resolve() != tmp_root
        ):
            return
    except OSError:
        return
    uid, dir_fd = os.getuid(), -1
    try:
        dir_fd = os.open(path.parent, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
        dir_st = os.fstat(dir_fd)
        if dir_st.st_uid != uid or stat.S_IMODE(dir_st.st_mode) != 0o700:
            return
        fd = os.open("status", os.O_WRONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=dir_fd)
    except OSError:
        return
    finally:
        if dir_fd >= 0:
            os.close(dir_fd)
    try:
        st = os.fstat(fd)
        if (
            not stat.S_ISREG(st.st_mode)
            or st.st_uid != uid
            or stat.S_IMODE(st.st_mode) != 0o600
            or st.st_nlink != 1
            or st.st_size != 0
        ):
            return
        os.write(fd, b"ok\n")
    except OSError:
        return
    finally:
        os.close(fd)


def _default_run_pane(cmd: list[str]) -> int:
    return subprocess.run(  # noqa: S603 - fixed local zellij binary and validated secret name
        cmd, stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, check=False
    ).returncode


def _set_secret(
    name: str,
    *,
    prompt_fn: Callable[[str], str] | None = None,
    pane_fn: Callable[[list[str]], int] | None = None,
) -> Never:
    _validate_name(name)
    interactive = prompt_fn is not None or (sys.stdin.isatty() and sys.stderr.isatty())
    if interactive:
        secrets_dir = _ensure_secrets_dir(name)
        exists = _inspect_set_target(secrets_dir, name)
        target = secrets_dir / name
        note = "replaces existing; empty cancels" if exists else "new file; empty cancels"
        sys.stderr.write(f"Target: ~/.config/dot/secrets/{name} (chmod 0600, hidden input; {note})\n")
        sys.stderr.flush()
        reader = prompt_fn or getpass.getpass
        try:
            raw = reader(f"Enter value for {name}: ")
        except KeyboardInterrupt, EOFError:
            _fail(f"{name}: cancelled")
        if not raw:
            _fail(f"{name}: cancelled")
        validated = _decode_secret(name, raw.encode("utf-8"))
        try:
            write_atomic_file(target, (validated + "\n").encode("utf-8"), mode=0o600)
        except OSError as error:
            _fail(f"{name}: failed to write secret: {error.strerror or error}")
        _mark_pane_saved()
        _write_stdout(f"{name}: saved (0600)\n")

    if os.environ.get("WITH_SECRET_IN_PANE") == "1":
        _fail(f"{name}: interactive terminal required inside Zellij pane")
    zellij = shutil.which("zellij") if os.environ.get("ZELLIJ") else None
    if zellij is None:
        _fail(
            f"{name}: interactive terminal or Zellij session required; run 'with-secret --set {name}' in your terminal"
        )
    secrets_dir = _ensure_secrets_dir(name)
    _inspect_set_target(secrets_dir, name)
    env_bin = "/usr/bin/env" if os.access("/usr/bin/env", os.X_OK) else "env"
    inner = [sys.executable, "-I", "-m", "fmind_dot.with_secret", "--set", name]
    with tempfile.TemporaryDirectory(prefix="with-secret-") as tmp:
        status_path = Path(tmp).resolve() / "status"
        fd = os.open(status_path, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600)
        os.close(fd)
        cmd = [
            zellij,
            "run",
            "--floating",
            "--close-on-exit",
            "--block-until-exit",
            "--cwd",
            str(secrets_dir),
            "--name",
            f"Secret: {name}",
            "--x",
            "15%",
            "--y",
            "30%",
            "--width",
            "70%",
            "--height",
            "40%",
            "--",
            env_bin,
            "WITH_SECRET_IN_PANE=1",
            f"WITH_SECRET_STATUS_FILE={status_path}",
            *inner,
        ]
        try:
            rc = (pane_fn or _default_run_pane)(cmd)
        except OSError as error:
            _fail(f"{name}: failed to open Zellij pane: {error.strerror or error}")
        try:
            saved_ok = rc == 0 and status_path.read_text(encoding="utf-8") == "ok\n"
        except OSError, UnicodeDecodeError:
            saved_ok = False
    if not saved_ok:
        _fail(f"{name}: cancelled or failed in Zellij pane")
    _read_secret_file(name)
    _write_stdout(f"{name}: saved (0600)\n")


def main(
    argv: Sequence[str] | None = None,
    *,
    exec_fn: Callable[[str, list[str], dict[str, str]], object] = os.execve,
    prompt_fn: Callable[[str], str] | None = None,
    pane_fn: Callable[[list[str]], int] | None = None,
) -> None:
    """Run COMMAND with NAME injected into its child environment only."""
    args = list(sys.argv[1:] if argv is None else argv)
    if args and args[0] in {"-h", "--help"}:
        _write_stdout(
            "usage: with-secret [-h] [-V] NAME [--] COMMAND [ARGS...]\n"
            "       with-secret --check NAME [NAME...]\n"
            "       with-secret --set NAME\n\n"
            "Run COMMAND with NAME injected into its child environment only, verify\n"
            "that secrets exist and satisfy safety checks, or store a secret via hidden TTY input\n"
            "(opening a floating Zellij pane when called non-interactively inside Zellij).\n\n"
            "options:\n"
            "  -h, --help     show this help message and exit\n"
            "  -V, --version  show program's version number and exit\n"
            "  --check        verify secret presence and permissions without executing a command\n"
            "  --set          store one secret in ~/.config/dot/secrets/NAME (0600) without echoing\n\n"
            "Exit codes: 0 help/version, check/set ok, or child exit 0; 1 missing, cancelled, or unsafe secret, or exec error; "
            "2 usage error (missing args, invalid NAME, or retired UV_PUBLISH_TOKEN); else child exit code.\n\n"
            "Examples: with-secret --check INOREADER_APP_KEY · with-secret --set INOREADER_APP_KEY · "
            "with-secret INOREADER_APP_KEY -- <command>\n"
        )
    if args and args[0] in {"-V", "--version"}:
        from fmind_dot import __version__

        _write_stdout(f"with-secret version {__version__}\n")
    if args and args[0] == "--check":
        names = args[1:]
        if not names:
            _fail("usage: with-secret --check NAME [NAME...]", 2)
        for name in names:
            _validate_name(name)
        lines = [f"{name}: ok ({'env' if _verify_presence(name) else 'file'})\n" for name in names]
        _write_stdout("".join(lines))
    if args and args[0] == "--set":
        if len(args) != 2:
            _fail("usage: with-secret --set NAME", 2)
        _set_secret(args[1], prompt_fn=prompt_fn, pane_fn=pane_fn)
    if len(args) < 2:
        _fail("usage: with-secret [-h] [-V] NAME [--] COMMAND [ARGS...]", 2)
    name = args[0]
    _validate_name(name)
    cmd = args[2:] if args[1] == "--" else args[1:]
    if not cmd:
        _fail("missing COMMAND after --", 2)
    executable = shutil.which(cmd[0])
    if executable is None:
        _fail(f"required tools are missing: {cmd[0]}")
    val = _resolve_secret(name)
    try:
        exec_fn(executable, cmd, {**os.environ, name: val})
    except OSError as error:
        _fail(f"failed to execute {cmd[0]}: {error.strerror or error}")


if __name__ == "__main__":
    main()
