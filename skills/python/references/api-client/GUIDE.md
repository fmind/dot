---
name: api-client
description: "Build typed Python HTTPX2 clients with bounded pagination and stdlib retries."
---

# API Client

Prefer an existing CLI or maintained SDK when it fits. [xh](../../../full-review/references/http-probing.md) owns ad-hoc probes, and provider skills own their clients. Use stdlib `urllib.request` only for 1-2 synchronous calls in zero-dep scripts (remembering [bounded `HTTPResponse.read` checks](../language.md#exceptions-subprocesses--filesystem-io)).

## Workflow

1. **Pick one HTTP stack**: reuse the project's locked client (`uv tree --invert --package httpx2` / `--package httpx`) and declare it directly. If neither is locked, add `httpx2>=2.16.2` (Pydantic's active HTTPX fork with OS `truststore` and native SSE). Own one client lifetime with explicit timeouts, pool limits, and typed request/response models, and skip generic SDK scaffolding for single endpoints.
1. **Bound & retry cleanly**: cap pages, records, response bytes, concurrency, attempts, and total monotonic deadline (read timeouts bound inactivity only). Stop on repeated cursors and surface partial state. Verify `URL.origin` on pagination links before following, use idempotency keys on writes, and never blindly replay write timeouts. Default to a ~15-line stdlib retry/deadline loop ([retry example](../craft/references/examples.md#3-bounded-stdlib-retry--deadline-loop-on-httpx2)), and add `tenacity` (0 deps) only when complex composite retry policies earn it.
1. **Verify offline first** via [httpx-tests](references/httpx-tests.md) before authorized live calls.

## Gotchas

- **`httpx2` vs `httpx`**: `encode/httpx` is in minimal maintenance (`0.29.0` was a single minor addition after 2 years). `httpx2` (Pydantic org) is actively maintained and adopted by OpenAI, Anthropic, MCP, FastAPI/Starlette, NiceGUI `4+`, and `google-genai` 3.x. Legacy `httpx` remains in `litestar`, `google-adk`, `respx`, and `pytest-httpx`. Never call `httpx2.alias_httpx()` in libraries (apps may call it only before any `httpx` import).
- **OS trust store in `httpx2`**: `httpx2` uses `truststore` instead of `certifi`. Install CAs in host/image stores (including distroless/scratch images) or set `SSL_CERT_FILE`, and never disable TLS verification.
- **Transport retries & streams**: `HTTPTransport(retries=N)` covers connect failures (`ConnectError`, `ConnectTimeout`) only, never HTTP status codes. Enforce byte caps while streaming chunks (`httpx2` `client.sse()` defaults `max_event_size` to `1 MiB` and iterates directly via `for ev in event_source:`).
- **Secrets in URLs & existing `stamina` repos**: `httpx`/`httpx2` log full URLs (with query strings) at `INFO`: raise loggers to `WARNING`, pass credentials in headers, and validate base URLs at config load. In existing repos using `stamina` (`26.2+`), never pass secrets as args to `@stamina.retry` callables (it logs call args at `WARNING`), type predicates as `exc: BaseException` for strict `ty`, and use `stamina.retry_context(...)` for dynamic limits or shared multi-page deadlines.
- **Never mask errors as `[]`**: empty results mean zero records, never swallowed `403`s, truncated pages, or parse errors.
- **Untrusted or webhook URLs**: string parsing alone falls to DNS rebinding and redirects. Enforce connect-time IP checks and manual redirect validation per [ssrf-egress](../../../code-security/references/code-review/references/ssrf-egress.md).

## Documentation

- [HTTPX2 clients](https://pydantic.dev/docs/httpx2/advanced/clients/) · [timeouts](https://pydantic.dev/docs/httpx2/advanced/timeouts/) · [transports](https://pydantic.dev/docs/httpx2/advanced/transports/) · [Tenacity](https://tenacity.readthedocs.io/) · [HTTPX](https://www.python-httpx.org/)
- Changelogs: [HTTPX2](https://github.com/pydantic/httpx2/blob/main/src/httpx2/CHANGELOG.md) · [HTTPX](https://github.com/encode/httpx/blob/master/CHANGELOG.md) · Companions: [craft](../craft/GUIDE.md), [pydantic](../pydantic.md), [async](../async.md), [foundation](../foundation/GUIDE.md).
