---
name: database-and-jobs
description: "Configure Postgres/SQLite persistence, Alembic migrations, obstore, queues, and Cloud Tasks."
---

# Databases, Migrations, & Background Jobs

Durable persistence, object storage, and async jobs on PostgreSQL, SQLite, and Cloud Run. [fastapi](fastapi/GUIDE.md) and [containerize](../../infra/references/containerize/GUIDE.md) own framework and container wiring.

## PostgreSQL Pools & Local Dev

- **Direct SQL vs ORM**: Prefer `psycopg[binary,pool]` directly when clean SQL keeps the codebase simpler (`14 MiB` vs `36 MiB` for SQLAlchemy). Add `sqlalchemy[postgresql-asyncpg]` for pure async ORM services, or `sqlalchemy[asyncio,postgresql-psycopgbinary]` (`prepare_threshold=None`; includes `greenlet` on SQLAlchemy 2.1+) behind PgBouncer transaction pooling.
- **Pool bounds and statement timeouts**: Set `pool_pre_ping=True, pool_size=5, max_overflow=10, pool_recycle=1800` on `create_async_engine`, keeping `replicas * (pool_size + max_overflow)` under DB `max_connections`. Bound stalled queries via `connect_args={"server_settings": {"statement_timeout": "10000"}}` (`asyncpg`) or `connect_args={"options": "-c statement_timeout=10000"}` (`psycopg`).
- **SQLAlchemy 2.1 & Psycopg 3.3**: Set `lazy="raise"` on relationships and eager-load explicitly (`selectinload`/`joinedload`) to prevent `MissingGreenlet`, keep `expire_on_commit=False` with explicit `async with session.begin():` transactions, and prefer PEP 750 `t"..."` / `tstring()` safe parameterized SQL when composing dynamic fragments.
- **Test isolation and local dev**: Against session-scoped `PostgresContainer` fixtures, run `alembic upgrade head` once per session and wrap each test in a rolled-back savepoint. Copy [compose.yaml](../../infra/references/containerize/templates/compose.yaml) (`127.0.0.1:5432:5432` Postgres/pgvector plus `pg_isready` and named volume) and guard live tests behind `-m integration`.

## Async Alembic Migrations

### 1. Bootstrap and bind explicit constraint names

- Bind an explicit `naming_convention` on `Base.metadata` so autogenerate downgrades stay deterministic.

```bash
UV_MALWARE_CHECK=1 uv add --preview-features malware-check alembic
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

- Inspect every `alembic revision --autogenerate` diff, use expand-and-contract for drops or non-nullables, rehearse upgrade plus downgrade on a backup copy, and run migrations in a release job (such as [Cloud Run Jobs](../../gcloud/references/cloud-run/GUIDE.md#batch-jobs--schedules)) rather than web worker startup.

## SQLite Concurrency

- Prefer stdlib `sqlite3` (0 deps) with WAL pragmas on every connection (`busy_timeout` before `WAL` so lock switches wait instead of failing). Use `contextlib.closing(sqlite3.connect(...))` for short-lived ops, or a persistent connection initialized in ASGI lifespan with `check_same_thread=False`, `autocommit=True`, a `threading.Lock` acquired inside the worker, and `asyncio.to_thread`.
- **Serialize concurrent writers**: Two concurrent `BEGIN DEFERRED` read-then-write transactions hit `database is locked` even under WAL plus `busy_timeout`, so use `BEGIN IMMEDIATE` or a single writer queue.
- **SQLAlchemy async SQLite**: Install `sqlalchemy[aiosqlite]` (bundles `sqlalchemy[asyncio]`/`greenlet` and `aiosqlite`; never open fresh `aiosqlite.connect()` per query). Set `dbapi_conn.isolation_level = None` on connect and emit `BEGIN IMMEDIATE` in an `@event.listens_for(engine.sync_engine, "begin")` listener.

```sql
PRAGMA foreign_keys = ON;
PRAGMA busy_timeout = 5000;
PRAGMA journal_mode = WAL;
PRAGMA synchronous = NORMAL;
```

## Background Jobs & Outbox

- **Simple Postgres queues**: Use a small `SELECT ... FOR UPDATE SKIP LOCKED` loop over `psycopg` in the same DB transaction as business state, draining under a bounded semaphore on `SIGTERM`.
- **Managed Postgres task worker**: When retries, schedules, and concurrency controls outgrow a `SKIP LOCKED` loop, prefer org-maintained `procrastinate` (`3.12+` adds `procrastinate.contrib.alembic`, `lock_mode="mutex"`, and `tzinfo` periodic scheduling) over rejected queue wrappers listed in [library-floor](craft/references/library-floor.md).
- **GCP serverless push (`Cloud Tasks`) and batch (`Cloud Run Jobs`)**: Enqueue async HTTP work via `google-cloud-tasks` with bounded retries and verify `POST /tasks/<job>` via [Cloud Tasks OIDC](security-and-auth.md), keeping handlers idempotent on `X-CloudTasks-TaskName`, capping retry deadlines, and alerting on terminal failures. Use [Cloud Run Jobs](../../gcloud/references/cloud-run/GUIDE.md#batch-jobs--schedules) plus Cloud Scheduler for long-running migrations or batch runs.

## Object Storage I/O

- **Async blob and Arrow streaming**: Read and write GCS, S3, or R2 via `obstore` (0 runtime deps on `3.13+`, Rust wheel) under Workload Identity or ADC instead of buffering on container disks.
- **Bucket admin and signed URLs**: Add `google-cloud-storage` for V4 signed URLs or GCS lifecycle and IAM.

## Documentation

- [Alembic async cookbook](https://alembic.sqlalchemy.org/en/latest/cookbook.html)
- [SQLAlchemy naming conventions](https://docs.sqlalchemy.org/en/21/core/constraints.html#configuring-constraint-naming-conventions)
- [Psycopg 3](https://www.psycopg.org/psycopg3/docs/)
- [Procrastinate](https://procrastinate.readthedocs.io/)
- [obstore](https://developmentseed.org/obstore/latest/)
- [Cloud Storage Python](https://docs.cloud.google.com/python/docs/reference/storage/latest)
- [Cloud Tasks HTTP targets](https://docs.cloud.google.com/tasks/docs/creating-http-target-tasks)
