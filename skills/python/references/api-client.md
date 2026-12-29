---
name: api-client
description: "Build typed Python HTTPX2 clients with bounded pagination and stdlib retries."
---

# API Client

Prefer an existing CLI or maintained SDK. [xh](../../engineering/references/http-probing.md) owns ad-hoc probes, and `urllib.request` fits 1-2 sync calls per [bounded reads](language.md#subprocesses-and-filesystem-io).

## Workflow

### 1. Pick one HTTP stack and verify offline

- Reuse the locked client and declare it directly (`uv tree --invert --package httpx2` or `httpx`).
- Otherwise add `httpx2` with explicit timeouts, pool limits, and typed models.
- Inject a transport or client instead of monkeypatching. Use `httpx2.MockTransport` because `respx` and `pytest-httpx` support legacy `httpx` only.
- Assert both return values and attempted requests, using a bounded local server when TLS, proxies, timeouts, or pooling matter.

```python
import httpx2


def respond(request: httpx2.Request) -> httpx2.Response:
    if request.url.params.get("cursor") == "second":
        return httpx2.Response(200, json={"items": [{"id": "b"}], "next": None})
    return httpx2.Response(200, json={"items": [{"id": "a"}], "next": "second"})


client = httpx2.Client(base_url="https://api.example.test", transport=httpx2.MockTransport(respond))
```

### 2. Bound pagination and retry with a stdlib deadline loop

- Cap pages, records, response bytes, concurrency, attempts, and monotonic deadline per [engineering/api-design](../../engineering/references/api-design.md#client-resilience-and-egress).
- Retry idempotent `429`/`502`/`503`/`504` and connect or read timeouts with jitter.
- Pass remaining budget into `send(remaining)` and close retried responses in `finally`.
- Add `tenacity` (zero deps) only when composite retry policies earn it.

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

## Gotchas

- **Prefer `httpx2` over `httpx`**: `encode/httpx` is minimal maintenance, while OpenAI, Anthropic, MCP, FastAPI, and `google-genai` adopt `httpx2`.
- Legacy `httpx` stays in Google ADK, `respx`, and `pytest-httpx`.
- **Ban `alias_httpx()` in libraries**: Call it only in apps before any `httpx` import, and trust OS CAs via `SSL_CERT_FILE` without disabling TLS verification.
- **Transport retries**: `HTTPTransport(retries=N)` retries connect failures only, never HTTP status codes.
- **Bounded SSE**: `client.sse()` caps `max_event_size` at 1 MiB and iterates via `for ev in event_source:`.
- **Legacy `stamina` repos**: Never pass secrets as `@stamina.retry` args (logged at `WARNING`).
- Type predicates as `exc: BaseException` and use `stamina.retry_context(...)` for dynamic deadlines.
- **Never mask errors as `[]`**: Return `[]` only for zero records, never swallowed `403`s, truncated pages, or parse errors.
- **URL query leaks**: `httpx` and `httpx2` log full query strings at `INFO`, so raise loggers to `WARNING` and send credentials in headers.
- **SSRF egress**: Enforce [web-security](../../engineering/references/web-security.md#ssrf-egress) on untrusted or webhook URLs.
