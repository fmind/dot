# Litestar Application Bootstrap

Start from [foundation](../../foundation/GUIDE.md), adding DB or OTel extras only when needed. New APIs default to [FastAPI](../../fastapi/GUIDE.md).

## Dependencies & Entry Points

1. **Install lean production packages** via [uv](../../foundation/GUIDE.md#uv) (skip `[standard]` to avoid `uvicorn`, and keep `granian[reload]` in `--dev` so `watchfiles` never ships to production):
   ```bash
   UV_MALWARE_CHECK=1 uv add --preview-features malware-check 'litestar>=2.25.0' 'granian[uvloop]>=2.8.9' 'pydantic>=2.14.4' 'pydantic-settings>=2.16.3' 'structlog>=26.1.0' 'opentelemetry-api>=1.45.2'
   UV_MALWARE_CHECK=1 uv add --preview-features malware-check --dev 'granian[reload]>=2.8.9' 'anyio>=4.16.0'
   ```
   Base `litestar` ships `TestClient`, `msgspec`, and `polyfactory`, so add `[jinja]` only for templates. Add OTLP export only under `--optional telemetry` (`litestar[opentelemetry]`, `opentelemetry-exporter-otlp-proto-http`) and wire `OpenTelemetryConfig` in `middleware=[...]`.
1. **Shared files & CLI entry**: reuse [telemetry.py](../../foundation/templates/telemetry.py) and [main.py](../../argparse/templates/main.py), add `[project.scripts]` `<slug> = "<package>:main"`, and add `[tasks.dev]` (`uv run --locked granian --interface asgi --factory --reload <package>:create_default_app`).
1. **Database-backed apps**: add `sqlalchemy[postgresql-asyncpg]` (or `psycopg[binary,pool]` behind PgBouncer) and `--dev testcontainers`. Reuse [compose.yaml](../../../../infra/references/containerize/templates/compose.yaml) and keep `--help`/`--version` free of env loading.

## Application Conventions

- **DI, pools, & auth**: inject SQLAlchemy 2 async sessions via `Provide` with lifespan disposal and bounded pools (`pool_pre_ping=True, pool_size=5, max_overflow=10, pool_recycle=1800` + driver `statement_timeout`). Wire Alembic/SQLite/queues per [database-and-jobs](../../database-and-jobs.md) and auth per [security-and-auth](../../security-and-auth.md).
- **Health vs readiness**: `/health` stays dependency-free, while `/ready` bounds pool + connect + `SELECT 1` under one `5s` deadline, returns `503` on failure, and preserves cancellation.
- **`sync_to_thread` & HTTP client**: set `sync_to_thread=True` or `False` explicitly on sync handlers (else `LitestarWarning` fails strict warnings). Share one `httpx2.AsyncClient` (`httpx.AsyncClient` if locked) per [api-client](../../api-client/GUIDE.md).
- **Logs, headers, & errors**: return RFC 9457 `application/problem+json` (preserving `ValidationException.extra` field details and redacting `500` bodies), log `error_type` + locals-free `error_frames` via [telemetry.py](../../foundation/templates/telemetry.py), attach baseline security headers via `ASGIMiddleware`, pass `logging_config=None`, and propagate `_granian` in `log_dictconfig` ([observability](../../observability.md)).
