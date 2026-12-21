#!/usr/bin/env python3
"""Copy UTF-8 stdin to the local system clipboard and verify its bytes."""

import argparse
import base64
import os
import shutil
import stat
import subprocess
import sys
import tempfile
from pathlib import Path
from typing import IO, Any

LIMIT = 1024 * 1024  # Clipboard deliverables are short; larger content belongs in a file.
OSC52_LIMIT = 74_994  # ~100 KiB base64 payload limit widely supported by terminals.
TIMEOUT = 5


def is_android_vm() -> bool:
    """Detect Android AVF Linux VMs where local Xwayland clipboards never sync to the host."""
    if not sys.platform.startswith("linux") or not hasattr(os, "uname"):
        return False
    return "android" in os.uname().release.lower()


def has_wayland_socket() -> bool:
    """Return True only when WAYLAND_DISPLAY resolves to an existing Unix socket."""
    display = os.environ.get("WAYLAND_DISPLAY", "")
    if not display:
        return False
    runtime = os.environ.get("XDG_RUNTIME_DIR", "")
    if os.path.isabs(display):
        path = display
    elif runtime:
        path = os.path.join(runtime, display)
    else:
        return False
    try:
        return stat.S_ISSOCK(os.stat(path).st_mode)
    except OSError:
        return False


def commands() -> tuple[list[str], list[str]]:
    """Choose the native backend without probing or reading clipboard contents."""
    if sys.platform == "darwin":
        pbcopy, pbpaste = shutil.which("pbcopy"), shutil.which("pbpaste")
        if pbcopy and pbpaste:
            return [pbcopy], [pbpaste]
        raise RuntimeError("macOS requires pbcopy and pbpaste in PATH")
    if sys.platform.startswith("linux"):
        xclip = shutil.which("xclip")
        copy, paste = shutil.which("wl-copy"), shutil.which("wl-paste")
        x11 = ([xclip, "-selection", "clipboard"], [xclip, "-selection", "clipboard", "-o"]) if xclip else None
        wayland = ([copy, "--type", "text/plain;charset=utf-8"], [paste, "--no-newline"]) if copy and paste else None
        if has_wayland_socket() and wayland:
            return wayland
        if os.environ.get("DISPLAY") and x11 and not is_android_vm():
            return x11
        raise RuntimeError(
            "Linux requires WAYLAND_DISPLAY with wl-copy and wl-paste, or DISPLAY with xclip "
            "(or a TTY/Zellij session for OSC 52)"
        )
    raise RuntimeError("supported platforms: macOS and Linux")


def _osc52_sequence(payload: bytes) -> bytes:
    if len(payload) > OSC52_LIMIT:
        raise ValueError(
            f"{len(payload)} bytes exceeds the {OSC52_LIMIT}-byte OSC 52 limit; write the content to a file instead"
        )
    return b"\x1b]52;c;" + base64.b64encode(payload) + b"\x07"


def _emit_osc52(payload: bytes) -> str:
    seq = _osc52_sequence(payload)
    if sys.stdout.isatty():
        sys.stdout.buffer.write(seq)
        sys.stdout.buffer.flush()
        return f"Sent {len(payload)} UTF-8 bytes via OSC 52 (unverified; terminal owns clipboard)."
    zellij = shutil.which("zellij") if os.environ.get("ZELLIJ") and not os.environ.get("CLIPBOARD_IN_PANE") else None
    if zellij is None:
        raise RuntimeError("OSC 52 requires an interactive TTY or a Zellij session")
    with tempfile.TemporaryDirectory(prefix="clipboard-osc52-") as tmp:
        payload_path = Path(tmp) / "payload"
        fd = os.open(payload_path, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600)
        with os.fdopen(fd, "wb") as handle:
            handle.write(payload)
        cmd = [
            zellij,
            "run",
            "--floating",
            "--no-focus",
            "--close-on-exit",
            "--block-until-exit",
            "--",
            "env",
            "CLIPBOARD_IN_PANE=1",
            sys.executable,
            "-I",
            str(Path(__file__).resolve()),
            "--emit-osc52-file",
            str(payload_path),
        ]
        res = subprocess.run(
            cmd,
            stdin=subprocess.DEVNULL,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.PIPE,
            timeout=TIMEOUT,
            check=False,
        )
    if res.returncode != 0:
        detail = " ".join(res.stderr[-300:].decode("utf-8", "replace").split())
        suffix = f": {detail}" if detail else ""
        raise RuntimeError(f"zellij OSC 52 fallback failed (exit {res.returncode}){suffix}")
    return f"Sent {len(payload)} UTF-8 bytes via OSC 52 through Zellij (unverified; terminal owns clipboard)."


