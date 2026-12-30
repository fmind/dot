---
name: database-and-jobs
description: "Configure PostgreSQL pools, SQLite WAL concurrency, async Alembic migrations, jobs, and obstore."
---

# Databases, Migrations, Jobs & Object Storage

Durable persistence, schema migrations, background jobs, and object storage I/O for Python services.

[fastapi](fastapi.md) owns framework wiring, and [sql](../../sql/SKILL.md) owns CLI inspection.

## PostgreSQL & Async Alembic

- **Driver choice**: Use `psycopg[binary,pool]` directly for plain SQL or `sqlalchemy[postgresql-asyncpg]` for pure async ORM.
- **PgBouncer driver**: Use `sqlalchemy[asyncio,postgresql-psycopgbinary]` (`prepare_threshold=None`) behind PgBouncer transaction pooling.
- **Pool defaults**: Set `pool_pre_ping=True`, `pool_size=5`, `max_overflow=10`, and `pool_recycle=1800`.
- **Statement timeouts**: Set `statement_timeout=10000` (`server_settings` on `asyncpg`, `options` on `psycopg`).
- **Connection cap**: Keep `replicas * (pool_size + max_overflow)` under DB `max_connections`.
- **SQLAlchemy 2 hygiene**: Set `lazy="raise"` with explicit eager loading and `expire_on_commit=False` inside `async with session.begin():`.
- **Async Alembic**: Init via `uv run alembic init --template async alembic` and bind an explicit `naming_convention` on `MetaData`.
- **Migration rollout**: Rehearse upgrade + downgrade on a backup, and run migrations as a [Cloud Run Job](../../gcloud/references/cloud-run/GUIDE.md) before rollout.

## SQLite Concurrency

- Open short-lived ops with `contextlib.closing(sqlite3.connect(...))`.
- Set `PRAGMA busy_timeout = 5000;` before `PRAGMA journal_mode = WAL;` and `PRAGMA foreign_keys = ON;`.
- Serialize writers via `BEGIN IMMEDIATE` (or one writer lock with `asyncio.to_thread`).
- Concurrent `BEGIN DEFERRED` read-then-write hits `database is locked` even under WAL.

## Background Jobs & Object Storage

- **Postgres jobs**: Poll Postgres with `SELECT ... FOR UPDATE SKIP LOCKED`, draining under a bounded semaphore on `SIGTERM`.
- **Managed jobs**: Push HTTP jobs via **Cloud Tasks** (idempotent on `X-CloudTasks-TaskName`), or run batch jobs on **Cloud Run Jobs**.
- **Object storage**: Use `obstore` for async streaming blob/Arrow I/O under Workload Identity/ADC, reserving `google-cloud-storage` for signed URLs or bucket admin.
