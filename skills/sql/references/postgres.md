---
name: postgres
description: "Inspect PostgreSQL and pgvector safely via psql and Cloud SQL Auth Proxy: read-only timeouts, EXPLAIN plans, locks."
---

# PostgreSQL CLI (`psql`) & Live Diagnostics

Inspect PostgreSQL and `pgvector` instances safely via `psql` without blocking production traffic, hanging on pagers, or leaking credentials. Application pools, SQLAlchemy, and Alembic migrations live in [python/database-and-jobs](../../python/references/database-and-jobs.md), and vector schema design lives in [rag-and-vectors](../../agent-frameworks/references/rag-and-vectors.md).

## Safe Read-Only Invocation

- Pin `-X` (skips `~/.psqlrc`), `-v ON_ERROR_STOP=1 --pset=pager=off` (exits non-zero on first error without pager hangs), and `PGOPTIONS` read-only plus statement (`10s`) and lock (`2s`) timeouts on every ad-hoc diagnostic call.
- Never pass passwords via `PGPASSWORD` or `postgresql://user:pass@...` on argv or shell history, preferring IAM auth (`cloud-sql-proxy --auto-iam-authn` on `127.0.0.1`) or a `0600` `PGPASSFILE` (`~/.pgpass`) over `PGPASSWORD` env even under `with-secret` ([authentication](../../dot-cli/references/authentication.md)).

```bash
PGOPTIONS='-c default_transaction_read_only=on -c statement_timeout=10000 -c lock_timeout=2000' \
  psql -X -v ON_ERROR_STOP=1 --pset=pager=off --csv \
  -c "SELECT current_database(), current_user, pg_is_in_recovery();"
```

## Workflow

### 1. Verify target and replica role

- Confirm `current_database()`, `current_user`, and `pg_is_in_recovery()` before running scans, routing heavy reads and `EXPLAIN` probes to a read replica when available.

### 2. Inspect query plans safely

- Wrap `EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON)` in `BEGIN READ ONLY; ... ROLLBACK;` (never run `EXPLAIN ANALYZE` on mutating DML outside a rolled-back transaction).
- Watch for sequential scans on large tables, row-estimate skew, high shared buffer reads, or disk temp spills.

### 3. Check active sessions, locks, bloat, and `pgvector` indexes

- Inspect active and blocked queries via `pg_stat_activity` (`state <> 'idle'`) joined with `pg_blocking_pids(pid)` and `pg_locks`.
- Inspect table and index footprint and scan ratios via `pg_total_relation_size`, `pg_stat_user_tables` (`seq_scan` vs `idx_scan`, `n_dead_tup`), and unused indexes in `pg_stat_user_indexes`.
- Verify `pgvector` index type (`hnsw` vs `ivfflat`), matching operator class (`vector_cosine_ops` with `<=>`, `vector_l2_ops` with `<->`), and filtered query plans (wrap `BEGIN READ ONLY; SET LOCAL hnsw.iterative_scan = strict_order; ... ROLLBACK;` in a transaction block with `hnsw.max_scan_tuples` as a scan guardrail when metadata filters drop recall).

## Boundaries & Gotchas

- **No ad-hoc production DDL or data edits**: Schema changes (`CREATE INDEX CONCURRENTLY`, expand-contract column drops) and backfills require explicit authorization and belong in versioned Alembic migrations, not one-off `psql` commands.
- **Beware `LOCK TABLE` and long idle transactions**: `idle in transaction` sessions block `VACUUM` and `CREATE INDEX CONCURRENTLY`, so keep diagnostic transactions short.
- **Verify plans and locks**: Run `EXPLAIN (ANALYZE, BUFFERS)` on non-trivial queries and verify lock and statement timeouts before running migrations.

## Documentation

- [PostgreSQL psql reference](https://www.postgresql.org/docs/current/app-psql.html)
- [Using EXPLAIN](https://www.postgresql.org/docs/current/using-explain.html)
- [Cloud SQL Auth Proxy](https://docs.cloud.google.com/sql/docs/postgres/sql-proxy)
- [pgvector](https://github.com/pgvector/pgvector)
- Companion skills: [quality-and-dbt](quality-and-dbt.md), [python/database-and-jobs](../../python/references/database-and-jobs.md), [rag-and-vectors](../../agent-frameworks/references/rag-and-vectors.md), [gcloud](../../gcloud/SKILL.md).