def environment() -> dict[str, str]:
    """pbcopy and pbpaste transcode through the locale; pin UTF-8 so read-back matches."""
    env = dict(os.environ)
    if sys.platform == "darwin":
        env["LC_CTYPE"] = "UTF-8"
    return env


def diagnostics(errors: IO[bytes]) -> str:
    """Return a short tail of the native tool's stderr; it never contains the payload."""
    errors.seek(0)
    text = " ".join(errors.read()[-300:].decode("utf-8", "replace").split())
    return f": {text}" if text else ""


def copy_text(payload: bytes, *, keep_final_newline: bool = False, osc52: bool = False) -> str:
    if not keep_final_newline and payload.endswith(b"\n"):
        payload = payload[:-1]  # A heredoc always appends one newline.
    if not payload:
        raise ValueError("nothing to copy; select a deliverable before invoking the helper")
    if len(payload) > LIMIT:
        raise ValueError(f"{len(payload)} bytes exceeds the {LIMIT}-byte limit; write the content to a file instead")
    payload.decode("utf-8")
    if b"\0" in payload:
        raise ValueError("clipboard text must not contain NUL bytes")
    if osc52:
        return _emit_osc52(payload)
    try:
        copy, paste = commands()
    except RuntimeError:
        if sys.platform.startswith("linux") and (
            sys.stdout.isatty() or (os.environ.get("ZELLIJ") and shutil.which("zellij"))
        ):
            return _emit_osc52(payload)
        raise
    env = environment()
    # Clipboard owners fork and keep serving the selection. Pipes inherited by
    # those children would keep subprocess.run(capture_output=True) waiting.
    with tempfile.TemporaryFile() as errors:
        written = subprocess.run(
            copy, input=payload, stdout=subprocess.DEVNULL, stderr=errors, env=env, timeout=TIMEOUT, check=False
        )
        if written.returncode:
            raise RuntimeError(f"{Path(copy[0]).name} failed (exit {written.returncode}){diagnostics(errors)}")
        errors.seek(0)
        errors.truncate()
        read = subprocess.run(
            paste,
            stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE,
            stderr=errors,
            env=env,
            timeout=TIMEOUT,
            check=False,
        )
        if read.returncode:
            raise RuntimeError(
                f"{Path(paste[0]).name} failed (exit {read.returncode}); verification unavailable{diagnostics(errors)}"
            )
    if read.stdout != payload:
        raise RuntimeError("clipboard read-back differs from the selected text; clipboard state is uncertain")
    return f"Copied {len(payload)} UTF-8 bytes via {Path(copy[0]).name}; clipboard verified."


def _emit_osc52_from_file(path_str: str) -> int:
    path = Path(path_str)
    fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW)
    with os.fdopen(fd, "rb") as handle:
        raw = handle.read(OSC52_LIMIT + 1)
    if not raw or len(raw) > OSC52_LIMIT or b"\0" in raw:
        return 1
    raw.decode("utf-8")
    seq = _osc52_sequence(raw)
    if not sys.stdout.isatty():
        return 1
    sys.stdout.buffer.write(seq)
    sys.stdout.buffer.flush()
    return 0


def main(argv: list[str] | None = None) -> int:
    parser_kwargs: dict[str, Any] = {"suggest_on_error": True} if sys.version_info >= (3, 14) else {}
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False, **parser_kwargs)
    parser.add_argument(
        "--keep-final-newline", action="store_true", help="keep one trailing newline instead of stripping it"
    )
    parser.add_argument(
        "--osc52", action="store_true", help="send clipboard bytes via OSC 52 (direct TTY or Zellij PTY)"
    )
    parser.add_argument("--emit-osc52-file", dest="emit_osc52_file", help=argparse.SUPPRESS)
    args = parser.parse_args(argv)
    try:
        if args.emit_osc52_file:
            return _emit_osc52_from_file(args.emit_osc52_file)
        payload = sys.stdin.buffer.read(LIMIT + 2)  # One optional newline plus one byte to detect excess.
        sys.stdout.write(copy_text(payload, keep_final_newline=args.keep_final_newline, osc52=args.osc52) + "\n")
    except UnicodeDecodeError:
        sys.stderr.write("Clipboard error: input is not valid UTF-8.\n")
        return 1
    except (ValueError, RuntimeError, OSError) as error:
        sys.stderr.write(f"Clipboard error: {error}\n")
        return 1
    except subprocess.TimeoutExpired:
        sys.stderr.write(
            "Clipboard error: native command timed out; check the local display session. Clipboard state is uncertain.\n"
        )
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
