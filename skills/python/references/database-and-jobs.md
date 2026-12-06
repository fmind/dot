---
name: database-and-jobs
description: "Configure Postgres/SQLite persistence, Alembic migrations, obstore, queues, and Cloud Tasks."
---

# Databases, Migrations, & Background Jobs

Durable persistence, object storage, and async jobs on PostgreSQL, SQLite, and Cloud Run ([fastapi](fastapi/GUIDE.md) and [containerize](../../infra/references/containerize/GUIDE.md) own framework and container wiring).

## PostgreSQL Pools & Local Dev

- **Direct SQL vs ORM**: prefer `psycopg[binary,pool]>=3.3.9` directly when clean SQL without an ORM keeps the codebase simpler (`14 MiB` vs `36 MiB` for SQLAlchemy). Add `sqlalchemy[postgresql-asyncpg]>=2.1.9` for pure async ORM services, or `sqlalchemy[postgresql-psycopg]` (`prepare_threshold=None`) behind PgBouncer transaction pooling.
- **Pool bounds & statement timeouts**: set `pool_pre_ping=True, pool_size=5, max_overflow=10, pool_recycle=1800` on `create_async_engine`, keeping `replicas * (pool_size + max_overflow)` under DB `max_connections`. Bound stalled queries via `connect_args={"server_settings": {"statement_timeout": "10000"}}` (`asyncpg`) or `connect_args={"options": "-c statement_timeout=10000"}` (`psycopg`).
- **SQLAlchemy 2 async traps & test isolation**: set `lazy="raise"` on ORM relationships and eager-load explicitly (`selectinload`/`joinedload`) to prevent `MissingGreenlet`. Keep `expire_on_commit=False` and explicit `async with session.begin():` transactions. Against session-scoped `PostgresContainer` fixtures, run `alembic upgrade head` once per session and wrap each test in a rolled-back savepoint.
- **Local container**: copy [compose.yaml](../../infra/references/containerize/templates/compose.yaml) (`127.0.0.1:5432:5432` Postgres/pgvector + `pg_isready` + named volume), and guard live tests behind `-m integration`.

## Async Alembic Migrations

1. **Bootstrap**: `UV_MALWARE_CHECK=1 uv add --preview-features malware-check 'alembic>=1.20.1' && uv run alembic init --template async alembic`.
1. **Explicit constraint names**: bind `MetaData(naming_convention={"ix": "ix_%(column_0_label)s", "uq": "uq_%(table_name)s_%(column_0_name)s", "ck": "ck_%(table_name)s_%(constraint_name)s", "fk": "fk_%(table_name)s_%(column_0_name)s_%(referred_table_name)s", "pk": "pk_%(table_name)s"})` on `Base.metadata` so autogenerate downgrades stay deterministic.
1. **Safe rollouts**: inspect every `alembic revision --autogenerate` diff, use expand-and-contract for drops/non-nullables, rehearse upgrade + downgrade on a backup copy, and run migrations in a release job rather than web worker startup.

## SQLite Concurrency

Prefer stdlib `sqlite3` (0 deps) with WAL pragmas on every connection (use `contextlib.closing(sqlite3.connect(...))` for short-lived ops, or a persistent connection + `asyncio.Lock` + `asyncio.to_thread` in async services, avoiding `aiosqlite`'s thread-per-connection quirks):

```sql
PRAGMA foreign_keys = ON;
PRAGMA journal_mode = WAL;
PRAGMA busy_timeout = 5000;
PRAGMA synchronous = NORMAL;
```

- **Serialize concurrent writers**: two concurrent `BEGIN DEFERRED` read-then-write transactions hit `database is locked` even under WAL + `busy_timeout`. Use `BEGIN IMMEDIATE` or a single writer queue.
- **SQLAlchemy async SQLite**: requires **`sqlalchemy[asyncio]`** (`greenlet`) plus `aiosqlite>=0.22.1`. Never open fresh `aiosqlite.connect()` per query (~45x thread-churn penalty). Disable Python `sqlite3`'s implicit transactions on connect (`dbapi_conn.isolation_level = None`) and emit `BEGIN IMMEDIATE` in an `@event.listens_for(engine.sync_engine, "begin")` listener so SQLAlchemy actually uses `BEGIN IMMEDIATE`.

## Background Jobs & Outbox

- **Simple Postgres queues**: use a small `SELECT ... FOR UPDATE SKIP LOCKED` loop over `psycopg` in the same DB transaction as business state, draining under a bounded semaphore on `SIGTERM`.
- **Managed Postgres task worker**: when retries, schedules, and concurrency controls outgrow a `SKIP LOCKED` loop, prefer org-maintained `procrastinate` (avoid solo-maintainer `pgqueuer`, which bundles 22 packages including `typer`/`rich`/`uvloop`).
- **GCP serverless push (`Cloud Tasks`)**: enqueue via `google-cloud-tasks` with bounded retries and verify `POST /tasks/<job>` via [Cloud Tasks OIDC](security-and-auth.md). Keep handlers idempotent on `X-CloudTasks-TaskName`, cap retry deadlines, and alert on terminal failures.

## Object Storage I/O

- **Async blob & Arrow streaming**: read/write GCS, S3, or R2 via `obstore>=0.12.1` (0 runtime deps on `3.13+`, Rust wheel) under Workload Identity/ADC instead of buffering on container disks.
- **Bucket admin & signed URLs**: add `google-cloud-storage>=3.17.1` for V4 signed URLs or GCS lifecycle/IAM.

## Documentation

- [Alembic async cookbook](https://alembic.sqlalchemy.org/en/latest/cookbook.html) · [SQLAlchemy naming conventions](https://docs.sqlalchemy.org/en/20/core/constraints.html#configuring-constraint-naming-conventions) · [Psycopg 3](https://www.psycopg.org/psycopg3/docs/) · [Procrastinate](https://procrastinate.readthedocs.io/) · [obstore](https://developmentseed.org/obstore/latest/) · [Cloud Storage Python](https://cloud.google.com/python/docs/reference/storage/latest) · [Cloud Tasks HTTP targets](https://cloud.google.com/tasks/docs/creating-http-target-tasks)
