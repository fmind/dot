"""Exercise clipboard round trips without touching the desktop clipboard."""

import io
import os
import socket
import subprocess
import sys
import tempfile
from pathlib import Path
from types import ModuleType

import pytest

from repo_helpers import ROOT, load_script

SCRIPT = ROOT / "skills/clipboard/scripts/copy.py"


@pytest.fixture
def clipboard(monkeypatch: pytest.MonkeyPatch) -> ModuleType:
    module = load_script("clipboard_copy", SCRIPT)
    # Fake tools are Python scripts; a loaded host can exceed the 5 s production timeout.
    monkeypatch.setattr(module, "TIMEOUT", 60)
    return module


def backend(tmp_path: Path, monkeypatch: pytest.MonkeyPatch, names: tuple[str, ...], *, mode: str = "ok") -> Path:
    store = tmp_path / "clipboard"
    monkeypatch.setenv("PATH", str(tmp_path))
    monkeypatch.setenv("FAKE_CLIPBOARD", str(store))
    monkeypatch.setenv("FAKE_MODE", mode)
    for name in names:
        tool = tmp_path / name
        tool.write_text(
            f"#!{sys.executable}\n"
            "import os,sys\nfrom pathlib import Path\n"
            "store=Path(os.environ['FAKE_CLIPBOARD'])\n"
            "mode=os.environ['FAKE_MODE']\n"
            "if mode=='fail': sys.stderr.write(\"Error: Can't open display\\n\"); sys.exit(7)\n"
            "if mode=='hang': import time; time.sleep(30)\n"
            "reading=Path(sys.argv[0]).name in ('pbpaste','wl-paste') or '-o' in sys.argv\n"
            "if reading:\n"
            "    sys.stdout.buffer.write(b'changed' if mode=='mismatch' else store.read_bytes())\n"
            "else:\n"
            "    store.write_bytes(sys.stdin.buffer.read())\n"
        )
        tool.chmod(0o700)
    return store


@pytest.mark.parametrize(
    ("platform", "names", "display", "wayland", "expected"),
    [
        ("darwin", ("pbcopy", "pbpaste"), "", "", "pbcopy"),
        ("linux", ("xclip", "wl-copy", "wl-paste"), ":0", "wayland-0", "wl-copy"),
        ("linux", ("xclip", "wl-copy", "wl-paste"), ":0", "", "xclip"),
        ("linux", ("wl-copy", "wl-paste"), "", "wayland-0", "wl-copy"),
    ],
)
def test_native_round_trip_preserves_literal_utf8(
    clipboard: ModuleType,
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    platform: str,
    names: tuple[str, ...],
    display: str,
    wayland: str,
    expected: str,
) -> None:
    store = backend(tmp_path, monkeypatch, names)
    monkeypatch.setattr(clipboard, "is_android_vm", lambda: False)
    monkeypatch.setattr(sys, "platform", platform)
    monkeypatch.setenv("DISPLAY", display)
    monkeypatch.setenv("WAYLAND_DISPLAY", wayland)
    payload = "Médéric 🦊\n`literal` $(touch should-not-exist)\n\n".encode()
    if wayland:
        # Use a short directory so the Unix socket path stays below the 108-byte sun_path limit.
        with tempfile.TemporaryDirectory(prefix="wl-") as runtime_dir, socket.socket(socket.AF_UNIX) as sock:
            sock.bind(os.path.join(runtime_dir, wayland))
            monkeypatch.setenv("XDG_RUNTIME_DIR", runtime_dir)
            result = clipboard.copy_text(payload)
    else:
        monkeypatch.setenv("XDG_RUNTIME_DIR", str(tmp_path))
        result = clipboard.copy_text(payload)
    assert store.read_bytes() == payload[:-1]
    assert "verified" in result
    assert expected in result
    assert "Médéric" not in result
    assert not (tmp_path / "should-not-exist").exists()


