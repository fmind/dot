#!/usr/bin/env python3
"""Run a VHS tape inside a clean temporary HOME with strict env scrubbing and process-group cleanup."""

from __future__ import annotations

import argparse
import contextlib
import os
import shutil
import signal
import subprocess
import sys
from collections.abc import Sequence
from pathlib import Path
from tempfile import TemporaryDirectory
from types import FrameType


def _raise_sigterm(_signum: int, _frame: FrameType | None) -> None:
    raise SystemExit(143)


def build_clean_env(home: Path, path_env: str) -> dict[str, str]:
    """Construct a minimal locale-safe environment free of personal config and credentials."""
    return {
        "HOME": str(home),
        "XDG_CONFIG_HOME": str(home / ".config"),
        "XDG_CACHE_HOME": str(home / ".cache"),
        "PATH": path_env,
        "TERM": "xterm-256color",
        "LANG": "en_US.UTF-8" if sys.platform == "darwin" else "C.UTF-8",
        "TZ": "UTC",
        "PS1": "$ ",
        "HISTFILE": os.devnull,
    }


def run_supervised(arguments: Sequence[str], environment: dict[str, str], timeout: int) -> None:
    """Execute one command in its own process group and kill the group on exit or timeout."""
    if timeout <= 0:
        raise ValueError(f"timeout must be > 0, got {timeout}")
    with subprocess.Popen(arguments, env=environment, stdin=subprocess.DEVNULL, start_new_session=True) as process:
        try:
            result = process.wait(timeout=timeout)
        finally:
            with contextlib.suppress(ProcessLookupError, PermissionError):
                os.killpg(process.pid, signal.SIGKILL)
        if result:
            raise subprocess.CalledProcessError(result, arguments)


def record_tape(font_file: Path, tape: Path, *, validate_timeout: int = 15, record_timeout: int = 120) -> None:
    """Validate and record a VHS tape with only the specified font inside a disposable HOME."""
    if validate_timeout <= 0 or record_timeout <= 0:
        raise ValueError("validate_timeout and record_timeout must be > 0")
    if not font_file.is_file() or font_file.is_symlink():
        raise FileNotFoundError(f"Font file not found or is a symlink: {font_file}")
    if not tape.is_file() or tape.is_symlink():
        raise FileNotFoundError(f"Tape file not found or is a symlink: {tape}")
    vhs_bin = shutil.which("vhs")
    ffmpeg_bin = shutil.which("ffmpeg")
    if vhs_bin is None or ffmpeg_bin is None:
        missing = ", ".join(name for name, found in (("vhs", vhs_bin), ("ffmpeg", ffmpeg_bin)) if found is None)
        raise RuntimeError(f"Missing required tool(s) on PATH: {missing}")
    shim_hits = [name for name, found in (("vhs", vhs_bin), ("ffmpeg", ffmpeg_bin)) if "mise/shims" in found]
    if shim_hits:
        joined = ", ".join(shim_hits)
        raise RuntimeError(
            f"Resolved mise shim(s) for {joined}; scrubbed HOME breaks shims. Run via `mise exec -- python3 -I ...`."
        )
    existing_path = [entry for entry in os.environ.get("PATH", "").split(os.pathsep) if entry]
    path_dirs = list(dict.fromkeys([str(Path(vhs_bin).parent), str(Path(ffmpeg_bin).parent), *existing_path]))
    clean_path = os.pathsep.join(path_dirs)
    with TemporaryDirectory(prefix="vhs-home-") as tmp_home:
        home = Path(tmp_home)
        fonts = home / ("Library/Fonts" if sys.platform == "darwin" else ".local/share/fonts")
        fonts.mkdir(parents=True)
        shutil.copy2(font_file, fonts)
        environment = build_clean_env(home, clean_path)
        run_supervised([vhs_bin, "validate", str(tape)], environment, validate_timeout)
        run_supervised([vhs_bin, str(tape)], environment, record_timeout)


def main(argv: Sequence[str] | None = None) -> int:
    """Parse CLI arguments and record a VHS tape in a clean temporary HOME."""
    signal.signal(signal.SIGTERM, _raise_sigterm)
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    if sys.version_info >= (3, 14):
        parser.suggest_on_error = True
    parser.add_argument("font", type=Path, help="Path to the reviewed monospace font file")
    parser.add_argument(
        "tape", nargs="?", type=Path, default=Path("demo.tape"), help="VHS tape path (default: demo.tape)"
    )
    parser.add_argument("--validate-timeout", type=int, default=15, help="Validation timeout in seconds")
    parser.add_argument("--timeout", type=int, default=120, help="Recording timeout in seconds")
    args = parser.parse_args(argv)
    if args.validate_timeout <= 0 or args.timeout <= 0:
        parser.error("--validate-timeout and --timeout must be > 0")
    try:
        record_tape(args.font, args.tape, validate_timeout=args.validate_timeout, record_timeout=args.timeout)
    except (OSError, ValueError, RuntimeError, subprocess.SubprocessError) as exc:
        sys.stderr.write(f"record: {exc}\n")
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
