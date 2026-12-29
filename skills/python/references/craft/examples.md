# Golden Python Examples (Show, Don't Tell)

Concrete Python reference snippets calibrated for Ruff and `ty`.

## 1. Flat Core + Consumer Protocol + `frozendict` vs Ceremonial Layers

- **Avoid speculative wrappers**: Skip `Abstract*Repository` and `*ServiceFactory` layers over mutable dicts.
- **Keep pure core lean**: Use frozen `slots=True` dataclasses, built-in `frozendict`, narrow consumer-side `Protocol`s, and one-line docstrings.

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

- **External boundary**: Redact HTTP `500` bodies and untrusted CLI stderr.
- **Private logs**: Emit bounded, locals-free `dir/file.py:line:func` frames via [telemetry.py](../foundation/templates/telemetry.py) (`_format_safe_frames` + Cloud Error Reporting `@type`).

## 3. Bounded Stdlib Retry & Deadline Loop on `httpx2`

- **Keep domain helpers un-prefixed**: Leaving `parse_retry_after` public inside the module lets tests cover it without private-member coupling.
- **Bound retries strictly**: Retry idempotent `429`/`502`/`503`/`504` and transport errors against a monotonic `deadline` with jitter, passing remaining timeout into `send(remaining)`.
- **Honor `Retry-After` and close responses**: Parse finite numeric or HTTP-date headers via `parsedate_to_datetime` and close retried responses in `finally`.

```python
def parse_retry_after(value: str | None) -> float:
    """Parse numeric or HTTP-date Retry-After headers into finite non-negative seconds."""
    if not value:
        return 0.0
    try:
        parsed = float(value)
    except ValueError:
        try:
            dt = parsedate_to_datetime(value)
        except TypeError, ValueError:
            return 0.0
        if dt.tzinfo is None:
            dt = dt.replace(tzinfo=UTC)
        return max(0.0, (dt - datetime.now(UTC)).total_seconds())
    return max(0.0, parsed) if math.isfinite(parsed) else 0.0


def send_with_retries(
    send: Callable[[float], httpx2.Response],
    *,
    attempts: int = 3,
    total_timeout: float = 15.0,
    base_delay: float = 0.25,
) -> httpx2.Response:
    """Retry transient HTTP failures within a bounded monotonic deadline."""
    if attempts < 1:
        raise ValueError("attempts must be >= 1")
    deadline = time.monotonic() + total_timeout
    for attempt in range(1, attempts + 1):
        remaining = deadline - time.monotonic()
        if remaining <= 0:
            raise TimeoutError("HTTP retry budget exhausted")
        try:
            response = send(remaining)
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

## Related Guides

- **SQLite lifecycle and WAL serialization**: See [database](../database.md) for `busy_timeout`, `BEGIN IMMEDIATE`, `contextlib.closing`, and persistent ASGI setup.
- **Library surface and PEP 702 deprecation**: See [library-maintenance](library-maintenance.md) for `__all__`, `NullHandler`, exception hierarchies, and `@warnings.deprecated`.
