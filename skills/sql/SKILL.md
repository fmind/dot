---
name: sql
description: "Query/export CSV, Parquet, JSON, SQLite, and PostgreSQL via DuckDB, sqlite3, and psql, plus SQL/dbt quality."
---

# SQL, DuckDB, SQLite & PostgreSQL

Use DuckDB for local analytics, SQLite for embedded state, and [postgres](references/postgres.md) for live PostgreSQL via `psql`.

## Workflow

### 1. Run non-interactive, bounded CLI calls

- Pass `-no-init -light-mode -batch -bail` on DuckDB (`-light-mode` skips PTY probes, and `-json` or `-csv` emits full output).
- Pass `-no-agent` on DuckDB for non-interactive agent runs, noting `TYPE sqlite` auto-installs the `sqlite` extension on first use unless offline.
- Pass `-noinit -batch -bail -readonly -ifexists` on SQLite so typos never create empty DBs.

```bash
duckdb -no-init -light-mode -batch -bail -json -c "SELECT count(*) AS n FROM 'events/*.json'"
duckdb -no-init -light-mode -batch -bail -no-agent -c "ATTACH 'app.sqlite' AS s (TYPE sqlite, READ_ONLY); SELECT count(*) FROM s.users"
sqlite3 -noinit -batch -bail -readonly -ifexists app.sqlite '.schema'
```

### 2. Inspect, bound, and reconcile

- Inspect schemas with `DESCRIBE` and `SUMMARIZE`, bound runtime via `SET max_execution_time = <ms>`, and commit `.sql` scripts over DB binaries.
- Verify pre/post-join counts, use `NOT EXISTS` over `NOT IN (nullable)`, UTC half-open `[start, end)` bounds, `DECIMAL` for money, and `NULLIF(denom, 0)`.

## Gotchas

- **SQLite WAL and CSV**: Query `.backup` snapshots (not `cp`), and normalize `.import --csv` empty strings with `NULLIF(col, '')`.
- **DuckDB defaults**: Use `-storage-version` for older `1.x` files, quote globs, and cap shared hosts with `memory_limit='256MB'` and `threads=1`.
- **DuckDB `-safe`**: Blocks filesystem scans, so use it only on already-opened `.duckdb` files.

## Task guides

<!-- guides:start -->

- [postgres](references/postgres.md): Inspect PostgreSQL and pgvector safely via psql and Cloud SQL Auth Proxy: read-only timeouts, EXPLAIN plans, locks.
- [quality-and-dbt](references/quality-and-dbt.md): Lint and format SQL with sqruff or sqlfluff and enforce dbt v2/Core contracts and slim CI tests.
- [remote-storage](references/remote-storage.md): Remote object storage (S3, GCS, HTTP, Hugging Face) and extensions: install, load, and credential providers.

<!-- guides:end -->

## Documentation

- [DuckDB CLI](https://duckdb.org/docs/stable/clients/cli/overview)
- [SQLite CLI](https://sqlite.org/cli.html)
- [gcloud/bigquery](../gcloud/references/bigquery.md)
- [mlops/analytics](../mlops/references/analytics.md)
