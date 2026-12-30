---
name: database-and-jobs
description: "Configure Go SQL, migrations, and background workers/jobs: pgx/v5, sqlc, sqlite, goose/v3, river, Cloud Tasks."
---

# Go Databases, Migrations & Background Workers

Favor explicit SQL, pure-Go drivers (`CGO_ENABLED=0`), and simple graceful-drain workers over heavy ORMs or complex brokers.

## Databases & Migrations

### PostgreSQL (`pgx/v5` + `sqlc`)

- **Driver and pool**: Use `jackc/pgx/v5/pgxpool` with explicit `MaxConns`, `MinConns`, `MaxConnLifetime`, and `HealthCheckPeriod`, failing startup on `pool.Ping(ctx)`.
- **Typed queries (`sqlc`)**: Pin `sqlc` per project, commit generated Go code, map `uuid` columns to stdlib `uuid.UUID` or `string`, and verify `sqlc diff` in CI.
- **Close rows and check errors**: Always `defer rows.Close()` and inspect `rows.Err()` after iteration.

### SQLite (pure Go, no CGO)

- **Default driver (`modernc.org/sqlite`)**: Register driver `"sqlite"` (not `"sqlite3"`) and keep `CGO_ENABLED=0` for static cross-compilation.
- **Production PRAGMAs**: Pass `_pragma=journal_mode(WAL)`, `foreign_keys(1)`, and `busy_timeout(5000)` in the DSN (not `db.Exec`), with `SetMaxOpenConns(1)`.
- **Embedded seed data**: Ship small read-only seed DBs via `//go:embed` and materialize on first run when needed.

### Migrations (`pressly/goose/v3`)

- Embed SQL migrations via `//go:embed migrations/*.sql` with `goose.NewProvider` (never global `goose.SetBaseFS`) and expose a `migrate` subcommand for Cloud Run Jobs.

## Background Workers, Cron & Cloud Run Jobs

- **Transactional queues**: Use `riverqueue/river` (`InsertTx`) when already on PostgreSQL for transactional jobs.
- **Serverless queues**: Use **GCP Cloud Tasks** or **Cloud Scheduler** for serverless HTTP push.
- **Worker and one-shot job starter**: Copy [worker/main.go.template](../templates/worker/main.go.template) for either a long-running polling/queue worker or a `--once` Cloud Run Job / cron binary.
- **Bounded concurrency**: Bound per-batch work with `errgroup.WithContext(ctx)` + `g.SetLimit(n)`.
- **Shutdown signals**: Listen for `SIGINT`/`SIGTERM` via `signal.NotifyContext` and stop claiming new jobs on shutdown.
- **In-flight drain**: Let in-flight work finish under a deadline (`riverClient.Stop(shutdownCtx)`).
- **Idempotent handlers**: Make every job handler idempotent using unique job keys or transactional state transitions.
- **Retry exit codes**: Exit non-zero on unhandled batch failures so Cloud Run Jobs / systemd retries trigger cleanly.
- **Migrations before rollout**: Run DB migrations as a one-shot Cloud Run Job (`--args=migrate`) before promoting new service traffic per [gcloud/cloud-run](../../gcloud/references/cloud-run/GUIDE.md).

```bash
go get golang.org/x/sync
```