def test_dangling_wayland_socket_falls_back_to_xclip_or_osc52(
    clipboard: ModuleType, tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    store = backend(tmp_path, monkeypatch, ("xclip", "wl-copy", "wl-paste"))
    monkeypatch.setattr(sys, "platform", "linux")
    monkeypatch.setenv("XDG_RUNTIME_DIR", str(tmp_path))
    monkeypatch.setenv("DISPLAY", ":0")
    monkeypatch.setenv("WAYLAND_DISPLAY", "wayland-proxy-0")

    # Non-socket file at WAYLAND_DISPLAY must not be treated as a live Wayland server.
    (tmp_path / "wayland-proxy-0").write_bytes(b"")
    monkeypatch.setattr(clipboard, "is_android_vm", lambda: False)
    result = clipboard.copy_text(b"desktop")
    assert "xclip" in result
    assert store.read_bytes() == b"desktop"

    # Missing socket on Android AVF skips both Wayland and unsynced Xwayland, falling back to OSC 52.
    (tmp_path / "wayland-proxy-0").unlink()
    buf = io.BytesIO()
    monkeypatch.setattr(sys, "stdout", type("FakeTTY", (), {"isatty": lambda _self: True, "buffer": buf})())
    monkeypatch.setattr(clipboard, "is_android_vm", lambda: True)
    avf_result = clipboard.copy_text(b"avf")
    assert "OSC 52" in avf_result
    assert buf.getvalue() == b"\x1b]52;c;YXZm\x07"


@pytest.mark.parametrize("payload", [b"", b"\xff", b"a\0b"])
def test_invalid_payload_preserves_existing_clipboard(
    clipboard: ModuleType, tmp_path: Path, monkeypatch: pytest.MonkeyPatch, payload: bytes
) -> None:
    store = backend(tmp_path, monkeypatch, ("pbcopy", "pbpaste"))
    monkeypatch.setattr(sys, "platform", "darwin")
    store.write_bytes(b"preserve")
    with pytest.raises(ValueError, match=r"nothing to copy|utf-8|NUL"):
        clipboard.copy_text(payload)
    assert store.read_bytes() == b"preserve"


@pytest.mark.parametrize(("mode", "message"), [("fail", "exit 7"), ("mismatch", "differs")])
def test_failed_copy_never_reports_success(
    clipboard: ModuleType, tmp_path: Path, monkeypatch: pytest.MonkeyPatch, mode: str, message: str
) -> None:
    backend(tmp_path, monkeypatch, ("pbcopy", "pbpaste"), mode=mode)
    monkeypatch.setattr(sys, "platform", "darwin")
    with pytest.raises(RuntimeError, match=message):
        clipboard.copy_text(b"private content")


def test_headless_session_preserves_existing_clipboard(
    clipboard: ModuleType, tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    store = backend(tmp_path, monkeypatch, ("xclip", "wl-copy", "wl-paste"))
    monkeypatch.setattr(sys, "platform", "linux")
    monkeypatch.delenv("DISPLAY", raising=False)
    monkeypatch.delenv("WAYLAND_DISPLAY", raising=False)
    monkeypatch.delenv("ZELLIJ", raising=False)
    monkeypatch.setattr(sys, "stdout", type("NonTTY", (), {"isatty": lambda _self: False})())
    store.write_bytes(b"preserve")
    with pytest.raises(RuntimeError, match="DISPLAY"):
        clipboard.copy_text(b"new")
    assert store.read_bytes() == b"preserve"


@pytest.mark.parametrize(("keep", "expected"), [(False, b"command"), (True, b"command\n")])
def test_one_final_newline_is_stripped_unless_kept(
    clipboard: ModuleType, tmp_path: Path, monkeypatch: pytest.MonkeyPatch, keep: bool, expected: bytes
) -> None:
    store = backend(tmp_path, monkeypatch, ("pbcopy", "pbpaste"))
    monkeypatch.setattr(sys, "platform", "darwin")
    clipboard.copy_text(b"command\n", keep_final_newline=keep)
    assert store.read_bytes() == expected
    assert clipboard.environment()["LC_CTYPE"] == "UTF-8"


def test_lone_newline_and_oversized_payloads_are_rejected(clipboard: ModuleType) -> None:
    with pytest.raises(ValueError, match="nothing to copy"):
        clipboard.copy_text(b"\n")
    with pytest.raises(ValueError, match="limit"):
        clipboard.copy_text(b"x" * (clipboard.LIMIT + 1))


def test_main_bounds_oversized_stdin_before_touching_clipboard(
    clipboard: ModuleType, monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    class EndlessInput:
        def read(self, size: int = -1) -> bytes:
            assert 0 < size <= clipboard.LIMIT + 2, "stdin must never be read without a bound"
            return b"x" * size

    def unexpected_backend() -> None:
        pytest.fail("oversized stdin must not access the clipboard")

    monkeypatch.setattr(sys, "stdin", type("Stdin", (), {"buffer": EndlessInput()})())
    monkeypatch.setattr(clipboard, "commands", unexpected_backend)

    assert clipboard.main([]) == 1
    captured = capsys.readouterr()
    assert "limit" in captured.err
    assert "verified" not in captured.out


@pytest.mark.parametrize("keep", [False, True])
def test_main_handles_limit_with_a_final_newline(
    clipboard: ModuleType, tmp_path: Path, monkeypatch: pytest.MonkeyPatch, keep: bool
) -> None:
    store = backend(tmp_path, monkeypatch, ("pbcopy", "pbpaste"))
    store.write_bytes(b"preserve")
    monkeypatch.setattr(sys, "platform", "darwin")
    monkeypatch.setattr(sys, "stdin", type("Stdin", (), {"buffer": io.BytesIO(b"x" * clipboard.LIMIT + b"\n")})())

    assert clipboard.main(["--keep-final-newline"] if keep else []) == (1 if keep else 0)
    assert store.read_bytes() == (b"preserve" if keep else b"x" * clipboard.LIMIT)


def test_backend_failure_reports_native_diagnostics(
    clipboard: ModuleType, tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    backend(tmp_path, monkeypatch, ("pbcopy", "pbpaste"), mode="fail")
    monkeypatch.setattr(sys, "platform", "darwin")
    with pytest.raises(RuntimeError, match="Can't open display"):
        clipboard.copy_text(b"text")


def test_main_reports_timeout_without_claiming_success(
    clipboard: ModuleType,
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
) -> None:
    backend(tmp_path, monkeypatch, ("pbcopy", "pbpaste"), mode="hang")
    monkeypatch.setattr(sys, "platform", "darwin")
    monkeypatch.setattr(clipboard, "TIMEOUT", 0.5)
    monkeypatch.setattr(sys, "stdin", type("Stdin", (), {"buffer": io.BytesIO(b"text")})())
    assert clipboard.main([]) == 1
    captured = capsys.readouterr()
    assert "timed out" in captured.err
    assert "verified" not in captured.out


def test_osc52_fallback_on_tty_and_android_vm_and_size_cap(
    clipboard: ModuleType, tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    buf = io.BytesIO()
    fake_stdout = type("FakeTTY", (), {"isatty": lambda _self: True, "buffer": buf})()
    monkeypatch.setattr(sys, "stdout", fake_stdout)
    monkeypatch.setattr(sys, "platform", "linux")
    monkeypatch.delenv("DISPLAY", raising=False)
    monkeypatch.delenv("WAYLAND_DISPLAY", raising=False)
    monkeypatch.delenv("ZELLIJ", raising=False)

    msg = clipboard.copy_text(b"hello osc52\n")
    assert "OSC 52" in msg
    assert "unverified" in msg
    assert buf.getvalue() == b"\x1b]52;c;aGVsbG8gb3NjNTI=\x07"

    # Android AVF skips unsynced xclip and falls back to OSC 52 on a TTY.
    buf.seek(0)
    buf.truncate()
    backend(tmp_path, monkeypatch, ("xclip",))
    monkeypatch.setenv("DISPLAY", ":0")
    monkeypatch.setattr(clipboard, "is_android_vm", lambda: True)
    avf_msg = clipboard.copy_text(b"avf")
    assert "OSC 52" in avf_msg
    assert buf.getvalue() == b"\x1b]52;c;YXZm\x07"

    # Oversized OSC 52 payloads fail closed.
    with pytest.raises(ValueError, match="OSC 52 limit"):
        clipboard.copy_text(b"x" * (clipboard.OSC52_LIMIT + 1), osc52=True)


def test_osc52_zellij_fallback_and_emit_file_guards(
    clipboard: ModuleType, tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    non_tty = type("NonTTY", (), {"isatty": lambda _self: False})()
    monkeypatch.setattr(sys, "stdout", non_tty)
    monkeypatch.setenv("ZELLIJ", "1")
    monkeypatch.delenv("CLIPBOARD_IN_PANE", raising=False)
    seen: dict[str, object] = {}

    def fake_run(cmd: list[str], **_kw: object) -> subprocess.CompletedProcess[bytes]:
        payload_file = Path(cmd[-1])
        seen["mode"] = payload_file.stat().st_mode & 0o777
        seen["env_flag"] = "CLIPBOARD_IN_PANE=1" in cmd
        seen["data"] = payload_file.read_bytes()
        return subprocess.CompletedProcess(cmd, 0, b"", b"")

    monkeypatch.setattr(clipboard.shutil, "which", lambda name: "/bin/zellij" if name == "zellij" else None)
    monkeypatch.setattr(clipboard.subprocess, "run", fake_run)
    msg = clipboard.copy_text(b"via zellij", osc52=True)
    assert "Zellij" in msg
    assert seen == {"mode": 0o600, "env_flag": True, "data": b"via zellij"}

    # Recursion guard refuses spawning nested Zellij panes.
    monkeypatch.setenv("CLIPBOARD_IN_PANE", "1")
    with pytest.raises(RuntimeError, match="interactive TTY or a Zellij session"):
        clipboard.copy_text(b"nested", osc52=True)

    # --emit-osc52-file rejects symlinks and non-TTY stdout, and writes cleanly on a TTY.
    link = tmp_path / "link"
    real = tmp_path / "real"
    real.write_bytes(b"secret")
    link.symlink_to(real)
    with pytest.raises(OSError, match="symbolic links"):
        clipboard._emit_osc52_from_file(str(link))
    assert clipboard._emit_osc52_from_file(str(real)) == 1
    out_buf = io.BytesIO()
    monkeypatch.setattr(sys, "stdout", type("FakeTTY", (), {"isatty": lambda _self: True, "buffer": out_buf})())
    assert clipboard._emit_osc52_from_file(str(real)) == 0
    assert out_buf.getvalue() == b"\x1b]52;c;c2VjcmV0\x07"
    oversized = tmp_path / "big"
    oversized.write_bytes(b"x" * (clipboard.OSC52_LIMIT + 1))
    assert clipboard._emit_osc52_from_file(str(oversized)) == 1
