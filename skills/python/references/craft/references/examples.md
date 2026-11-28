# Golden Python Examples (Show, Don't Tell)

Concrete Before/After idioms calibrated for Python `3.14+`, `ruff`, and `ty`. Apply the principles, not rigid templates.

## 1. Flat Core + Consumer Protocol vs Ceremonial Layers

Avoid speculative `Abstract*Repository` / `*ServiceFactory` wrappers over mutable dicts; keep pure logic on frozen dataclasses and consumer-side `Protocol`s:

```python
from dataclasses import dataclass
from typing import Protocol


@dataclass(slots=True, frozen=True)
class Account:
    account_id: str
    active: bool


class AccountReader(Protocol):
    def get_account(self, account_id: str) -> Account | None: ...


def can_access(reader: AccountReader, account_id: str) -> bool:
    """Return True only when the account exists and is active."""
    account = reader.get_account(account_id)
    return account is not None and account.active
```

## 2. Two-Boundary Error Logging (Locals-Free Frames)

Redact HTTP `500` bodies and untrusted CLI stderr; emit bounded, locals-free `dir/file.py:line:func` frames in private server JSON logs:

```python
import traceback
from pathlib import Path
from types import TracebackType


def format_safe_frames(tb: TracebackType | None, *, limit: int = 12) -> list[str]:
    """Return bounded file:line:function frames without local variables or source lines."""
    if tb is None or limit <= 0:
        return []
    frames = traceback.extract_tb(tb)[-limit:]
    return [f"{Path(f.filename).parent.name}/{Path(f.filename).name}:{f.lineno}:{f.name}" for f in frames]
```

## 3. Bounded Stdlib Retry & Deadline Loop on `httpx2`

Handles numeric and HTTP-date `Retry-After` headers against a total monotonic deadline, closes retried responses in `finally`, and never logs call arguments:

```python
import math
import random
import time
from collections.abc import Callable
from datetime import UTC, datetime
from email.utils import parsedate_to_datetime

import httpx2

_RETRY_STATUSES = frozenset({429, 502, 503, 504})


def _parse_retry_after(raw: str | None) -> float:
    if not raw:
        return 0.0
    try:
        secs = float(raw)
        return secs if math.isfinite(secs) and secs > 0 else 0.0
    except ValueError:
        try:
            target = parsedate_to_datetime(raw)
        except (TypeError, ValueError):
            return 0.0
        target = target.replace(tzinfo=UTC) if target.tzinfo is None else target
        return max(0.0, (target - datetime.now(UTC)).total_seconds())


def send_with_retries(
    send: Callable[[], httpx2.Response], *, attempts: int = 3, total_timeout: float = 15.0, base_delay: float = 0.25
) -> httpx2.Response:
    """Execute one idempotent HTTP call with bounded jittered backoff.

    Args:
        send: Zero-arg callable returning a fresh httpx2.Response.
        attempts: Maximum attempts (>= 1).
        total_timeout: End-to-end monotonic wall-clock budget in seconds.
        base_delay: Initial backoff delay in seconds.

    Returns:
        Final httpx2.Response on success or terminal status.

    Raises:
        ValueError: If attempts < 1.
        TimeoutError: If the next retry delay exceeds total_timeout.
    """
    if attempts < 1:
        raise ValueError("attempts must be at least 1")
    deadline = time.monotonic() + total_timeout
    for attempt in range(1, attempts + 1):
        try:
            response = send()
        except (httpx2.ConnectError, httpx2.ConnectTimeout, httpx2.ReadTimeout):
            if attempt == attempts:
                raise
            retry_after = 0.0
        else:
            if response.status_code not in _RETRY_STATUSES or attempt == attempts:
                return response
            try:
                retry_after = _parse_retry_after(response.headers.get("Retry-After"))
            finally:
                response.close()
        delay = max(retry_after, base_delay * (2 ** (attempt - 1)) * random.uniform(0.5, 1.0))  # noqa: S311
        if time.monotonic() + delay > deadline:
            raise TimeoutError("HTTP retry budget exhausted")
        time.sleep(delay)
    raise RuntimeError("retry loop exited unexpectedly")
```

## 4. SQLite Lifecycle (Zero `ResourceWarning` + `BEGIN IMMEDIATE`)

`with sqlite3.connect(...)` commits only and leaks FDs. Set `busy_timeout` before `WAL`, close on setup errors, and use `autocommit=True` + `BEGIN IMMEDIATE`. In async services, open a persistent `check_same_thread=False` store inside ASGI `lifespan` (never eagerly in `create_app()`, which leaks FDs during `app.openapi()`) behind a `threading.Lock` + `asyncio.to_thread`:

```python
import contextlib
import sqlite3
from pathlib import Path


def open_sqlite(path: Path) -> sqlite3.Connection:
    conn = sqlite3.connect(path, timeout=5.0, autocommit=True)
    try:
        for stmt in ("PRAGMA busy_timeout = 5000", "PRAGMA foreign_keys = ON", "PRAGMA journal_mode = WAL", "PRAGMA synchronous = NORMAL"):
            conn.execute(stmt)
    except BaseException:
        conn.close()
        raise
    return conn


def record_item(path: Path, key: str) -> None:
    with contextlib.closing(open_sqlite(path)) as conn:
        conn.execute("BEGIN IMMEDIATE")
        try:
            conn.execute("INSERT INTO items (key) VALUES (?)", (key,))
            conn.execute("COMMIT")
        except BaseException:
            conn.execute("ROLLBACK")
            raise
```

## 5. Clean Library Surface & PEP 702 Deprecation

```python
import logging
import warnings

__all__ = ["Client", "ClientError", "legacy_fetch"]
logging.getLogger(__name__).addHandler(logging.NullHandler())


class ClientError(Exception):
    """Base error for callers to catch without coupling to transport internals."""


@warnings.deprecated("Use Client.fetch() instead; removed in 2.0.")
def legacy_fetch(url: str) -> bytes:
    """Checked statically by ty/Ruff and emits DeprecationWarning at runtime."""
    return Client().fetch(url)
```
