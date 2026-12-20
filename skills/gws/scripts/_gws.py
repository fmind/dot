"""Shared isolated `gws` subprocess wrapper, JSON parsing, and error redaction."""

from __future__ import annotations

import json
import os
import shutil
import subprocess
import tempfile
import time
from collections.abc import Generator
from contextlib import contextmanager
from pathlib import Path
from typing import Any


@contextmanager
def gws_session(prefix: str = "gws-") -> Generator[Path, None, None]:
    """Yield a temporary directory with an empty 0600 .env sentinel so gws never reads project .env files."""
    with tempfile.TemporaryDirectory(prefix=prefix) as tmp:
        session_dir = Path(tmp)
        os.close(os.open(session_dir / ".env", os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600))
        yield session_dir


def parse_gws_json(raw: str, *, context: str = "gws") -> dict[str, Any]:
    """Extract the trailing JSON object from gws stdout (skipping non-JSON status lines) and reject API errors."""
    text = raw.strip()
    decoder = json.JSONDecoder()
    for pos, ch in enumerate(text):
        if (pos == 0 or text[pos - 1] == "\n") and ch == "{":
            try:
                parsed, end = decoder.raw_decode(text, pos)
            except json.JSONDecodeError:
                break
            if end == len(text) and isinstance(parsed, dict):
                if "error" in parsed:
                    raise RuntimeError(
                        f"{context}: Google API error: {json.dumps(parsed['error'], ensure_ascii=False)[:300]}"
                    )
                return parsed
            break
    raise RuntimeError(f"{context}: expected valid JSON object on stdout, got: {text[:200]}")


def summarize_gws_error(stderr: str, stdout: str, returncode: int) -> tuple[str, str]:
    """Return raw and redacted single-line summaries for a failed `gws` invocation."""
    raw = stderr.strip() or stdout.strip()
    if not raw:
        return "", f"exit code {returncode}"
    try:
        parsed = json.loads(raw)
    except json.JSONDecodeError:
        return raw, " ".join(line.strip() for line in raw.splitlines() if line.strip())[:300]
    payload = parsed.get("error", parsed) if isinstance(parsed, dict) else parsed
    return raw, json.dumps(payload, ensure_ascii=False)[:300]


def run_gws(
    args: list[str], *, cwd: Path, context: str | None = None, timeout: int = 120, retry_transient: bool = False
) -> dict[str, Any]:
    """Run `gws` with `--format json` in an isolated working directory and parse its JSON response."""
    gws_bin = shutil.which("gws")
    if not gws_bin:
        raise RuntimeError("`gws` not found on PATH; install github:googleworkspace/cli and run `dot login workspace`.")
    label = context or f"gws {' '.join(args[:3])}"
    cmd = [gws_bin, *args, *([] if "--format" in args else ["--format", "json"])]
    last_msg = ""
    for attempt in range(2 if retry_transient else 1):
        try:
            proc = subprocess.run(
                cmd, cwd=cwd, stdin=subprocess.DEVNULL, capture_output=True, text=True, check=False, timeout=timeout
            )
        except subprocess.TimeoutExpired as exc:
            raise RuntimeError(f"{label} timed out after {timeout} s; check its state before rerunning.") from exc
        if proc.returncode == 0:
            return parse_gws_json(proc.stdout, context=label)
        raw_err, last_msg = summarize_gws_error(proc.stderr, proc.stdout, proc.returncode)
        if attempt == 0 and retry_transient and "HTTP request failed" in raw_err:
            time.sleep(1.0)
            continue
        break
    raise RuntimeError(f"{label} failed: {last_msg}")
