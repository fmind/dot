---
name: fastapi
description: "Build FastAPI ASGI services with Granian, RFC 9457 errors, native SSE, opt-in OTel, and httpx2 testing."
---

# FastAPI

Default framework for new Python web APIs, microservices, and lightweight HTMX SSR apps (plus existing `agents-cli` scaffolds), paired with `granian[uvloop]` and [foundation](../foundation/GUIDE.md) quality defaults.

Use [django](../django/GUIDE.md) for ORM/admin monoliths and [litestar](../litestar/GUIDE.md) when opting into `msgspec`-native throughput or built-in HTMX/CSRF plugins.

## Workflow

### 1. Bootstrap lean and declare direct imports

- Follow [bootstrap](references/bootstrap.md) for templates, settings, and tests, avoiding `fastapi[standard]` and `[standard-no-fastapi-cloud-cli]` (which pull `uvicorn` and legacy `httpx`).
- Keep `granian[reload]` in `--dev` only so `watchfiles` never ships in production images.
- Declare every directly imported package (`pydantic`, `starlette`, `opentelemetry-api`) explicitly in `pyproject.toml` instead of relying on transitive FastAPI pins.

### 2. Lock wire contracts and RFC 9457 errors

- Configure `FastAPI(max_body_size=1_048_576, form_limits=..., telemetry={"logs": False})` (use `form_limits` with `python-multipart` for multipart caps) and return RFC 9457 `application/problem+json` on HTTP, `422` validation, and redacted `500` errors ([api-design](../../../engineering/references/api-design.md)).
- Attach baseline security headers via pure ASGI middleware, attach the same headers on HTTP `500` handlers (`ServerErrorMiddleware` sits outside user middleware), and check in `openapi.json` (exported from `app.openapi()`) in an offline pytest test so wire drift appears in PR diffs.

### 3. Opt into native OpenTelemetry (`0.143+`)

- Add `[project.optional-dependencies] telemetry = ["fastapi[opentelemetry]>=0.165.2"]` only when exporting OTLP traces or metrics (pulls 13 packages including `requests` and `protobuf`).
- Enable via `FASTAPI_OTEL_AUTO_CONFIGURE=true` and `OTEL_EXPORTER_OTLP_ENDPOINT` using `http/protobuf` on port `4318` (since `grpc` warns and exports nothing).
- Keep `"logs": False` so native OpenTelemetry never exports raw tracebacks ([observability](../observability.md)).

### 4. Stream SSE cleanly (`0.135+`)

- Use `from fastapi.sse import EventSourceResponse, ServerSentEvent` with `Cache-Control: no-cache` and `X-Accel-Buffering: no`.
- Use `ServerSentEvent(data=...)` for JSON-encoded values (strings are quoted) and `ServerSentEvent(raw_data=...)` for raw text.
- Propagate `asyncio.CancelledError` and `await request.is_disconnected()` to cancel upstream streams under hard time and token caps.

### 5. Test offline with `httpx2` and manage dependencies (`0.165`–`0.168+`)

- Declare dev `httpx2>=2.18.1`, since Starlette `1.10+` warns on legacy `httpx` in `TestClient` (failing `filterwarnings = ["error"]`) and `< 2.18.0` is affected by CVE-2026-140868.
- Require FastAPI `>= 0.165.2` so the `opentelemetry._logs` deprecation warning on `opentelemetry-api>=1.46` resolves cleanly without pytest `filterwarnings` hacks.
- Use `Depends(..., scope="lifespan")` and `@asynccontextmanager` dependencies for shared resources, plus `Depends(..., max_concurrency=N)` to bound concurrent execution (`0.165`–`0.168.3`).

## Gotchas

### Typing and templates

- **Drop `from __future__ import annotations` only on `3.14+`-only repos**: Stringized annotations break closure-scoped `Annotated[Dep, Depends(...)]` inside `create_app()` factories with `PydanticUserError`.
- **Self-references and older Python**: Use `typing.Self` for self-references, and keep the future import on `< 3.14` targets.
- **Templates and static assets**: Declare `jinja2` (and `python-multipart` for POST forms) directly in `pyproject.toml`, configure `Jinja2Templates(env=Environment(loader=..., autoescape=True, undefined=StrictUndefined))`, and mount `StaticFiles` (`request.url_for("static", path=...)`).
- **HTML CSP and Tailwind**: Replace API `default-src 'none'` CSP with per-request nonce HTML CSP plus standalone [tailwind](../../../web-frontend/references/tailwind.md) (check its HTMX strict-CSP and `hx-swap-oob` notes).

### Scaffolds and bundled skill

- **Keep `agents-cli` scaffolds intact**: Preserve their generated server layout unless asked to migrate.
- **Bundled wheel skill (`0.133.1+`)**: Inspect the version-matched upstream skill directly from the installed wheel.

```bash
# locate bundled FastAPI wheel skill:
uv run python -c 'from importlib.util import find_spec; from pathlib import Path; print(Path(find_spec("fastapi").origin).with_name(".agents") / "skills/fastapi/SKILL.md")'
```

## Documentation

- [FastAPI](https://fastapi.tiangolo.com/)
- [FastAPI native telemetry](https://fastapi.tiangolo.com/advanced/opentelemetry/)
- [FastAPI release notes](https://fastapi.tiangolo.com/release-notes/)
- [FastAPI GitHub releases](https://github.com/fastapi/fastapi/releases)
- Upstream official skill: [fastapi/fastapi](https://github.com/fastapi/fastapi) ([vendor-skills](../../../agent-harnesses/references/vendor-skills.md))
