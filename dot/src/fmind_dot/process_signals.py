"""Signal-handling context managers, diagnostic redaction, and safe HTTPS URL helpers."""

from __future__ import annotations

import re
import signal
import threading
from collections.abc import Callable, Generator
from contextlib import ExitStack, contextmanager
from typing import IO
from urllib.parse import urlsplit

_CREDENTIAL_URL = re.compile(r"(?i)\b([a-z][a-z0-9+.-]*://)[^/\s@]+@")
_PREFIXED_TOKEN = re.compile(
    r"(?:\b(?:gh[opsur]_|github_pat_|glpat-|sk-|xai-|pypi-|hf_|npm_)[A-Za-z0-9_+/=-]{20,}"
    r"|\bxox[abprs]-[A-Za-z0-9_+/=-]{10,}|\bAIza[A-Za-z0-9_+/=-]{35,}|\bya29\.[A-Za-z0-9._-]{20,}"
    r"|(?<![A-Za-z0-9])1//0[A-Za-z0-9_+/=-]{20,}|\b(?:AKIA|ASIA)[0-9A-Z]{16}\b"
    r"|\beyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]+)"
)
_OPAQUE_TOKEN = re.compile(rf"{_PREFIXED_TOKEN.pattern}|(?<![A-Za-z0-9_+/=-])[A-Za-z0-9_+/=-]{{32,}}")
_PATH = re.compile(r"(?<![^\s'\"(=])[~/][^\s'\"]*")
_TOKEN_SEGMENT = re.compile(
    r"(?<![^/])(?=[A-Za-z0-9_+=-]*[A-Z])(?=[A-Za-z0-9_+=-]*[a-z])(?=[A-Za-z0-9_+=-]*[0-9])"
    r"[A-Za-z0-9_+=-]{20,}(?=/|[:.,;)]*$)"
)
_ANSI_ESCAPE_RE = re.compile(r"\x1b\[[0-?]*[ -/]*[@-~]")
_URL_TRAILING_PUNCT = ".,;:!?"


def _redact(text: str) -> str:
    redacted, position = [], 0
    for path in _PATH.finditer(text):
        redacted += [
            _OPAQUE_TOKEN.sub("<redacted>", text[position : path.start()]),
            _TOKEN_SEGMENT.sub("<redacted>", _PREFIXED_TOKEN.sub("<redacted>", path.group())),
        ]
        position = path.end()
    return "".join([*redacted, _OPAQUE_TOKEN.sub("<redacted>", text[position:])])


def diagnostic_line(text: str, limit: int = 160) -> str:
    """Return the first non-empty output line without credentials, control characters, or excess length."""
    line = "".join(c for c in next((i.strip() for i in text.splitlines() if i.strip()), "") if c.isprintable())
    redacted = _redact(_CREDENTIAL_URL.sub(r"\1<redacted>@", line))
    return redacted if len(redacted) <= limit else redacted[: limit - 1].rstrip() + "…"


def _interrupt_on_sigterm(_signum: int, _frame: object) -> None:
    raise KeyboardInterrupt


@contextmanager
def sigterm_as_keyboard_interrupt() -> Generator[None]:
    """Translate SIGTERM into KeyboardInterrupt on the main thread so cleanup runs cleanly."""
    if threading.current_thread() is not threading.main_thread():
        yield
        return
    previous = signal.signal(signal.SIGTERM, _interrupt_on_sigterm)
    try:
        yield
    finally:
        signal.signal(signal.SIGTERM, previous)


@contextmanager
def deferred_launch_interrupts() -> Generator[None]:
    """Defer SIGINT/SIGTERM while launching and recording a child process so cleanup cannot be skipped."""
    if threading.current_thread() is not threading.main_thread():
        yield
        return
    pending: list[int] = []
    try:
        with ExitStack() as restore:
            for sig in (signal.SIGINT, signal.SIGTERM):
                if callable(prev := signal.getsignal(sig)):
                    restore.callback(signal.signal, sig, prev)
                    signal.signal(sig, lambda s, _f: pending.append(s))
            yield
    finally:
        for sig in pending:
            signal.raise_signal(sig)


@contextmanager
def deferred_interrupts() -> Generator[None]:
    if threading.current_thread() is not threading.main_thread():
        yield
        return
    prev = signal.signal(signal.SIGINT, lambda _s, _f: None)
    try:
        yield
    finally:
        signal.signal(signal.SIGINT, prev)


def is_safe_https_url(url: str) -> bool:
    if any(ch.isspace() or ord(ch) <= 0x1F or ord(ch) == 0x7F for ch in url):
        return False
    try:
        parsed = urlsplit(url)
    except ValueError:
        return False
    return parsed.scheme == "https" and bool(parsed.hostname) and parsed.username is None and parsed.password is None


def forward_stderr(
    stream: IO[str],
    target: IO[str],
    open_url: re.Pattern[str],
    *,
    open_browser: bool,
    open_browser_fn: Callable[[str], None],
) -> None:
    opened = False
    with stream:
        for line in stream:
            target.write(line)
            target.flush()
            if not open_browser or opened:
                continue
            if match := open_url.search(_ANSI_ESCAPE_RE.sub("", line)):
                opened = True
                open_browser_fn(match.group(0).rstrip(_URL_TRAILING_PUNCT))
