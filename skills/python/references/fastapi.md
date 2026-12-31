---
name: fastapi
description: "Build FastAPI ASGI services with Granian/uvicorn, RFC 9457 errors, auth libs, structured logs, and OTel."
---

# FastAPI

Default framework for Python web APIs with `granian[uvloop]` (preserve `uvicorn` on existing customer repos) layered on [foundation](foundation.md).

## Bootstrap & layout

- Install `fastapi` directly instead of `fastapi[standard*]` bundles, keeping `granian[reload]` in `--dev` only so `watchfiles` never ships in production.
- Declare direct imports (`pydantic`, `starlette`, `structlog`) explicitly in `pyproject.toml`.
- Wire `<slug> = "<package>:main"` with `create_app(config: Settings)` + `create_default_app()` factory in `src/<package>/__init__.py`, optional async SQLAlchemy lifespan + `/ready` (`503`) in `src/<package>/db.py`, and optional [compose.yaml](../../infra/templates/compose.yaml) for local Postgres.
- Add a `[tasks.dev]` reload task (`uv run --locked granian --interface asgi --factory --reload <package>:create_default_app`), a 3-line `__main__.py` calling `main()`, and `.env.example` listing variable names only (`HOST`, `PORT`, `ENVIRONMENT`, `DATABASE_URL`).

```bash
uv add fastapi 'granian[uvloop]' pydantic pydantic-settings starlette structlog
uv add --dev 'granian[reload]' httpx2 anyio
uv add --optional telemetry 'fastapi[opentelemetry]'  # only when exporting OTLP
```

## Contracts, security, logs & SSE

- **Security headers**: Attach headers in pure ASGI middleware on `http.response.start` (never buffering `BaseHTTPMiddleware`) AND directly on `500` handlers (`ServerErrorMiddleware` sits outside user middleware).
- **RFC 9457 errors**: Return `application/problem+json` errors per [api-design](../../engineering/references/api-design.md).
- **Auth libraries**: Apply [engineering/web-security](../../engineering/references/web-security.md) using `pyjwt[crypto]` (pinned algorithms), `authlib` (OIDC/OAuth2), `google-auth` (`google.oauth2.id_token` for Cloud Run/Tasks), and `argon2-cffi` (passwords).
- **Structured logs**: Configure `structlog` JSON on stdout without raw exception locals/secrets, and propagate `_granian` in `log_dictconfig`.
- **Opt-in OTel**: Enable `FASTAPI_OTEL_AUTO_CONFIGURE=true` over `http/protobuf` with `"logs": False` only when exporting traces.
- **Health & OpenAPI**: Keep `/health` dependency-free, bound `/ready` (`SELECT 1`) under one `5s` timeout, and test `app.openapi()` offline with `TestClient` + `httpx2`.
- **Native SSE**: Use `fastapi.sse` (`EventSourceResponse`, `ServerSentEvent`) with `await request.is_disconnected()`, `Cache-Control: no-cache`, and `X-Accel-Buffering: no`.
- **Database opt-in**: Add `'sqlalchemy[postgresql-asyncpg]'` (or `psycopg`) + `alembic` per [database-and-jobs](database-and-jobs.md), gating Docker `testcontainers` runs behind `-m integration --force-enable-socket`.
- **No `from __future__ import annotations`**: Stringized annotations break closure-scoped `Annotated[Dep, Depends(...)]` in `create_app()`.
- **HTML SSR**: Use `jinja2` (`autoescape=True, undefined=StrictUndefined`), per-request nonce CSP, and [tailwind](../../web-frontend/references/tailwind.md).
