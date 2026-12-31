---
name: sql
description: "Query/export CSV, Parquet, JSON, SQLite, and PostgreSQL via DuckDB, sqlite3, and psql, plus SQL/dbt quality."
---

# SQL, DuckDB, SQLite & PostgreSQL

Use DuckDB for local analytics (and read-only SQLite inspection when `sqlite3` is absent), `sqlite3` where installed, and [postgres](references/postgres.md) for live PostgreSQL via `psql`.

## Workflow

### 1. Run non-interactive, bounded CLI calls

- Pass `-no-init -batch -bail` on DuckDB (add `-light-mode` on DuckDB 2.x to skip PTY probes, and pass `-json` or `-csv` for full structured output).
- Pass `-noinit -batch -bail -readonly` on `sqlite3` so typos never create empty DBs (use URI `file:<path>?mode=ro` when `-readonly` is unavailable, and reserve `-ifexists` for read-write calls on SQLite `>= 3.51`).

```bash
duckdb -no-init -batch -bail -json -c "SELECT count(*) AS n FROM 'events/*.json'"
duckdb -no-init -batch -bail -json -c "ATTACH 'app.sqlite' AS s (TYPE sqlite, READ_ONLY); SELECT count(*) FROM s.users"
sqlite3 -noinit -batch -bail -readonly app.sqlite '.schema'
```

### 2. Inspect, bound, and reconcile

- Inspect schemas with `DESCRIBE` and `SUMMARIZE`, bound runtime via `SET max_execution_time = <ms>` (DuckDB 2.x), and commit `.sql` scripts over DB binaries.
- Check pre/post-join counts, use `NOT EXISTS` over `NOT IN (nullable)`, UTC `[start, end)` bounds, `DECIMAL` for money, and `NULLIF(denom, 0)`.

## Gotchas

- **SQLite WAL and CSV**: Query `.backup` snapshots (not `cp`), and normalize `.import --csv` empty strings with `NULLIF(col, '')`.
- **DuckDB defaults**: `TYPE sqlite` auto-installs the `sqlite` extension on first use unless offline.
- Quote globs, and cap shared hosts with `memory_limit='256MB'` and `threads=1`.
- **DuckDB `-safe`**: Blocks filesystem scans, so use it only on already-opened `.duckdb` files.

## Task guides

<!-- guides:start -->

- [postgres](references/postgres.md): Inspect PostgreSQL and pgvector safely via psql and Cloud SQL Auth Proxy: read-only timeouts, EXPLAIN plans, locks.
- [quality-and-dbt](references/quality-and-dbt.md): Lint and format SQL with sqruff or sqlfluff and enforce dbt contracts and slim CI tests.
- [remote-storage](references/remote-storage.md): Configure remote object storage (S3, GCS, HTTP, Hugging Face) and extensions: install, load, and credentials.

<!-- guides:end -->

## Documentation

- [gcloud/bigquery](../gcloud/references/bigquery.md)
- [mlops/analytics](../mlops/references/analytics.md)
