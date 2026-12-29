---
name: postgres
description: "Inspect PostgreSQL and pgvector safely via psql and Cloud SQL Auth Proxy: read-only timeouts, EXPLAIN plans, locks."
---

# PostgreSQL CLI (`psql`) & Live Diagnostics

Inspect PostgreSQL and `pgvector` instances safely via `psql` without blocking traffic, hanging on pagers, or leaking credentials.

Application pools, SQLAlchemy, and Alembic migrations live in [python/database](../../python/references/database.md), Go drivers in [go/database-and-jobs](../../go/references/database-and-jobs.md), and vector schema design in [rag-and-vectors](../../agent-frameworks/references/rag-and-vectors.md).

## Safe Read-Only Invocation

- Pin `-X` (skips `~/.psqlrc`), `-v ON_ERROR_STOP=1 --pset=pager=off`, and `PGOPTIONS` read-only plus statement (10s) and lock (2s) timeouts on every ad-hoc call.
- PgBouncer transaction pooling rejects startup `PGOPTIONS`, so issue `SET LOCAL statement_timeout` inside the transaction instead.
- Never pass passwords via `PGPASSWORD` or `postgresql://user:pass@...` on argv or history, preferring IAM auth or a `0600` `~/.pgpass` per [authentication](../../dot-cli/references/authentication.md#scoped-credentials).

```bash
# optional Cloud SQL IAM proxy on loopback:
cloud-sql-proxy --auto-iam-authn <instance-connection-name>
PGOPTIONS='-c default_transaction_read_only=on -c statement_timeout=10000 -c lock_timeout=2000' \
  psql -X -v ON_ERROR_STOP=1 --pset=pager=off --csv \
  -c "SELECT current_database(), current_user, pg_is_in_recovery();"
```

## Workflow

### 1. Verify target and replica role

- Confirm `current_database()`, `current_user`, and `pg_is_in_recovery()` before running scans.
- Route heavy reads and `EXPLAIN` probes to a read replica when available.

### 2. Inspect query plans safely

- Wrap `SELECT` `EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON)` in `BEGIN READ ONLY` and `ROLLBACK`.
- Use plain `EXPLAIN` (without `ANALYZE`) for production DML, and run DML `EXPLAIN ANALYZE` inside `BEGIN ... ROLLBACK` only on staging.
- Watch for sequential scans on large tables, row-estimate skew, high shared buffer reads, or disk temp spills.

### 3. Check active sessions, locks, bloat, and `pgvector` indexes

- Inspect active and blocked queries via `pg_stat_activity` (`state <> 'idle'`) joined with `pg_blocking_pids(pid)` and `pg_locks`.
- Check relation size and scan ratios via `pg_total_relation_size`, `pg_stat_user_tables` (`seq_scan`, `idx_scan`, `n_dead_tup`), and `pg_stat_user_indexes`.
- Verify `pgvector` index type (`hnsw` vs `ivfflat`), matching operator class (`vector_cosine_ops` with `<=>`, `vector_l2_ops` with `<->`), and filtered query plans.

```sql
BEGIN READ ONLY;
SET LOCAL hnsw.iterative_scan = strict_order;
SET LOCAL hnsw.max_scan_tuples = 20000;
SELECT id FROM items WHERE category = 'docs' ORDER BY embedding <=> '[0.1,0.2,...]'::vector LIMIT 10;
ROLLBACK;
```

## Boundaries & Gotchas

- **No ad-hoc production DDL or data edits**: Schema changes and backfills require explicit authorization and versioned migrations (Alembic, `goose`, or `atlas`).
- **Beware `LOCK TABLE` and long idle transactions**: `idle in transaction` sessions block `VACUUM` and `CREATE INDEX CONCURRENTLY`, so keep diagnostic transactions short.
- **Verify plans and locks**: Check `EXPLAIN (ANALYZE, BUFFERS)` and lock or statement timeouts before running migrations.

## Documentation

- [PostgreSQL psql reference](https://www.postgresql.org/docs/current/app-psql.html)
- [Using EXPLAIN](https://www.postgresql.org/docs/current/using-explain.html)
- [Cloud SQL Auth Proxy](https://docs.cloud.google.com/sql/docs/postgres/sql-proxy)
- [pgvector](https://github.com/pgvector/pgvector)
