# FastAPI Application Bootstrap

Layer onto [foundation](../../foundation/GUIDE.md), adding DB or OTel extras only when needed.

Existing services keep their framework, server, and database.

## Base Dependencies & Entry Points

### 1. Install lean production packages

- Skip `fastapi[standard]` and keep `granian[reload]` in `--dev` so `watchfiles` never ships to production.

```bash
uv add fastapi 'granian[uvloop]' pydantic pydantic-settings starlette structlog opentelemetry-api
uv add --dev 'granian[reload]' httpx2 anyio
# optional OTLP export extra when deploying with an OTel Collector:
uv add --optional telemetry 'fastapi[opentelemetry]'
```

### 2. Wire shared files and dev entry point

- Place [telemetry.py](../../foundation/templates/telemetry.py) at `src/<package>/telemetry.py` and [main.py.template](../../argparse/templates/main.py.template) at `src/<package>/__main__.py`, replacing `<slug>`, `<package>`, and `<description>`.
- Add `<slug> = "<package>:main"` under `[project.scripts]`.

```bash
# [tasks.dev] command:
uv run --locked granian --interface asgi --factory --reload <package>:create_default_app
```

## Profiles

### Database-backed (default)

- **Dependencies**: Add `'sqlalchemy[postgresql-asyncpg]'` or `'sqlalchemy[asyncio,postgresql-psycopgbinary]'` behind PgBouncer, plus `--dev testcontainers`.
- **App and local Postgres**: Place [init.py.template](../templates/init.py.template) at `src/<package>/__init__.py`, [env.example](../templates/env.example) at `.env.example` with an ignored `.env`, and [compose.yaml](../../../../infra/references/containerize/templates/compose.yaml).
- **Startup defaults**: `Settings()` requires `DATABASE_URL` and closes CORS by default while keeping `--help` and `--version` side-effect-free.
- **Unit and integration templates**: Add `markers = ["integration: requires local Docker and disposable external services"]` to `[tool.pytest]`.
- Copy [test_web.py.template](../templates/test_web.py.template), [test_integration.py.template](../templates/test_integration.py.template), and [conftest.py](../templates/conftest.py) under `tests/`.
- **Acceptance specs**: Add default `pytest-claims` HTTP boundary specs under `tests/claims/` per [testing/acceptance](../../testing/references/acceptance.md).

```toml
# mise.toml test tasks:
[tasks.test]
run = 'uv run --locked pytest -m "not integration"'

[tasks."test:integration"]
run = "uv run --locked pytest -m integration --force-enable-socket --timeout=600"
```

### Stateless API

- Start webhooks, AI services, and Cloud Run microservices without a DB from [init.py.template](../templates/init.py.template) and [test_web.py.template](../templates/test_web.py.template).
- Drop SQLAlchemy, `database_url`, engine lifespan, `/ready`, `.env.example`, and `[tasks."test:integration"]` until needed.

## Application Conventions

- **DI and pools**: Inject SQLAlchemy 2 async sessions via `Depends` with lifespan disposal, `pool_pre_ping=True`, `pool_size=5`, `max_overflow=10`, `pool_recycle=1800`, and driver `statement_timeout`.
- **Persistence and auth**: Wire Alembic, SQLite WAL, and queues per [database](../../database.md) and OIDC, JWT, HMAC, CSRF, and headers per [security-and-auth](../../security-and-auth.md).
- **Health and readiness**: Keep `/health` dependency-free and bound `/ready` pool plus `SELECT 1` under one `5s` deadline returning `503` while preserving cancellation.
- Use a non-listening loopback port in offline tests.
- **Errors and logs**: Return RFC 9457 `application/problem+json` with safe `422` field errors and redacted `500` bodies.
- Log `error_type` and locals-free `error_frames` via [telemetry.py](../../foundation/templates/telemetry.py), and propagate `_granian` in `log_dictconfig` per [observability](../../observability.md).
- **Security middleware**: Attach baseline security headers via pure ASGI middleware and set `max_body_size=1_048_576`.
