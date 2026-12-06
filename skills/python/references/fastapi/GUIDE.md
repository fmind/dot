---
name: fastapi
description: "Build FastAPI ASGI services with Granian, RFC 9457 errors, native SSE, opt-in OTel, and httpx2 testing."
---

# FastAPI

Default framework for new Python web APIs, microservices, and lightweight HTMX SSR apps (plus existing `agents-cli` scaffolds), paired with `granian[uvloop]` and [foundation](../foundation/GUIDE.md) quality defaults. Use [django](../django/GUIDE.md) for ORM/admin monoliths and [litestar](../litestar/GUIDE.md) when opting into `msgspec`-native throughput or built-in HTMX/CSRF plugins.

## Workflow

1. **Bootstrap lean**: follow [bootstrap](references/bootstrap.md) (templates, settings, tests). Avoid `fastapi[standard]` / `[standard-no-fastapi-cloud-cli]`, which pull `uvicorn` and legacy `httpx`. Keep `granian[reload]` in `--dev` only (`watchfiles` does not belong in production images).
1. **Declare direct imports for `deptry`**: `fastapi` pulls `pydantic`, `starlette`, and lightweight `opentelemetry-api` transitively. Declare any package you import directly (`pydantic`, `starlette`, `opentelemetry-api`) in `pyproject.toml` so `deptry` passes cleanly.
1. **Lock wire contracts & errors**: set `FastAPI(max_body_size=1_048_576, telemetry={"logs": False})`, return RFC 9457 `application/problem+json` on HTTP, `422` validation, and redacted `500` errors ([api-design](../api-design.md)), attach baseline security headers via pure ASGI middleware, and check in `openapi.json` (exported from `app.openapi()`) in an offline pytest test so wire drift shows in PR diffs.
1. **Opt into native OpenTelemetry (`0.143+`)**: add `[project.optional-dependencies] telemetry = ["fastapi[opentelemetry]>=0.165.0"]` only when exporting OTLP traces/metrics (pulls 13 packages including `requests` and `protobuf`). Enable via `FASTAPI_OTEL_AUTO_CONFIGURE=true` + `OTEL_EXPORTER_OTLP_ENDPOINT` (`http/protobuf` port `4318` is default, while `grpc` warns and exports nothing). Keep `"logs": False` so native OTel does not export raw exception messages or tracebacks ([observability](../observability.md)).
1. **Stream SSE cleanly (`0.135+`)**: use `from fastapi.sse import EventSourceResponse, ServerSentEvent` with `Cache-Control: no-cache` and `X-Accel-Buffering: no`. Note `ServerSentEvent(data=...)` JSON-encodes values (quoting strings), while `ServerSentEvent(raw_data=...)` sends raw text. Propagate `asyncio.CancelledError` / `await request.is_disconnected()` to cancel upstream streams under hard time/token caps.
1. **Test offline with `httpx2`**: declare dev `httpx2>=2.16.2` (`Starlette 1.10+` warns on legacy `httpx` in `TestClient`, failing `filterwarnings = ["error"]`). Until FastAPI replaces its `opentelemetry._logs` import, append `"ignore:The opentelemetry\\._logs module is deprecated:DeprecationWarning:fastapi\\.telemetry\\._api"` after `"error"` in `[tool.pytest]` `filterwarnings` on `opentelemetry-api>=1.46`.

## Gotchas

- **Drop `from __future__ import annotations` only on `3.14+`-only repos**: stringized annotations break closure-scoped `Annotated[Dep, Depends(...)]` inside `create_app()` factories with `PydanticUserError`. Use `typing.Self` for self-references (keep the future import on `< 3.14` targets).
- **Static, SSR & HTMX**: declare `jinja2` (and `python-multipart` for POST forms) directly in `pyproject.toml`, configure `Jinja2Templates(env=Environment(loader=..., autoescape=True, undefined=StrictUndefined))`, mount `StaticFiles` (`request.url_for("static", path=...)`), and replace API `default-src 'none'` CSP with per-request nonce HTML CSP + standalone [tailwind](../../../web-frontend/references/tailwind.md) (see its HTMX strict-CSP and `hx-swap-oob` notes).
- **Bundled wheel skill (`0.133.1+`)**: read the version-matched skill via `uv run python -c 'from importlib.util import find_spec; from pathlib import Path; print(Path(find_spec("fastapi").origin).with_name(".agents") / "skills/fastapi/SKILL.md")'`.
- **Keep `agents-cli` scaffolds intact**: preserve their generated server layout unless asked to migrate.

## Official Skills & Docs

Upstream: [fastapi/fastapi](https://github.com/fastapi/fastapi) (per [vendor-skills](../../../agent-harnesses/references/vendor-skills.md)). Docs: [FastAPI](https://fastapi.tiangolo.com/) · [native telemetry](https://fastapi.tiangolo.com/advanced/opentelemetry/) · [release notes](https://fastapi.tiangolo.com/release-notes/) · [GitHub releases](https://github.com/fastapi/fastapi/releases).
