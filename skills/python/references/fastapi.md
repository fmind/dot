---
name: fastapi
description: "Build FastAPI ASGI services with Granian/uvicorn, RFC 9457 errors, auth libs, structured logs, and OTel."
---

# FastAPI

Default framework for Python web APIs with `granian[uvloop]` (preserve `uvicorn` on existing customer repos) layered on [foundation](foundation/GUIDE.md).

## Bootstrap & Template Map

- Install `fastapi` directly instead of `fastapi[standard*]` bundles, keeping `granian[reload]` in `--dev` only so `watchfiles` never ships in production.
- Declare direct imports (`pydantic`, `starlette`, `structlog`) explicitly in `pyproject.toml`.
- Wire `<slug> = "<package>:main"`, and uncomment `[tasks.dev]` in [mise.toml](../templates/mise.toml) for local reload.

```bash
uv add fastapi 'granian[uvloop]' pydantic pydantic-settings starlette structlog
uv add --dev 'granian[reload]' httpx2 anyio
uv add --optional telemetry 'fastapi[opentelemetry]'  # only when exporting OTLP
```

| Path                        | Template                                                  | Notes                                                       |
| :-------------------------- | :-------------------------------------------------------- | :---------------------------------------------------------- |
| `src/<package>/__init__.py` | [init.py.template](../templates/fastapi/init.py.template) | Closed CORS, security headers, RFC 9457, `/health`, Granian |
| `src/<package>/db.py`       | [db.py.template](../templates/fastapi/db.py.template)     | Opt-in async SQLAlchemy engine, lifespan, `/ready` (`503`)  |
| `compose.yaml`              | [compose.yaml](../../infra/templates/compose.yaml)        | Opt-in local Postgres with `pg_isready`                     |

- Add a 3-line `__main__.py` calling `main()`, plus `.env.example` listing variable names only (`HOST`, `PORT`, `ENVIRONMENT`, `DATABASE_URL`).

## Contracts, Security, Logs & SSE

- **Security headers**: Attach headers in pure ASGI middleware AND directly on `500` handlers (`ServerErrorMiddleware` sits outside user middleware).
- **RFC 9457 errors**: Return `application/problem+json` errors per [api-design](../../engineering/references/api-design.md).
- **Auth libraries**: Apply [engineering/web-security](../../engineering/references/web-security.md) using `pyjwt[crypto]` (pinned algorithms) and `authlib` (OIDC/OAuth2).
- **Cloud & password auth**: Use `google-auth` (`google.oauth2.id_token` for Cloud Run/Tasks) and `argon2-cffi` (passwords).
- **Structured logs**: Configure `structlog` JSON on stdout without raw exception locals/secrets, and propagate `_granian` in `log_dictconfig`.
- **Opt-in OTel**: Enable `FASTAPI_OTEL_AUTO_CONFIGURE=true` over `http/protobuf` with `"logs": False` only when exporting traces.
- **Health & OpenAPI**: Keep `/health` dependency-free, bound `/ready` (`SELECT 1`) under one `5s` timeout, and test `app.openapi()` offline with `TestClient` + `httpx2`.
- **Native SSE**: Use `fastapi.sse` (`EventSourceResponse`, `ServerSentEvent`) with `await request.is_disconnected()`.
- **SSE headers**: Set `Cache-Control: no-cache` and `X-Accel-Buffering: no`.
- **Database opt-in**: Add `'sqlalchemy[postgresql-asyncpg]'` (or `psycopg`) + `alembic` per [database-and-jobs](database-and-jobs.md).
- **Integration DB tests**: Gate Docker `testcontainers` runs behind `-m integration --force-enable-socket`.
- **No `from __future__ import annotations`**: Stringized annotations break closure-scoped `Annotated[Dep, Depends(...)]` in `create_app()`.
- **HTML SSR**: Use `jinja2` (`autoescape=True, undefined=StrictUndefined`), per-request nonce CSP, and [tailwind](../../web-frontend/references/tailwind.md).
