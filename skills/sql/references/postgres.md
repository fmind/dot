---
name: postgres
description: "Inspect PostgreSQL and pgvector safely via psql and Cloud SQL Auth Proxy: read-only timeouts, EXPLAIN plans, locks."
---

# PostgreSQL CLI (`psql`) & Live Diagnostics

Inspect PostgreSQL and `pgvector` via `psql` without blocking traffic, hanging on pagers, or leaking credentials.

App pools, SQLAlchemy, and Alembic live in [python/database-and-jobs](../../python/references/database-and-jobs.md).

Go drivers live in [go/database-and-jobs](../../go/references/database-and-jobs.md), and vector schema design lives in [rag-and-vectors](../../agent-frameworks/references/rag-and-vectors.md).

## Safe read-only invocation

- Pin `-X` (skips `~/.psqlrc`), `-v ON_ERROR_STOP=1 --pset=pager=off`, and `PGOPTIONS` read-only plus `10s` statement and `2s` lock timeouts.
- PgBouncer transaction pooling rejects startup `PGOPTIONS`, so run `SET LOCAL statement_timeout` inside the transaction instead.
- Never pass `PGPASSWORD` or URL passwords on argv, preferring IAM auth or `0600` `~/.pgpass` per [authentication](../../workstation/references/authentication.md#scoped-credentials).

```bash
# optional Cloud SQL IAM proxy on loopback:
cloud-sql-proxy --auto-iam-authn <instance-connection-name>
PGOPTIONS='-c default_transaction_read_only=on -c statement_timeout=10000 -c lock_timeout=2000' \
  psql -X -v ON_ERROR_STOP=1 --pset=pager=off --csv \
  -c "SELECT current_database(), current_user, pg_is_in_recovery();"
```

## Workflow

### 1. Verify target and plans

- Confirm `current_database()`, `current_user`, and `pg_is_in_recovery()`, routing heavy scans and `EXPLAIN` probes to a read replica when available.
- Wrap `SELECT` `EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON)` in `BEGIN READ ONLY` and `ROLLBACK`, checking sequential scans, row skew, and disk spills.
- Use plain `EXPLAIN` for production DML, running DML `EXPLAIN ANALYZE` inside `BEGIN ... ROLLBACK` only on staging.

### 2. Inspect sessions, locks, bloat, and `pgvector`

- Query `pg_stat_activity` (`state <> 'idle'`) joined with `pg_blocking_pids(pid)` and `pg_locks` to spot active blockers.
- Check `pg_total_relation_size`, `pg_stat_user_tables` (`seq_scan`, `idx_scan`, `n_dead_tup`), and `pg_stat_user_indexes`.
- Verify `pgvector` index type (`hnsw` vs `ivfflat`), operator class (`vector_cosine_ops` with `<=>`, `vector_l2_ops` with `<->`), and filtered plans.

```sql
BEGIN READ ONLY;
SET LOCAL hnsw.iterative_scan = strict_order;
SET LOCAL hnsw.max_scan_tuples = 20000;
SELECT id FROM items WHERE category = 'docs' ORDER BY embedding <=> '[0.1,0.2,...]'::vector LIMIT 10;
ROLLBACK;
```

## Boundaries & gotchas

- **No ad-hoc production DDL or edits**: Gate schema changes and backfills through versioned migrations (Alembic, `goose`, or `atlas`).
- **Keep diagnostic transactions short**: `idle in transaction` sessions block `VACUUM` and `CREATE INDEX CONCURRENTLY`, and avoid `LOCK TABLE`.
