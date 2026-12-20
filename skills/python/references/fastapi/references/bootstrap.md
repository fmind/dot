# FastAPI Application Bootstrap

Layer onto [foundation](../../foundation/GUIDE.md), adding DB or OTel extras only when needed. Existing services keep their framework, server, and database.

## Base Dependencies & Entry Points

1. **Install lean production packages** via [uv](../../foundation/GUIDE.md#uv) (skip `fastapi[standard]`, and keep `granian[reload]` in `--dev` so `watchfiles` never ships to production):
   ```bash
   UV_MALWARE_CHECK=1 uv add 'fastapi>=0.165.2' 'granian[uvloop]' pydantic pydantic-settings 'starlette>=1.10' structlog opentelemetry-api
   UV_MALWARE_CHECK=1 uv add --dev 'granian[reload]' 'httpx2>=2.18.1' anyio
   ```
   Optional OTLP export extra (add only when deploying with an OTel Collector):
   ```bash
   UV_MALWARE_CHECK=1 uv add --optional telemetry 'fastapi[opentelemetry]>=0.165.2'
   ```
1. **Shared files & script**: place [telemetry.py](../../foundation/templates/telemetry.py) at `src/<package>/telemetry.py` and [main.py.template](../../argparse/templates/main.py.template) at `src/<package>/__main__.py`, replacing `<slug>`/`<package>`/`<description>`.
   - Add `[project.scripts]` `<slug> = "<package>:main"`, and append Ruff `"FAST"` (`FAST001`-`FAST003`) to `[tool.ruff.lint] extend-select`.
   - Add `[tasks.dev]` (`uv run --locked granian --interface asgi --factory --reload <package>:create_default_app`).

## Profiles

- **Database-backed (default)**:
  - **Dependencies**: add `'sqlalchemy[postgresql-asyncpg]'` (or `'sqlalchemy[asyncio,postgresql-psycopgbinary]'` behind PgBouncer) and `--dev testcontainers`.
  - **App & local Postgres**: place [init.py.template](../templates/init.py.template) at `src/<package>/__init__.py`, [env.example](../templates/env.example) at `.env.example` + ignored `.env`, and [compose.yaml](../../../../infra/references/containerize/templates/compose.yaml). `Settings()` requires `DATABASE_URL` and closes CORS by default; keep `--help`/`--version` side-effect-free (defer heavy imports inside `main()` if startup latency matters).
  - **Tests**: add `markers = ["integration: requires local Docker and disposable external services"]` to `[tool.pytest]`, pass `-m "not integration"` to `[tasks.test]` so default runs stay offline, add `test:integration` (`uv run --locked pytest -m integration --force-enable-socket --timeout=600`), copy [test_web.py.template](../templates/test_web.py.template), [test_integration.py.template](../templates/test_integration.py.template), and [conftest.py](../templates/conftest.py) under `tests/`, and add default `pytest-claims` HTTP boundary specs under `tests/claims/` ([testing/acceptance](../../testing/references/acceptance.md)).
- **Stateless API** (webhooks, AI, Cloud Run microservices without a DB): start from [init.py.template](../templates/init.py.template) and [test_web.py.template](../templates/test_web.py.template), dropping SQLAlchemy, `database_url`, engine/lifespan, and `/ready`. Skip `.env.example` and `[tasks."test:integration"]` until needed.

## Application Conventions

- **DI & pools**: inject SQLAlchemy 2 async sessions via `Depends` with lifespan engine disposal and bounded pools (`pool_pre_ping=True, pool_size=5, max_overflow=10, pool_recycle=1800` + driver `statement_timeout`).
- **Persistence & auth wiring**: wire Alembic/SQLite WAL/queues per [database-and-jobs](../../database-and-jobs.md) and OIDC/JWT/HMAC/CSRF/headers per [security-and-auth](../../security-and-auth.md).
- **Health vs readiness**: `/health` has zero external dependencies, while `/ready` bounds pool + connect + `SELECT 1` under one `5s` deadline, returns `503` on failure, and preserves cancellation. Use a non-listening loopback port in offline tests.
- **Errors & logs**: return RFC 9457 `application/problem+json` (preserving safe field errors on `422` and redacting `500` bodies), log `error_type` + locals-free `error_frames` via [telemetry.py](../../foundation/templates/telemetry.py), and propagate `_granian` in `log_dictconfig` ([observability](../../observability.md)).
- **Security middleware**: attach baseline security headers via pure ASGI middleware and set `max_body_size=1_048_576`.
