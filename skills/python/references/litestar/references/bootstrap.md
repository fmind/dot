# Litestar Application Bootstrap

Start from [foundation](../../foundation/GUIDE.md), adding DB or OTel extras only when needed; new APIs default to [FastAPI](../../fastapi/GUIDE.md).

## Base Dependencies & Entry Points

1. **Install lean production packages** via [uv](../../foundation/GUIDE.md#uv) (skip `[standard]` to avoid `uvicorn`; keep `granian[reload]` in `--dev` so `watchfiles` never ships to production):
   ```bash
   UV_MALWARE_CHECK=1 uv add --preview-features malware-check 'litestar>=2.25.0' 'granian[uvloop]>=2.8.9' 'pydantic>=2.14.4' 'pydantic-settings>=2.16.3' 'structlog>=26.1.0' 'opentelemetry-api>=1.45.2'
   UV_MALWARE_CHECK=1 uv add --preview-features malware-check --dev 'granian[reload]>=2.8.9' 'anyio>=4.16.0'
   ```
   Base `litestar` includes CLI, `TestClient`, `msgspec`, and `polyfactory`; add `[jinja]` only for templates. Add OTLP export only under `--optional telemetry` (`litestar[opentelemetry]`, `opentelemetry-exporter-otlp-proto-http`) and wire `OpenTelemetryConfig` in `middleware=[...]` so HTTP spans actually emit.
1. **Shared files & script**: place [telemetry.py](../../foundation/templates/telemetry.py) at `src/<package>/telemetry.py` and [main.py](../../argparse/templates/main.py) at `src/<package>/__main__.py`, add `[project.scripts]` `<slug> = "<package>:main"`, replace `<slug>`/`<package>`/`<description>`, and add `[tasks.dev]` (`uv run --locked granian --interface asgi --factory --reload <package>:create_default_app`).

## Profiles

- **Stateless API**: place [init-api.py](../templates/init-api.py) at `src/<package>/__init__.py` and [test_api.py](../templates/test_api.py) at `tests/test_api.py`; add `[tasks."test:integration"]` only once integration tests exist.
- **Database-backed**: add `'sqlalchemy[postgresql-asyncpg]>=2.1.9'` (or `sqlalchemy[postgresql-psycopg]` with `psycopg[binary,pool]>=3.3.9` behind PgBouncer) and `--dev 'testcontainers>=4.15.0'`. Place [init.py](../templates/init.py) at `src/<package>/__init__.py`, [env.example](../templates/env.example) at `.env.example` + ignored `.env` (`DATABASE_URL` required on `Settings()`, CORS closed by default; `--help`/`--version` stay side-effect-free), and [compose.yaml](../../../../containers/references/containerize/templates/compose.yaml). Copy [test_web.py](../templates/test_web.py), [test_integration.py](../templates/test_integration.py), and [conftest.py](../templates/conftest.py) under `tests/`.

## Application Conventions

- **DI, pools, & auth**: inject SQLAlchemy 2 async sessions via `Provide` with lifespan disposal and bounded pools (`pool_pre_ping=True, pool_size=5, max_overflow=10, pool_recycle=1800` + driver `statement_timeout`); wire Alembic/SQLite/queues per [database-and-jobs](../../database-and-jobs.md) and OIDC/JWT/HMAC/CSRF/headers per [security-and-auth](../../security-and-auth.md).
- **Health vs readiness**: `/health` has zero external dependencies; `/ready` bounds pool + connect + `SELECT 1` under one `5s` deadline, returns `503` on failure, and preserves cancellation. Use a non-listening loopback port in offline tests.
- **`sync_to_thread` & HTTP client**: set `sync_to_thread=True` or `False` explicitly on sync handlers (else `LitestarWarning` fails strict warnings); share one `httpx2.AsyncClient` (`httpx.AsyncClient` if locked) per [api-client](../../api-client/GUIDE.md).
- **Logs, headers, & errors**: return RFC 9457 `application/problem+json` (preserving `ValidationException.extra` field details and redacting `500` bodies), log `error_type` + locals-free `error_frames` via [telemetry.py](../../foundation/templates/telemetry.py), attach baseline security headers via `ASGIMiddleware`, pass `logging_config=None`, and propagate `_granian` in `log_dictconfig` ([observability](../../observability.md)).
