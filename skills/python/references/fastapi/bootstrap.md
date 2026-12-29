# FastAPI Application Bootstrap

Layer onto [foundation](../foundation/GUIDE.md), adding DB or OTel extras only when needed.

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

- Place [telemetry.py](../foundation/templates/telemetry.py) at `src/<package>/telemetry.py` and [main.py.template](../argparse/templates/main.py.template) at `src/<package>/__main__.py`, replacing `<slug>`, `<package>`, and `<description>`.
- Add `<slug> = "<package>:main"` under `[project.scripts]`.

```bash
# [tasks.dev] command:
uv run --locked granian --interface asgi --factory --reload <package>:create_default_app
```

## Profiles

### Stateless API (default)

- Place [init.py.template](templates/init.py.template) at `src/<package>/__init__.py` and [test_web.py.template](templates/test_web.py.template) at `tests/test_web.py`.
- Ships `Settings` with closed CORS, `SecurityHeadersMiddleware` (including COOP/CORP), RFC 9457 error handlers, `/health`, and `reload=False` (`[tasks.dev]` owns reload).

### Database-backed (opt-in)

- **Dependencies**: Add `'sqlalchemy[postgresql-asyncpg]'` or `'sqlalchemy[asyncio,postgresql-psycopgbinary]'` behind PgBouncer, plus `--dev testcontainers`.
- **Module and local Postgres**: Copy [db.py.template](templates/db.py.template) to `src/<package>/db.py`, add `database_url: SecretStr` to `Settings`, call `mount_database(app, config.database_url)`, and copy [env.example](templates/env.example) + [compose.yaml](../../../infra/references/containerize/templates/compose.yaml).
- **Integration tests**: Add `markers = ["integration: requires local Docker and disposable external services"]` to `[tool.pytest]`.
- Copy [test_integration.py.template](templates/test_integration.py.template) and [conftest.py](templates/conftest.py) under `tests/`, and wire `[tasks."test:integration"]`.

```toml
# mise.toml test tasks when integration tests exist:
[tasks.test]
run = 'uv run --locked pytest -m "not integration"'

[tasks."test:integration"]
run = "uv run --locked pytest -m integration --force-enable-socket --timeout=600"
```

## Application Conventions

- **DI and pools**: Inject SQLAlchemy 2 async sessions via `Depends` with lifespan disposal, `pool_pre_ping=True`, `pool_size=5`, `max_overflow=10`, `pool_recycle=1800`, and driver `statement_timeout`.
- **Persistence and auth**: Wire Alembic, SQLite WAL, and queues per [database](../database.md) and OIDC, JWT, HMAC, CSRF, and headers per [security-and-auth](../security-and-auth.md).
- **Health and readiness**: Keep `/health` dependency-free and bound `/ready` pool plus `SELECT 1` under one `5s` deadline returning `503` while preserving cancellation.
- Use a non-listening loopback port in offline tests.
- **Errors and logs**: Return RFC 9457 `application/problem+json` with safe `422` field errors and redacted `500` bodies.
- Log `error_type` and locals-free `error_frames` via [telemetry.py](../foundation/templates/telemetry.py), and propagate `_granian` in `log_dictconfig` per [observability](../observability.md).
- **Security middleware**: Attach baseline security headers via pure ASGI middleware and set `max_body_size=1_048_576`.
