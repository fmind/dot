---
name: database-and-jobs
description: "Configure Go persistence and jobs: pgx/v5, sqlc, CGO-free modernc.org/sqlite, pressly/goose/v3, river, and Cloud Tasks."
---

# Go Database, Migrations & Jobs

Favor explicit SQL and pure-Go drivers (`CGO_ENABLED=0`) with permissive licenses over heavy ORMs or open-core tooling.

## Defaults

### PostgreSQL (`pgx/v5` + `sqlc`)

- **Driver and pool**: Use `github.com/jackc/pgx/v5/pgxpool` with explicit `MaxConns`, `MinConns`, `MaxConnLifetime`, and `HealthCheckPeriod`, failing startup on `pool.Ping(ctx)`.
- **Typed queries (`sqlc`)**: Pin `sqlc` per project (`mise use --pin sqlc`), author parameterized `.sql` queries, commit generated Go code, and verify `sqlc diff` in CI (never interpolate untrusted input into SQL).
- **Close rows and check errors**: Always `defer rows.Close()` and inspect `rows.Err()` (`sqlclosecheck` and `rowserrcheck` enforce closes and error checks).

### SQLite (pure Go, no CGO)

- **Default driver (`modernc.org/sqlite`)**: Compiles with `CGO_ENABLED=0` for static cross-compilation without C toolchains; use `ncruces/go-sqlite3` (`wazero` WASM sandbox) only when WASM memory isolation is desired.
- **SQLite production PRAGMAs**: Enable WAL mode (`PRAGMA journal_mode=WAL;`), foreign keys (`PRAGMA foreign_keys=ON;`), and a bounded busy timeout (`PRAGMA busy_timeout=5000;`), keeping write concurrency capped (`SetMaxOpenConns(1)`).

### Migrations and background jobs

- **Default migrations (`pressly/goose/v3`)**: MIT-licensed, supports `//go:embed migrations/*.sql`, and runs cleanly from a `migrate` subcommand inside your `urfave/cli/v3` binary.
- **Opt-in `atlas`**: Consider `ariga/atlas` only when declarative schema diffing and DDL policy linting justify its open-core commercial boundary.
- **Postgres job queue (`riverqueue/river`)**: Enqueue jobs inside the same Postgres transaction as domain writes (`InsertTx`) to avoid dual-write bugs and extra Redis infrastructure; use GCP Cloud Tasks for serverless HTTP push workloads.

## Documentation

- [pgx v5](https://pkg.go.dev/github.com/jackc/pgx/v5)
- [sqlc](https://docs.sqlc.dev/)
- [goose v3](https://pressly.github.io/goose/)
- [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite)
- [River](https://riverqueue.com/docs)
- Companion guides: [sql](../../sql/SKILL.md), [testing](testing/GUIDE.md), [security-and-auth](security-and-auth.md).
