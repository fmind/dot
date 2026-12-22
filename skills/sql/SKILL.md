---
name: sql
description: "Query/export CSV, Parquet, JSON, SQLite, and PostgreSQL via DuckDB, sqlite3, and psql, plus SQL/dbt quality."
---

# SQL, DuckDB, SQLite & PostgreSQL

Use DuckDB for local analytics across CSV, Parquet, JSON, and attached SQLite files.

Keep SQLite for embedded application state, and use [postgres](references/postgres.md) for live PostgreSQL and pgvector inspection via `psql`.

## Workflow

### 1. Run non-interactive, bounded CLI calls

- Keep `-no-init -light-mode -batch -bail` on DuckDB (`-light-mode` skips DuckDB's 5s PTY OSC 11 probe).
- Keep `-noinit -batch -bail -readonly -ifexists` on SQLite so typos never create empty DBs.
- Pass `-json` or `-csv` for full DuckDB results because agent mode truncates non-TTY output (add `-no-agent` when `DUCKDB_AGENT_MODE=1`).
- Use `-safe` only on already-opened `.duckdb` files because it blocks all filesystem scans.

```bash
duckdb -no-init -light-mode -batch -bail -json -c "SELECT count(*) AS n FROM 'events/*.json'"
duckdb -no-init -light-mode -batch -bail -no-agent -c "ATTACH 'app.sqlite' AS s (TYPE sqlite, READ_ONLY); SELECT count(*) FROM s.users"
sqlite3 -noinit -batch -bail -readonly -ifexists app.sqlite '.schema'
sqlite3 -noinit -batch -bail -noheader -list -readonly -ifexists app.sqlite 'PRAGMA integrity_check'
```

### 2. Inspect, bound, and isolate

- Inspect schemas with `DESCRIBE` and `SUMMARIZE` while pinning CSV types explicitly.
- Bound runtime via `SET max_execution_time=<ms>`, mark `LIMIT` previews as partial, and export results as Parquet.
- Commit `.sql` scripts rather than `.duckdb` binaries, and open existing databases with `-readonly`.

### 3. Reconcile grain, nulls, time bounds, and money

- Verify key uniqueness and pre/post-join row counts to catch `1:N` fan-out.
- Prefer `NOT EXISTS` over `NOT IN (nullable)`, use `IS NOT DISTINCT FROM`, and distinguish `NaN` from `NULL`.
- Use UTC half-open `[start, end)` bounds (never `BETWEEN` on timestamps), `DECIMAL` or minor integers for money, and `NULLIF(denom, 0)` for division.
- Enforce SQL linting, data contracts, and dbt quality gates via [quality-and-dbt](references/quality-and-dbt.md).

## Gotchas

### SQLite

- **WAL snapshots**: Query `.backup` snapshots or `-readonly` because `cp` misses WAL frames.
- **CSV imports**: `.import --csv` maps empty fields to `''` (`'' > 10`), so normalize with `NULLIF(col, '')`.
- **DuckDB attach**: First `ATTACH ... (TYPE sqlite)` needs network access.

### DuckDB

- **Storage and syntax**: DuckDB 2.x uses `v2` storage by default (pass `-storage-version` for legacy `1.x` files), `lambda x: x + 1`, errors on `//` or `%` by zero, and treats `~` as partial regex.
- **Globs and spill**: Quote `'events/*.parquet'`, and cap shared hosts with `memory_limit='256MB'`, `threads=1`, `temp_directory`, and `max_temp_directory_size`.

## Task guides

<!-- guides:start -->

- [postgres](references/postgres.md): Inspect PostgreSQL and pgvector safely via psql and Cloud SQL Auth Proxy: read-only timeouts, EXPLAIN plans, locks.
- [quality-and-dbt](references/quality-and-dbt.md): Lint and format SQL with sqruff or sqlfluff and enforce dbt v2/Core contracts and slim CI tests.
- [remote-storage](references/remote-storage.md): Remote object storage (S3, GCS, HTTP, Hugging Face) and extensions: install, load, and credential providers.

<!-- guides:end -->

## Official Skills

- Upstream `duckdb/duckdb-skills` covers querying, formats, attached DBs, spatial, S3, and docs per [vendor-skill policy](../agent-harnesses/references/vendor-skills.md).

## Documentation

- [DuckDB CLI](https://duckdb.org/docs/stable/clients/cli/overview)
- [DuckDB migration](https://duckdb.org/docs/stable/operations_manual/migration)
- [DuckDB agent mode](https://duckdb.org/docs/stable/clients/cli/agent_mode)
- [DuckDB releases](https://github.com/duckdb/duckdb/releases)
- [SQLite CLI](https://sqlite.org/cli.html)
- [SQLite changelog](https://sqlite.org/changes.html)
- [gcloud/bigquery](../gcloud/references/bigquery.md)
- [mlops/analytics](../mlops/references/analytics.md)
- [mlops/polars](../mlops/references/polars.md)
- [python/script](../python/references/script/GUIDE.md)
- [python/foundation](../python/references/foundation/GUIDE.md)
