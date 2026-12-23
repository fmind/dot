---
name: database-and-jobs
description: "Configure Go persistence and jobs: pgx/v5, sqlc, CGO-free modernc.org/sqlite, opt-in duckdb-go/v2, pressly/goose/v3, river, and Cloud Tasks."
---

# Go Database, Migrations & Jobs

Favor explicit SQL and pure-Go drivers (`CGO_ENABLED=0`) with permissive licenses over heavy ORMs or open-core tooling.

## Defaults

### PostgreSQL (`pgx/v5` + `sqlc`)

- **Driver and pool**: Use `github.com/jackc/pgx/v5/pgxpool` with explicit `MaxConns`, `MinConns`, `MaxConnLifetime`, and `HealthCheckPeriod`, failing startup on `pool.Ping(ctx)`.
- **Typed queries (`sqlc`)**: Pin sqlc per project, author parameterized `.sql` queries, commit generated Go code, and verify `sqlc diff` in CI without interpolating untrusted input.
- **Close rows and check errors**: Always `defer rows.Close()` and inspect `rows.Err()`. When adding SQL persistence to a repo, enable `rowserrcheck`, `sqlclosecheck`, and `unqueryvet` in `.golangci.yml`.

### SQLite (pure Go, no CGO)

- **Default driver (`modernc.org/sqlite`)**: Compiles with `CGO_ENABLED=0` for static cross-compilation without C toolchains.
- **Production PRAGMAs**: Enable `PRAGMA journal_mode=WAL`, `PRAGMA foreign_keys=ON`, and `PRAGMA busy_timeout=5000`, keeping write concurrency capped with `SetMaxOpenConns(1)`.
- **Bundled seed data**: Ship a small pre-seeded SQLite file via `//go:embed` and materialize it to disk on first run when distributing read-only or initial data with the binary.

### DuckDB (embedded OLAP, CGO)

- **Driver (`github.com/duckdb/duckdb-go/v2`)**: Use only for embedded columnar analytics or SQL over Parquet. Legacy `marcboeker/go-duckdb` is archived.
- **Build caveat**: Requires `CGO_ENABLED=1` and a C/C++ toolchain. Default builds statically link DuckDB but still dynamically link system glibc on Linux, so build in a matching runtime environment.
- **Pure-Go escape hatch**: Keep `CGO_ENABLED=0` cross-builds with `github.com/parquet-go/parquet-go` for Parquet read/write or by shelling out to the `duckdb` CLI ([sql](../../sql/SKILL.md)) when an in-process SQL engine is not required.

### Migrations and background jobs

- **Default migrations (`pressly/goose/v3`)**: MIT-licensed, supports `//go:embed migrations/*.sql`, and runs cleanly from a `migrate` subcommand inside `urfave/cli/v3`.
- **Opt-in Atlas**: Consider `ariga/atlas` only when declarative schema diffing and DDL policy linting justify its open-core commercial boundary.
- **Postgres job queue (`riverqueue/river`)**: Enqueue jobs inside domain transactions with `InsertTx` to avoid dual-write bugs and extra Redis infrastructure.
- **Serverless push option**: Use GCP Cloud Tasks for serverless HTTP push workloads.

## Documentation

- [pgx v5](https://pkg.go.dev/github.com/jackc/pgx/v5)
- [sqlc](https://docs.sqlc.dev/)
- [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite)
- [parquet-go](https://pkg.go.dev/github.com/parquet-go/parquet-go)
