---
name: api-client
description: "Build typed Python HTTPX2 clients with bounded pagination and stdlib retries."
---

# API Client

Prefer an existing CLI or maintained SDK when it fits.

[xh](../../full-review/references/http-probing.md) owns ad-hoc probes, and provider skills own their clients.

Use stdlib `urllib.request` only for 1 to 2 synchronous calls in zero-dep scripts per [bounded `HTTPResponse.read`](language.md#exceptions-subprocesses--filesystem-io).

## Workflow

### 1. Pick one HTTP stack

- Reuse the project's locked client and declare it directly in `pyproject.toml`.
- Add `httpx2` if neither is locked (Pydantic's active HTTPX fork with OS truststore and native SSE).
- Own one client lifetime with explicit timeouts, pool limits, and typed models, skipping generic wrappers for single endpoints.

```bash
# check whether httpx2 or httpx is already in the lockfile:
uv tree --invert --package httpx2
uv tree --invert --package httpx
```

### 2. Bound pagination and retry cleanly

- Cap pages, records, response bytes, concurrency, attempts, and total monotonic deadline per [engineering/api-design](../../engineering/references/api-design.md#client-resilience-and-egress).
- Default to a ~15-line stdlib retry loop as shown in the [retry example](craft/references/examples.md#3-bounded-stdlib-retry--deadline-loop-on-httpx2).
- Add `tenacity` (zero deps) only when composite retry policies earn it.

### 3. Verify offline first

- Inject a transport or client into the production client rather than monkeypatching, exercising real URL building, pagination, validation, and error paths.
- Use `httpx2.MockTransport` for `httpx2`, since `respx` and `pytest-httpx` support legacy `httpx` only.
- Assert both the returned value and attempted requests, using a bounded local HTTP server when TLS, proxies, timeouts, or pooling matter.

```python
import httpx2


def respond(request: httpx2.Request) -> httpx2.Response:
    if request.url.params.get("cursor") == "second":
        return httpx2.Response(200, json={"items": [{"id": "b"}], "next": None})
    return httpx2.Response(200, json={"items": [{"id": "a"}], "next": "second"})


client = httpx2.Client(base_url="https://api.example.test", transport=httpx2.MockTransport(respond))
```

## Gotchas

### Client stack and TLS

- **Prefer `httpx2` over `httpx`**: `encode/httpx` is in minimal maintenance, while OpenAI, Anthropic, MCP, FastAPI, NiceGUI, and `google-genai` adopt `httpx2` (legacy `httpx` stays in Litestar, Google ADK, `respx`, and `pytest-httpx`).
- **Avoid `alias_httpx()` in libraries**: Call it only in apps before any `httpx` import.
- **OS trust store in `httpx2`**: Install CAs in host or image stores or set `SSL_CERT_FILE`, and never disable TLS verification.

### Retries, streams, and errors

- **Transport retries**: `HTTPTransport(retries=N)` retries connect failures only, never HTTP status codes.
- **Bounded streams**: Enforce byte caps while streaming chunks (`client.sse()` defaults `max_event_size` to 1 MiB and iterates via `for ev in event_source:`).
- **Existing `stamina` repos**: Never pass secrets as `@stamina.retry` args (logged at `WARNING`), type predicates as `exc: BaseException`, and use `stamina.retry_context(...)` for dynamic deadlines.
- **Never mask errors as `[]`**: Return empty lists only for zero records, never swallowed `403`s, truncated pages, or parse errors.

### Security and egress

- **Secrets in URLs**: `httpx` and `httpx2` log full query strings at `INFO`, so raise loggers to `WARNING`, send credentials in headers, and validate base URLs at load.
- **Untrusted or webhook URLs**: Enforce connect-time IP checks and manual redirect validation per [ssrf-egress](../../code-security/references/code-review/references/ssrf-egress.md).

## Documentation

- [HTTPX2 clients](https://pydantic.dev/docs/httpx2/advanced/clients/)
- [HTTPX2 timeouts](https://pydantic.dev/docs/httpx2/advanced/timeouts/)
- [HTTPX2 transports](https://pydantic.dev/docs/httpx2/advanced/transports/)
- [HTTPX2 mock transports](https://pydantic.dev/docs/httpx2/advanced/transports/#mock-transports)
- [HTTPX2 changelog](https://github.com/pydantic/httpx2/blob/main/src/httpx2/CHANGELOG.md)
- [Tenacity](https://tenacity.readthedocs.io/)
- [HTTPX](https://www.python-httpx.org/)
- Companion guide: [engineering/api-design](../../engineering/references/api-design.md)
- Companion guide: [craft](craft/GUIDE.md)
- Companion guide: [pydantic](pydantic.md)
- Companion guide: [async](async.md)
- Companion guide: [foundation](foundation/GUIDE.md)
