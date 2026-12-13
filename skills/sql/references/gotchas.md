# DuckDB and SQLite Gotchas

Engine-specific edge cases and limits for [sql](../SKILL.md).

- **Live-written SQLite**: Query a `.backup` snapshot (plain `cp` misses WAL commits) or `sqlite3 -readonly`, noting that the first `ATTACH ... (TYPE sqlite)` needs network for the `sqlite` extension.
- **SQLite CSV empty fields**: `.import --csv` turns empty fields (`,,`) into `''` (TEXT) rather than `NULL` (where `'' > 10` is true), so normalize with `NULLIF(col, '')` or query CSVs in DuckDB.
- **DuckDB 2.0 changes**: Storage defaults to `v2.0.0+` (pass `-storage-version v1.5.6` or `STORAGE_VERSION 'v1.5.6'` for 1.x readers), lambdas use `lambda x: x + 1`, `//` and `%` by zero error, and `~` is partial regex ([migration](https://duckdb.org/docs/stable/operations_manual/migration)).
- **Quote globs and cap spill**: Quote `'events/*.parquet'`, and cap shared hosts with `SET memory_limit='256MB'`, `SET threads=1`, `SET temp_directory='...'`, and `SET max_temp_directory_size='...'`.
