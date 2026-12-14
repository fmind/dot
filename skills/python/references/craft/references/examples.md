# Golden Python Examples (Show, Don't Tell)

Concrete idioms calibrated for Python `3.15+`, `ruff`, and `ty`. Apply the principles, not rigid templates.

## 1. Flat Core + Consumer Protocol + `frozendict` vs Ceremonial Layers

Avoid speculative `Abstract*Repository` / `*ServiceFactory` wrappers over mutable dicts. Keep pure logic on frozen `slots=True` dataclasses, built-in `frozendict`, and narrow consumer-side `Protocol`s with crisp one-line docstrings:

```python
@dataclass(slots=True, frozen=True)
class Account:
    """Immutable account snapshot."""

    account_id: str
    active: bool
    tags: frozendict[str, str] = frozendict()


class AccountReader(Protocol):
    """Minimal read seam for account lookup."""

    def get_account(self, account_id: str) -> Account | None: ...


def can_access(reader: AccountReader, account_id: str) -> bool:
    """Return whether an account exists and is active."""
    account = reader.get_account(account_id)
    return account is not None and account.active
```

## 2. Two-Boundary Error Logging (Locals-Free Frames)

Redact HTTP `500` bodies and untrusted CLI stderr. Emit bounded, locals-free `dir/file.py:line:func` frames in private server JSON logs:

```python
def format_safe_frames(tb: TracebackType | None, *, limit: int = 12) -> list[str]:
    """Return bounded file:line:function frames without local variables."""
    if tb is None or limit <= 0:
        return []
    return [
        f"{Path(f.filename).parent.name}/{Path(f.filename).name}:{f.lineno}:{f.name}"
        for f in traceback.extract_tb(tb)[-limit:]
    ]
```

## 3. Bounded Stdlib Retry & Deadline Loop on `httpx2`

Keep cohesive domain helpers (`parse_retry_after`) un-prefixed so tests cover them cleanly without private-member coupling. Retry idempotent `429`/`502`/`503`/`504` and transport errors against a total monotonic `deadline`, honor numeric or HTTP-date `Retry-After` (`parsedate_to_datetime`), close retried responses in `finally`, and add jitter:

```python
def parse_retry_after(value: str | None) -> float:
    """Parse numeric or HTTP-date Retry-After headers into non-negative seconds."""
    if not value:
        return 0.0
    try:
        return max(0.0, float(value))
    except ValueError:
        try:
            dt = parsedate_to_datetime(value)
        except TypeError, ValueError:
            return 0.0
        if dt.tzinfo is None:
            dt = dt.replace(tzinfo=UTC)
        return max(0.0, (dt - datetime.now(UTC)).total_seconds())


def send_with_retries(
    send: Callable[[], httpx2.Response], *, attempts: int = 3, total_timeout: float = 15.0, base_delay: float = 0.25
) -> httpx2.Response:
    """Retry transient HTTP failures within a bounded monotonic deadline."""
    if attempts < 1:
        raise ValueError("attempts must be >= 1")
    deadline = time.monotonic() + total_timeout
    for attempt in range(1, attempts + 1):
        try:
            response = send()
        except httpx2.ConnectError, httpx2.ConnectTimeout, httpx2.ReadTimeout:
            if attempt == attempts:
                raise
            retry_after = 0.0
        else:
            if response.status_code not in {429, 502, 503, 504} or attempt == attempts:
                return response
            try:
                retry_after = parse_retry_after(response.headers.get("Retry-After"))
            finally:
                response.close()
        delay = max(retry_after, base_delay * (2 ** (attempt - 1)) * random.uniform(0.5, 1.0))  # noqa: S311
        if time.monotonic() + delay > deadline:
            raise TimeoutError("HTTP retry budget exhausted")
        time.sleep(delay)
    raise RuntimeError("retry loop exited unexpectedly")
```

## 4. SQLite Lifecycle (Zero `ResourceWarning` + `BEGIN IMMEDIATE`)

`with sqlite3.connect(...)` commits only and leaks FDs. Set `busy_timeout` before `WAL`, close on setup errors, wrap `COMMIT` in a rollback handler, and use `autocommit=True` + `BEGIN IMMEDIATE` inside `contextlib.closing(...)`. In async services, open a persistent `check_same_thread=False` store inside ASGI `lifespan` (never eagerly in `create_app()`) behind a `threading.Lock` + `asyncio.to_thread`.

## 5. Clean Library Surface & PEP 702 Deprecation

Define explicit `__all__`, attach `logging.NullHandler()` to the package logger, expose a domain `ClientError(Exception)` base class, mark overrides with `@override`, and mark retired APIs with `@warnings.deprecated("...")` so `ty`/`ruff` and runtime both surface deprecations.
