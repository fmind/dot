---
name: fastapi
description: "Build FastAPI ASGI services with Granian, RFC 9457 errors, native SSE, opt-in OTel, and httpx2 testing."
---

# FastAPI

Default framework for new Python web APIs, microservices, and lightweight HTMX SSR apps with `granian[uvloop]` and [foundation](../foundation/GUIDE.md) defaults.

Use [django](../django/GUIDE.md) for ORM monoliths and [litestar](../litestar.md) for opt-in `msgspec` throughput or built-in HTMX/CSRF plugins.

## Workflow

### 1. Bootstrap lean and declare direct imports

- Follow [bootstrap](references/bootstrap.md) and skip `fastapi[standard]` or `[standard-no-fastapi-cloud-cli]`, which pull `uvicorn` and legacy `httpx`.
- Keep `granian[reload]` in `--dev` only so `watchfiles` never ships in production images.
- Declare direct imports like `pydantic`, `starlette`, and `opentelemetry-api` explicitly in `pyproject.toml`.

### 2. Lock wire contracts and RFC 9457 errors

- Set `FastAPI(max_body_size=1_048_576, form_limits=..., telemetry={"logs": False})` and return `application/problem+json` on HTTP, `422`, and redacted `500` errors per [api-design](../../../engineering/references/api-design.md).
- Attach security headers in pure ASGI middleware and on HTTP `500` handlers because `ServerErrorMiddleware` sits outside user middleware.
- Check in `openapi.json` from `app.openapi()` via an offline test so wire drift shows in PR diffs.

### 3. Opt into native OpenTelemetry

- Add `telemetry = ["fastapi[opentelemetry]"]` under `[project.optional-dependencies]` only when exporting OTLP traces or metrics.
- Enable with `FASTAPI_OTEL_AUTO_CONFIGURE=true` and `OTEL_EXPORTER_OTLP_ENDPOINT` over `http/protobuf` on port `4318`, since `grpc` warns and exports nothing.
- Keep `"logs": False` so native OpenTelemetry never exports raw tracebacks per [observability](../observability.md).

### 4. Stream SSE cleanly

- Use `from fastapi.sse import EventSourceResponse, ServerSentEvent` with `Cache-Control: no-cache` and `X-Accel-Buffering: no`.
- Use `ServerSentEvent(data=...)` for JSON values and `ServerSentEvent(raw_data=...)` for raw text.
- Propagate `asyncio.CancelledError` and `await request.is_disconnected()` to cancel upstream streams under hard time and token caps.

### 5. Test offline with `httpx2`

- Declare dev `httpx2` because Starlette warns on legacy `httpx` in `TestClient`.
- Keep FastAPI and `opentelemetry-api` compatible in `uv.lock` so `opentelemetry._logs` stays warning-free without `filterwarnings` hacks.
- Use `Depends(..., scope="lifespan")` with `@asynccontextmanager` for shared resources and `Depends(..., max_concurrency=N)` to bound concurrency.

## Gotchas

### Typing and templates

- **Drop `from __future__ import annotations` on modern Python repos**: Stringized annotations break closure-scoped `Annotated[Dep, Depends(...)]` inside `create_app()` with `PydanticUserError`.
- **Self-references and older Python**: Use `typing.Self` for self-references and keep the future import only on legacy Python targets.
- **Templates and static assets**: Declare `jinja2` and `python-multipart` directly, configure `Jinja2Templates(env=Environment(loader=..., autoescape=True, undefined=StrictUndefined))`, and mount `StaticFiles` with `request.url_for("static", path=...)`.
- **HTML CSP and Tailwind**: Replace `default-src 'none'` with per-request nonce CSP plus standalone [tailwind](../../../web-frontend/references/tailwind.md), checking its HTMX strict-CSP and `hx-swap-oob` notes.

### Scaffolds and bundled skill

- **Keep `agents-cli` scaffolds intact**: Preserve their generated server layout unless asked to migrate.
- **Bundled wheel skill**: Inspect the version-matched upstream skill directly from the installed wheel.

```bash
# locate bundled FastAPI wheel skill:
uv run python -c 'from importlib.util import find_spec; from pathlib import Path; print(Path(find_spec("fastapi").origin).with_name(".agents") / "skills/fastapi/SKILL.md")'
```

## Documentation

- [FastAPI](https://fastapi.tiangolo.com/)
- [FastAPI native telemetry](https://fastapi.tiangolo.com/advanced/opentelemetry/)
- [FastAPI release notes](https://fastapi.tiangolo.com/release-notes/)
- [FastAPI GitHub releases](https://github.com/fastapi/fastapi/releases)
- [fastapi/fastapi upstream skill](https://github.com/fastapi/fastapi)
- [vendor-skills](../../../agent-harnesses/references/vendor-skills.md)
