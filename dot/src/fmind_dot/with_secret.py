"""Inject one validated secret into a child process environment without argv exposure."""

from __future__ import annotations

import getpass
import os
import re
import shutil
import stat
import sys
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


def _open_secrets_dir(name: str, *, create: bool = False) -> tuple[Path, int]:
    home = Path.home()
    secrets_dir = home / _SECRETS_REL
    if create:
        current = home
        for part in _SECRETS_REL.parts[:-1]:
            current = current / part
            if current.is_symlink():
                _fail(f"{name}: refusing symlinked config directory: {current}")
            try:
                current.mkdir(exist_ok=True)
            except OSError:
                _fail(f"{name}: cannot create config directory: {current}")
        if secrets_dir.is_symlink():
            _fail(f"{name}: personal secret directory must be an owner-only directory (chmod 700)")
        try:
            secrets_dir.mkdir(mode=0o700, exist_ok=True)
        except OSError:
            _fail(f"{name}: personal secret directory must be an owner-only directory (chmod 700)")
    try:
        dir_fd = os.open(secrets_dir, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
    except FileNotFoundError:
        _fail(f"{name}: cannot read personal secret; configure ~/.config/dot/secrets/{name}")
    except OSError:
        _fail(f"{name}: personal secret directory must be an owner-only directory (chmod 700)")
    dir_st = os.fstat(dir_fd)
    if dir_st.st_uid != os.getuid() or (stat.S_IMODE(dir_st.st_mode) & ~0o700) != 0:
        os.close(dir_fd)
        _fail(f"{name}: personal secret directory must be an owner-only directory (chmod 700)")
    return secrets_dir, dir_fd


def _read_secret_file(name: str) -> str:
    _, dir_fd = _open_secrets_dir(name)
    try:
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


def _set_secret(name: str, *, prompt_fn: Callable[[str], str] | None = None) -> Never:
    _validate_name(name)
    if prompt_fn is None and not (sys.stdin.isatty() and sys.stderr.isatty()):
        _fail(f"{name}: interactive terminal required; run 'with-secret --set {name}' in your terminal")
    secrets_dir, dir_fd = _open_secrets_dir(name, create=True)
    os.close(dir_fd)
    exists = _inspect_set_target(secrets_dir, name)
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
        write_atomic_file(secrets_dir / name, (validated + "\n").encode("utf-8"), mode=0o600)
    except OSError as error:
        _fail(f"{name}: failed to write secret: {error.strerror or error}")
    _write_stdout(f"{name}: saved (0600)\n")


def main(
    argv: Sequence[str] | None = None,
    *,
    exec_fn: Callable[[str, list[str], dict[str, str]], object] = os.execve,
    prompt_fn: Callable[[str], str] | None = None,
) -> None:
    """Run COMMAND with NAME injected into its child environment only."""
    args = list(sys.argv[1:] if argv is None else argv)
    if args and args[0] in {"-h", "--help"}:
        _write_stdout(
            "usage: with-secret [-h] [-V] NAME [--] COMMAND [ARGS...]\n"
            "       with-secret --check NAME [NAME...]\n"
            "       with-secret --set NAME\n\n"
            "Run COMMAND with NAME injected into its child environment only, verify\n"
            "that secrets exist and satisfy safety checks, or store a secret via hidden TTY input.\n\n"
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
        _set_secret(args[1], prompt_fn=prompt_fn)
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
