---
name: sql
description: "Query/export CSV, Parquet, JSON, SQLite, and PostgreSQL via DuckDB, sqlite3, and psql, plus SQL/dbt quality."
license: MIT
metadata:
  kind: connector
  author: Médéric HURIER (Fmind)
  source: github.com/fmind/dot/tree/main/skills/sql
  created: "2026-09-02"
  updated: "2026-11-28"
---

# SQL, DuckDB, SQLite & PostgreSQL

Use DuckDB for local analytics across CSV, Parquet, JSON, and attached SQLite files. Keep SQLite for embedded application state, and use [postgres](references/postgres.md) for live PostgreSQL/`pgvector` inspection via `psql`.

## Commands

```bash
duckdb -no-init -light-mode -batch -bail -json -c "SELECT count(*) AS n FROM 'events/*.json'"
duckdb -no-init -light-mode -batch -bail -no-agent -c "ATTACH 'app.sqlite' AS s (TYPE sqlite, READ_ONLY); SELECT count(*) FROM s.users"
sqlite3 -noinit -batch -bail -readonly -ifexists app.sqlite '.schema'
sqlite3 -noinit -batch -bail -noheader -list -readonly -ifexists app.sqlite 'PRAGMA integrity_check'
```

Keep these flags on every call. `-light-mode` skips DuckDB 2.0's 5s interactive/PTY OSC 11 probe. `-ifexists` prevents SQLite typos from creating empty DBs (`PRAGMA integrity_check` prints `ok`). `-safe` guards untrusted `.sql` files (in DuckDB it disables all filesystem access, so use it only on already-opened `.duckdb` files, not CSV/Parquet scans). DuckDB 2.0 agent mode auto-enables on non-TTY agent runs and truncates with a footer at 1,000 rows / 10 KB / 500 chars. Default duckbox output also truncates rows and wide `SUMMARIZE` columns even with `-no-agent`, so pass `-json` or `-csv` for full results (plus `-no-agent` when `DUCKDB_AGENT_MODE=1` is set to suppress the stderr notice).

## Workflow

1. **Inspect, bound, isolate**: `DESCRIBE`/`SUMMARIZE` (pin CSV types), `SET max_execution_time=<ms>`, mark `LIMIT` previews partial, and export Parquet (commit `.sql`, not `.duckdb`, and open with `-readonly`).
1. **Reconcile grain, nulls, bounds, & money**: check key uniqueness and pre/post-join counts (`1:N` fan-out), use `NOT EXISTS` over `NOT IN (nullable)`, `IS NOT DISTINCT FROM`, `NaN` vs `NULL`, UTC `[start, end)` (never `BETWEEN` on timestamps), `DECIMAL`/minor ints for money, and `NULLIF(denom, 0)`. Verify data contracts and dbt quality gates via [quality-and-dbt](references/quality-and-dbt.md).

## Gotchas

- **Live-written SQLite & CSV import**: query a `.backup` snapshot (plain `cp` misses WAL commits) or `sqlite3 -readonly`. The first `ATTACH ... (TYPE sqlite)` needs network for `sqlite`. SQLite `.import --csv` turns empty fields (`,,`) into `''` (TEXT) rather than `NULL` (where `'' > 10` is true), so normalize with `NULLIF(col, '')` or query CSVs in DuckDB.
- **DuckDB 2.0 changes**: storage defaults to `v2.0.0+` (use `-storage-version v1.5.6` / `STORAGE_VERSION 'v1.5.6'` for 1.x readers). Write lambdas as `lambda x: x + 1`, note that `//`/`%` by zero errors, and `~` is partial regex ([migration](https://duckdb.org/docs/stable/operations_manual/migration)).
- **Quote globs & cap spill**: quote `'events/*.parquet'`. Cap shared hosts via `SET memory_limit='256MB'`, `SET threads=1`, `SET temp_directory='...'`, and `SET max_temp_directory_size='...'`.

## Task guides

<!-- guides:start -->

- [postgres](references/postgres.md): Inspect PostgreSQL and pgvector safely via psql and Cloud SQL Auth Proxy: read-only timeouts, EXPLAIN plans, locks.
- [quality-and-dbt](references/quality-and-dbt.md): Lint and format SQL with sqruff or sqlfluff and enforce dbt v2/Core contracts and slim CI tests.
- [remote-storage](references/remote-storage.md): Remote object storage (S3, GCS, HTTP, Hugging Face) and extensions: install, load, and credential providers.

<!-- guides:end -->

## Official Skills

Upstream: `duckdb/duckdb-skills` (querying, formats, attached DBs, spatial, S3, docs) per [vendor-skill policy](../agent-harnesses/references/vendor-skills.md).

## Documentation

- [DuckDB CLI](https://duckdb.org/docs/stable/clients/cli/overview) · [agent mode](https://duckdb.org/docs/stable/clients/cli/agent_mode) · [SQLite CLI](https://sqlite.org/cli.html) · Releases: [DuckDB](https://github.com/duckdb/duckdb/releases) · [SQLite](https://sqlite.org/changes.html)
- Companions: [gcloud/bigquery](../gcloud/references/bigquery.md), [mlops/analytics](../mlops/references/analytics.md), [mlops/polars](../mlops/references/polars.md), [python/script](../python/references/script/GUIDE.md), [python/foundation](../python/references/foundation/GUIDE.md).
