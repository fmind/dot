---
name: database-and-jobs
description: "Configure PostgreSQL pools, SQLite WAL concurrency, async Alembic migrations, Postgres queues, Cloud Tasks, and obstore."
---

# Databases, Migrations, Jobs & Object Storage

Durable persistence, schema migrations, background queues, and object storage I/O.

[fastapi](fastapi/GUIDE.md) owns framework wiring, and [sql](../../sql/SKILL.md) owns CLI inspection.

## PostgreSQL

- **Driver choice**: Prefer `psycopg[binary,pool]` directly when clean SQL stays simpler than SQLAlchemy.
- **Async ORM**: Use `sqlalchemy[postgresql-asyncpg]` for pure async services.
- Behind PgBouncer transaction pooling, use `sqlalchemy[asyncio,postgresql-psycopgbinary]` with `prepare_threshold=None`.
- **Pool bounds**: Set `pool_pre_ping=True`, `pool_size=5`, `max_overflow=10`, and `pool_recycle=1800`.
- Keep `replicas * (pool_size + max_overflow)` under DB `max_connections`.
- **Statement timeouts**: Pass `statement_timeout: "10000"` in `asyncpg` `server_settings` or `options: "-c statement_timeout=10000"` for `psycopg`.
- **SQLAlchemy 2 and Psycopg 3**: Set `lazy="raise"` with explicit eager loading and `expire_on_commit=False` inside `async with session.begin():`.
- Use PEP 750 `t"..."` parameterized fragments for dynamic SQL.
- **Local dev and tests**: Copy [compose.yaml](../../infra/references/containerize/templates/compose.yaml) guarded by `-m integration`.
- Run `alembic upgrade head` once per session against `PostgresContainer`, rolling back a savepoint per test.

## Async Alembic Migrations

- Bind an explicit `naming_convention` on `Base.metadata` so autogenerate downgrades stay deterministic.
- Inspect every `--autogenerate` diff, use expand-and-contract for drops or non-nullables, and rehearse upgrade plus downgrade on a backup.
- Run migrations in a release job like [Cloud Run Jobs](../../gcloud/references/cloud-run/GUIDE.md#batch-jobs-and-worker-pools), never web worker startup.

```bash
uv add alembic && uv run alembic init --template async alembic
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

## SQLite Concurrency

- **Stdlib `sqlite3`**: Open short-lived ops with `contextlib.closing(sqlite3.connect(...))`.
- Set `busy_timeout` before `WAL` so lock switches wait instead of failing.
- **Persistent ASGI connection**: Init in lifespan with `check_same_thread=False`, `autocommit=True`, a `threading.Lock`, and `asyncio.to_thread`.
- **Serialize writers**: Use `BEGIN IMMEDIATE` or one writer queue.
- Concurrent `BEGIN DEFERRED` read-then-write transactions hit `database is locked` even under WAL.
- **Async SQLAlchemy SQLite**: Add `sqlalchemy[aiosqlite]`, set `dbapi_conn.isolation_level = None` on connect, and emit `BEGIN IMMEDIATE` on `begin`.

```sql
PRAGMA foreign_keys = ON;
PRAGMA busy_timeout = 5000;
PRAGMA journal_mode = WAL;
PRAGMA synchronous = NORMAL;
```

## Background Jobs

- **Simple `SKIP LOCKED` loop**: Poll with `SELECT ... FOR UPDATE SKIP LOCKED` over `psycopg` in the business transaction.
- Drain in-flight work under a bounded semaphore on `SIGTERM`.
- **Managed Postgres worker**: Prefer `procrastinate` (`procrastinate.contrib.alembic`, `lock_mode="mutex"`, `tzinfo` schedules) past a simple loop.
- Check the [library floor](craft.md#stdlib-first-decision-matrix) before adding queue deps.
- **Cloud Tasks push handlers**: Enqueue via `google-cloud-tasks` with bounded retries and verify `POST /tasks/<job>` via [Cloud Tasks OIDC](security-and-auth.md).
- Keep handlers idempotent on `X-CloudTasks-TaskName` and alert on terminal failures.
- **Batch runs**: Use [Cloud Run Jobs](../../gcloud/references/cloud-run/GUIDE.md#batch-jobs-and-worker-pools) with Cloud Scheduler for migrations or long batch jobs.

## Object Storage I/O

- **Async blob and Arrow streaming**: Use `obstore` (zero runtime deps, Rust wheel) under Workload Identity or ADC instead of buffering on container disks.
- **GCS admin and signed URLs**: Add `google-cloud-storage` only for V4 signed URLs, lifecycle rules, or IAM operations.
