---
name: database-and-jobs
description: "Configure Go persistence and jobs: pgx/v5, sqlc, CGO-free modernc.org/sqlite, opt-in duckdb-go/v2, pressly/goose/v3, river, and Cloud Tasks."
---

# Go Database, Migrations & Jobs

Favor explicit SQL and pure-Go drivers (`CGO_ENABLED=0`) with permissive licenses over heavy ORMs or open-core tooling.

## Defaults

### PostgreSQL (`pgx/v5` + `sqlc`)

- **Driver and pool**: Use `jackc/pgx/v5/pgxpool` with explicit `MaxConns`, `MinConns`, `MaxConnLifetime`, and `HealthCheckPeriod`, failing startup on `pool.Ping(ctx)`.
- **Typed queries (`sqlc`)**: Pin `sqlc` per project, commit generated Go code, and verify `sqlc diff` in CI using parameterized `.sql` queries only.
- **Close rows and check errors**: Always `defer rows.Close()` and inspect `rows.Err()` after iteration.

### SQLite (pure Go, no CGO)

- **Default driver (`modernc.org/sqlite`)**: Compiles with `CGO_ENABLED=0` for static cross-compilation without C toolchains.
- **Production PRAGMAs**: Enable `PRAGMA journal_mode=WAL`, `PRAGMA foreign_keys=ON`, and `PRAGMA busy_timeout=5000`, capping writes with `SetMaxOpenConns(1)`.
- **Bundled seed data**: Ship a small pre-seeded SQLite file via `//go:embed` and materialize it to disk on first run when distributing initial data.

### DuckDB (embedded OLAP, CGO)

- **Driver (`github.com/duckdb/duckdb-go/v2`)**: Use only for embedded columnar analytics or SQL over Parquet (legacy `marcboeker/go-duckdb` is archived).
- **Build caveat**: Requires `CGO_ENABLED=1` and a C/C++ toolchain, dynamically linking system glibc on Linux, so build in a matching runtime environment.
- **Pure-Go escape hatch**: Keep `CGO_ENABLED=0` cross-builds using `github.com/parquet-go/parquet-go` or the `duckdb` CLI ([sql](../../sql/SKILL.md)) when in-process SQL is unneeded.

### Migrations and background jobs

- **Default migrations (`pressly/goose/v3`)**: MIT-licensed, supports `//go:embed migrations/*.sql`, and runs cleanly from a `migrate` subcommand inside `urfave/cli/v3`.
- **Opt-in Atlas**: Consider `ariga/atlas` only when declarative schema diffing and DDL policy linting justify its open-core boundary.
- **Postgres job queue (`riverqueue/river`)**: Enqueue jobs inside domain transactions with `InsertTx` to avoid dual-write bugs and extra Redis infrastructure.
- **Serverless push option**: Use GCP Cloud Tasks for serverless HTTP push workloads.
