---
name: database
description: "Configure PostgreSQL pools, SQLite WAL concurrency, and async Alembic migrations."
---

# Databases and Migrations

Durable relational persistence and schema migrations on PostgreSQL and SQLite.

[fastapi](fastapi/GUIDE.md) owns framework wiring, and [jobs-and-storage](jobs-and-storage.md) owns queues and object storage.

## PostgreSQL

### Pools and queries

- **Direct SQL vs ORM**: Prefer `psycopg[binary,pool]` directly when clean SQL keeps the codebase simpler and lighter than SQLAlchemy.
- **Async ORM extras**: Add `sqlalchemy[postgresql-asyncpg]` for pure async services, or `sqlalchemy[asyncio,postgresql-psycopgbinary]` with `prepare_threshold=None` behind PgBouncer transaction pooling.
- **Pool bounds**: Set `pool_pre_ping=True`, `pool_size=5`, `max_overflow=10`, and `pool_recycle=1800`, keeping `replicas * (pool_size + max_overflow)` under DB `max_connections`.
- **Statement timeouts**: Bound stalled queries with `statement_timeout: "10000"` in `server_settings` for `asyncpg` or `options: "-c statement_timeout=10000"` for `psycopg`.
- **SQLAlchemy 2 and Psycopg 3**: Set `lazy="raise"` with explicit eager loading and keep `expire_on_commit=False` inside `async with session.begin():`.
- Use PEP 750 `t"..."` parameterized fragments when composing dynamic SQL.

### Local dev and tests

- **Savepoint isolation**: Run `alembic upgrade head` once per session against `PostgresContainer`, then wrap each test in a rolled-back savepoint.
- **Compose dev stack**: Copy [compose.yaml](../../infra/references/containerize/templates/compose.yaml) (`127.0.0.1:5432:5432` Postgres with `pg_isready`) and guard live tests behind `-m integration`.

## Async Alembic Migrations

### 1. Bootstrap and bind constraint names

- Bind an explicit `naming_convention` on `Base.metadata` so autogenerate downgrades stay deterministic.

```bash
uv add alembic
uv run alembic init --template async alembic
```

```python
MetaData(
    naming_convention={
        "ix": "ix_%(column_0_label)s",
        "uq": "uq_%(table_name)s_%(column_0_name)s",
        "ck": "ck_%(table_name)s_%(constraint_name)s",
        "fk": "fk_%(table_name)s_%(column_0_name)s_%(referred_table_name)s",
        "pk": "pk_%(table_name)s",
    }
)
```

### 2. Rehearse safe rollouts

- Inspect every `alembic revision --autogenerate` diff and use expand-and-contract for drops or non-nullables.
- Rehearse upgrade plus downgrade on a backup copy before production.
- Run migrations in a release job such as [Cloud Run Jobs](../../gcloud/references/cloud-run/references/deployment.md#batch-jobs-and-schedules) instead of web worker startup.

## SQLite Concurrency

### Pragmas and writer serialization

- **Stdlib `sqlite3` setup**: Open short-lived ops with `contextlib.closing(sqlite3.connect(...))`, setting `busy_timeout` before `WAL` so lock switches wait instead of failing.
- **Persistent ASGI connection**: Initialize in lifespan with `check_same_thread=False`, `autocommit=True`, a `threading.Lock` inside the worker, and `asyncio.to_thread`.
- **Serialize writers**: Use `BEGIN IMMEDIATE` or one writer queue, because concurrent `BEGIN DEFERRED` read-then-write transactions hit `database is locked` even under WAL.
- **Async SQLAlchemy SQLite**: Install `sqlalchemy[aiosqlite]`, set `dbapi_conn.isolation_level = None` on connect, and emit `BEGIN IMMEDIATE` in a `begin` event listener.

```sql
PRAGMA foreign_keys = ON;
PRAGMA busy_timeout = 5000;
PRAGMA journal_mode = WAL;
PRAGMA synchronous = NORMAL;
```

## Documentation

- [Alembic async cookbook](https://alembic.sqlalchemy.org/en/latest/cookbook.html)
- [SQLAlchemy naming conventions](https://docs.sqlalchemy.org/en/21/core/constraints.html#configuring-constraint-naming-conventions)
- [Psycopg 3](https://www.psycopg.org/psycopg3/docs/)
- Companion guide: [jobs-and-storage](jobs-and-storage.md)
- Companion guide: [sql](../../sql/SKILL.md)
