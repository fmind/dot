"""Shared Chrome discovery and isolated headless screenshot helper for diagrams-as-code scripts."""

from __future__ import annotations

import contextlib
import json
import math
import os
import shutil
import signal
import subprocess
import tempfile
from pathlib import Path
from types import FrameType

CHROMES = ("google-chrome", "google-chrome-stable", "chromium", "chromium-browser")
MAC_CHROME = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"


def raise_sigterm(_signum: int, _frame: FrameType | None) -> None:
    """Convert SIGTERM into SystemExit so finally blocks kill child process groups cleanly."""
    raise SystemExit(143)


def chrome() -> str:
    """Locate an executable Chrome/Chromium binary, failing closed if CHROME override is invalid."""
    raw_env = os.environ.get("CHROME", "")
    if raw_env:
        for candidate in (raw_env, shutil.which(raw_env) or ""):
            if candidate and Path(candidate).is_file() and os.access(candidate, os.X_OK):
                return candidate
        raise RuntimeError(f"CHROME={raw_env!r} is not an executable file; fix or unset CHROME")
    candidates = [*(shutil.which(name) or "" for name in CHROMES), MAC_CHROME]
    for candidate in candidates:
        if candidate and Path(candidate).is_file() and os.access(candidate, os.X_OK):
            return candidate
    raise RuntimeError("no Chrome or Chromium found; set CHROME or use web-frontend/playwright to screenshot")


def screenshot(  # noqa: PLR0913 - shared keyword-only helper preserved for svg and gallery scripts
    source: Path,
    out: Path,
    width: float,
    height: float,
    *,
    binary: str | None = None,
    profile: Path | None = None,
) -> Path:
    """Render one local file to PNG with headless Chrome and scripts/network blocked."""
    browser = binary or chrome()
    if profile is None:
        with tempfile.TemporaryDirectory(prefix=".svg-preview-", dir=out.parent) as temporary:
            staged = Path(temporary) / out.name
            screenshot(source, staged, width, height, binary=browser, profile=Path(temporary) / "profile")
            return staged.replace(out)
    preferences = profile / "Default" / "Preferences"
    if not preferences.is_file():
        # Block scripts in file: documents via content settings while keeping Chrome's internal harness working.
        preferences.parent.mkdir(parents=True, exist_ok=True)
        preferences.write_text(
            json.dumps({"profile": {"default_content_setting_values": {"javascript": 2}}}), encoding="utf-8"
        )
    cmd = [
        browser,
        "--headless=new",
        "--password-store=basic",
        "--hide-scrollbars",
        "--disable-gpu",
        "--host-resolver-rules=MAP * ~NOTFOUND",
        "--no-proxy-server",
        f"--user-data-dir={profile}",
        f"--window-size={math.ceil(width)},{math.ceil(height)}",
        f"--screenshot={out.resolve()}",
        source.resolve().as_uri(),
    ]
    with subprocess.Popen(
        cmd,
        stdin=subprocess.DEVNULL,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        start_new_session=True,
    ) as process:
        try:
            _, stderr = process.communicate(timeout=60)
        except subprocess.TimeoutExpired:
            with contextlib.suppress(ProcessLookupError, PermissionError):
                os.killpg(process.pid, signal.SIGKILL)
            process.communicate()
            raise
        finally:
            if process.poll() is None:
                with contextlib.suppress(ProcessLookupError, PermissionError):
                    os.killpg(process.pid, signal.SIGKILL)
        returncode = process.returncode
    if returncode or not out.is_file() or not out.stat().st_size:
        tail = " ".join(stderr.decode("utf-8", "replace").split())[-300:]
        raise RuntimeError(f"{Path(browser).name} failed to render {source.name} (exit {returncode}): {tail}")
    return out
