---
name: fastapi
description: "Build FastAPI ASGI services with Granian, RFC 9457 errors, native SSE, opt-in OTel, and httpx2 testing."
---

# FastAPI

Default framework for new Python web APIs, microservices, and HTMX SSR apps with `granian[uvloop]` on [foundation](../foundation/GUIDE.md).

Preserve existing service frameworks and databases.

## Bootstrap & Template Map

- Skip `fastapi[standard]` and `[standard-no-fastapi-cloud-cli]`, which pull `uvicorn` and legacy `httpx`.
- Keep `granian[reload]` in `--dev` only so `watchfiles` never ships in prod.
- Declare direct imports (`pydantic`, `starlette`, `opentelemetry-api`) explicitly in `pyproject.toml`.
- Wire `<slug> = "<package>:main"` under `[project.scripts]`.
- Run `[tasks.dev]` via `uv run --locked granian --interface asgi --factory --reload <package>:create_default_app`.

```bash
uv add fastapi 'granian[uvloop]' pydantic pydantic-settings starlette structlog opentelemetry-api
uv add --dev 'granian[reload]' httpx2 anyio
uv add --optional telemetry 'fastapi[opentelemetry]'   # only when exporting OTLP
```

| Profile / Path                               | Template                                                                                                            | Notes                                                               |
| :------------------------------------------- | :------------------------------------------------------------------------------------------------------------------ | :------------------------------------------------------------------ |
| `src/<package>/__init__.py` (stateless)      | [init.py.template](templates/init.py.template)                                                                      | Closed CORS, COOP/CORP headers, RFC 9457, `/health`, `reload=False` |
| `src/<package>/telemetry.py` & `__main__.py` | [telemetry.py](../foundation/templates/telemetry.py), [main.py.template](../argparse/templates/main.py.template)    | Shared logs, trace fields, and CLI entry point                      |
| `tests/test_web.py`                          | [test_web.py.template](templates/test_web.py.template)                                                              | Offline `TestClient` suite (uses dev `httpx2`)                      |
| `src/<package>/db.py` (DB opt-in)            | [db.py.template](templates/db.py.template)                                                                          | Add `database_url: SecretStr` and call `mount_database(...)`        |
| `.env.example` & `compose.yaml` (DB opt-in)  | [env.example](templates/env.example), [compose.yaml](../../../infra/references/containerize/templates/compose.yaml) | Local Postgres with `pg_isready`                                    |
| `tests/conftest.py` & `test_integration.py`  | [conftest.py](templates/conftest.py), [test_integration.py.template](templates/test_integration.py.template)        | Add `integration` marker and `--force-enable-socket --timeout=600`  |

- **DB opt-in deps**: Add `'sqlalchemy[postgresql-asyncpg]'` or `'sqlalchemy[asyncio,postgresql-psycopgbinary]'`, plus `--dev testcontainers`.
- Wire pools and Alembic per [database-and-jobs](../database-and-jobs.md) and auth per [security-and-auth](../security-and-auth.md).
- Gate unit runs with `pytest -m "not integration"` and live Docker runs with `pytest -m integration --force-enable-socket --timeout=600`.

## Contracts, OTel, SSE & Testing

- **Wire contracts**: Set `FastAPI(max_body_size=1_048_576, form_limits=..., telemetry={"logs": False})`.
- Return `application/problem+json` per [api-design](../../../engineering/references/api-design.md).
- **HTTP `500` header gap**: Attach security headers in pure ASGI middleware and on `500` handlers because `ServerErrorMiddleware` sits outside user middleware.
- **OpenAPI and health**: Check in `openapi.json` from `app.openapi()` in an offline test.
- Keep `/health` dependency-free and bound `/ready` (`SELECT 1`) under one `5s` deadline returning `503` while preserving cancellation.
- Use a non-listening loopback port for offline readiness tests.
- **Logs and native OTel**: Log `error_type` and locals-free `error_frames` and propagate `_granian` in `log_dictconfig` per [observability](../observability.md).
- Enable `FASTAPI_OTEL_AUTO_CONFIGURE=true` over `http/protobuf` port `4318` (`grpc` warns and exports nothing), keeping `"logs": False`.
- **Native SSE**: Use `from fastapi.sse import EventSourceResponse, ServerSentEvent` (`data=...` or `raw_data=...`).
- Set `Cache-Control: no-cache` and `X-Accel-Buffering: no`, propagating `CancelledError` and `await request.is_disconnected()`.
- **Testing and DI**: Declare dev `httpx2` (Starlette warns on legacy `httpx`) and keep FastAPI and `opentelemetry-api` aligned in `uv.lock`.
- Use `Depends(..., scope="lifespan")` with `@asynccontextmanager` and `Depends(..., max_concurrency=N)`.

## Gotchas

- **Drop `from __future__ import annotations`**: Stringized annotations break closure-scoped `Annotated[Dep, Depends(...)]` in `create_app()` with `PydanticUserError`.
- Use `typing.Self` for self-references instead.
- **Templates and static**: Declare `jinja2` and `python-multipart` with `autoescape=True, undefined=StrictUndefined`, using `request.url_for("static", path=...)`.
- **HTML CSP**: Replace `default-src 'none'` with per-request nonce CSP and standalone [tailwind](../../../web-frontend/references/tailwind.md).
- **Scaffolds and bundled skill**: Preserve `agents-cli` server layouts unless asked to migrate, and inspect the wheel-bundled skill via `uv pip show fastapi`.
