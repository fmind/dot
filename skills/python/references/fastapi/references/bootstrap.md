# FastAPI Application Bootstrap

Layer onto [foundation](../../foundation/GUIDE.md), adding DB or OTel extras only when needed; existing services keep their framework, server, and database.

## Base Dependencies & Entry Points

1. **Install lean production packages** via [uv](../../foundation/GUIDE.md#uv) (skip `fastapi[standard]`; keep `granian[reload]` in `--dev` so `watchfiles` never ships to production):
   ```bash
   UV_MALWARE_CHECK=1 uv add --preview-features malware-check 'fastapi>=0.165.0' 'granian[uvloop]>=2.8.9' 'pydantic>=2.14.4' 'pydantic-settings>=2.16.3' 'starlette>=1.10.0' 'structlog>=26.1.0' 'opentelemetry-api>=1.45.2'
   UV_MALWARE_CHECK=1 uv add --preview-features malware-check --dev 'granian[reload]>=2.8.9' 'httpx2>=2.16.2' 'anyio>=4.16.0'
   ```
   Optional OTLP export extra (add only when deploying with an OTel Collector):
   ```bash
   UV_MALWARE_CHECK=1 uv add --preview-features malware-check --optional telemetry 'fastapi[opentelemetry]>=0.165.0'
   ```
1. **Shared files & script**: place [telemetry.py](../../foundation/templates/telemetry.py) at `src/<package>/telemetry.py` and [main.py](../../argparse/templates/main.py) at `src/<package>/__main__.py`, add `[project.scripts]` `<slug> = "<package>:main"`, add Ruff `FAST` rules (`FAST001`-`FAST003`) to `[tool.ruff.lint] select`, replace `<slug>`/`<package>`/`<description>`, and add `[tasks.dev]` (`uv run --locked granian --interface asgi --factory --reload <package>:create_default_app`).

## Profiles

- **Stateless API** (webhooks, AI, Cloud Run microservices without a DB): place [init-api.py](../templates/init-api.py) at `src/<package>/__init__.py` and [test_api.py](../templates/test_api.py) at `tests/test_api.py`; add `[tasks."test:integration"]` only once integration tests exist.
- **Database-backed**:
  - **Dependencies**: add `'sqlalchemy[postgresql-asyncpg]>=2.1.9'` (or `sqlalchemy[postgresql-psycopg]` with `psycopg[binary,pool]>=3.3.9` behind PgBouncer) and `--dev 'testcontainers>=4.15.0'`.
  - **App & local Postgres**: place [init.py](../templates/init.py) at `src/<package>/__init__.py`, [env.example](../templates/env.example) at `.env.example` + ignored `.env` (`DATABASE_URL` required on `Settings()`, CORS closed by default; `--help`/`--version` stay side-effect-free and fast via deferred imports), and [compose.yaml](../../../../infra/references/containerize/templates/compose.yaml).
  - **Tests**: keep `test` offline, add `test:integration` (`uv run --locked pytest -m integration --force-enable-socket --timeout=600`), and copy [test_web.py](../templates/test_web.py), [test_integration.py](../templates/test_integration.py), and [conftest.py](../templates/conftest.py) under `tests/`.

## Application Conventions

- **DI, pools, & auth**: inject SQLAlchemy 2 async sessions via `Depends` with lifespan engine disposal and bounded pools (`pool_pre_ping=True, pool_size=5, max_overflow=10, pool_recycle=1800` + driver `statement_timeout`); wire Alembic/SQLite WAL/queues per [database-and-jobs](../../database-and-jobs.md) and OIDC/JWT/HMAC/CSRF/headers per [security-and-auth](../../security-and-auth.md).
- **Health vs readiness**: `/health` has zero external dependencies; `/ready` bounds pool + connect + `SELECT 1` under one `5s` deadline, returns `503` on failure, and preserves cancellation. Use a non-listening loopback port in offline tests.
- **Logs, headers, & OTel**: return RFC 9457 `application/problem+json` (preserving safe field errors on `422` and redacting `500` bodies), log `error_type` + locals-free `error_frames` via [telemetry.py](../../foundation/templates/telemetry.py), attach baseline security headers via pure ASGI middleware, set `max_body_size=1_048_576`, and propagate `_granian` in `log_dictconfig` ([observability](../../observability.md)).
