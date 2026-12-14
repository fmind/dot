---
name: api-client
description: "Build typed Python HTTPX2 clients with bounded pagination and stdlib retries."
---

# API Client

Prefer an existing CLI or maintained SDK when it fits.

[xh](../../../full-review/references/http-probing.md) owns ad-hoc probes, and provider skills own their clients.

Use stdlib `urllib.request` only for 1 to 2 synchronous calls in zero-dep scripts (following [bounded `HTTPResponse.read` checks](../language.md#exceptions-subprocesses--filesystem-io)).

## Workflow

### 1. Pick one HTTP stack

- Reuse the project's locked client and declare it directly in `pyproject.toml`.
- If neither is locked, add `httpx2>=2.18.1` (Pydantic's active HTTPX fork with OS `truststore`, native SSE, and the CVE-2026-140868 redirect fix).
- Own one client lifetime with explicit timeouts, pool limits, and typed models, skipping generic SDK wrappers for single endpoints.

```bash
# check whether httpx2 or httpx is already in the lockfile:
uv tree --invert --package httpx2
uv tree --invert --package httpx
```

### 2. Bound pagination and retry cleanly

- Cap pages, records, response bytes, concurrency, attempts, and total monotonic deadline (read timeouts bound inactivity only).
- Stop on repeated cursors, surface partial state, verify `URL.origin` on pagination links before following, and use idempotency keys on writes without blindly replaying write timeouts.
- Default to a ~15-line stdlib retry and deadline loop ([retry example](../craft/references/examples.md#3-bounded-stdlib-retry--deadline-loop-on-httpx2)), adding `tenacity` (0 deps) only when complex composite retry policies earn it.

### 3. Verify offline first

- Test against offline mocks per [httpx-tests](references/httpx-tests.md) before running authorized live calls.

## Gotchas

### Client stack and TLS

- **`httpx2` vs `httpx`**: `encode/httpx` is in minimal maintenance (`0.29.0` was a single minor addition after 2 years), while `httpx2` is actively maintained and adopted by OpenAI, Anthropic, MCP, FastAPI/Starlette, NiceGUI `4+`, and `google-genai` 3.x (legacy `httpx` remains in `litestar`, `google-adk`, `respx`, and `pytest-httpx`).
- **Avoid `alias_httpx()` in libraries**: Never call `httpx2.alias_httpx()` in libraries, and in apps call it only before any `httpx` import.
- **OS trust store in `httpx2`**: `httpx2` uses `truststore` instead of `certifi`, so install CAs in host or image stores (including distroless and scratch images) or set `SSL_CERT_FILE`, and never disable TLS verification.

### Retries, streams, and errors

- **Transport retries**: `HTTPTransport(retries=N)` covers connect failures (`ConnectError`, `ConnectTimeout`) only, never HTTP status codes.
- **Bounded streams**: Enforce byte caps while streaming chunks (`httpx2` `client.sse()` defaults `max_event_size` to `1 MiB` and iterates via `for ev in event_source:`).
- **Existing `stamina` repos (`26.2+`)**: Never pass secrets as args to `@stamina.retry` callables (logs call args at `WARNING`), type predicates as `exc: BaseException` for strict ty, and use `stamina.retry_context(...)` for dynamic limits or shared multi-page deadlines.
- **Never mask errors as `[]`**: Empty results mean zero records, never swallowed `403`s, truncated pages, or parse errors.

### Security and egress

- **Secrets in URLs**: `httpx` and `httpx2` log full URLs (with query strings) at `INFO`, so raise loggers to `WARNING`, pass credentials in headers, and validate base URLs at config load.
- **Untrusted or webhook URLs**: String parsing alone falls to DNS rebinding and redirects, so enforce connect-time IP checks and manual redirect validation per [ssrf-egress](../../../code-security/references/code-review/references/ssrf-egress.md).

## Documentation

- [HTTPX2 clients](https://pydantic.dev/docs/httpx2/advanced/clients/)
- [HTTPX2 timeouts](https://pydantic.dev/docs/httpx2/advanced/timeouts/)
- [HTTPX2 transports](https://pydantic.dev/docs/httpx2/advanced/transports/)
- [HTTPX2 changelog](https://github.com/pydantic/httpx2/blob/main/src/httpx2/CHANGELOG.md)
- [Tenacity](https://tenacity.readthedocs.io/)
- [HTTPX](https://www.python-httpx.org/) ([changelog](https://github.com/encode/httpx/blob/master/CHANGELOG.md))
- Companion skills: [craft](../craft/GUIDE.md), [pydantic](../pydantic.md), [async](../async.md), [foundation](../foundation/GUIDE.md).
