---
name: concurrency
description: "Build safe Go concurrency with context propagation, errgroup, signal.NotifyContext drain, testing/synctest, and leak checks."
---

# Go Concurrency & Lifecycle

Bound every goroutine's lifetime, propagate cancellation down the call stack, and drain gracefully on shutdown signals.

## Patterns

### Lifecycle and cancellation

- **Context first**: Pass `ctx context.Context` as the first parameter to every I/O, RPC, database, or long-running function, and never store it in a struct.
- **Structured fan-out (`errgroup`)**: Use `errgroup.WithContext(ctx)` with `g.SetLimit(n)` to bound concurrency, cancel siblings on first error, and wait for every worker.
- **Plain `sync.WaitGroup`**: Use `wg.Go(func() { ... })` when no error is returned so zero goroutines outlive their owner.

### Backpressure and synchronization

- **CPU vs I/O sizing**: Size CPU-bound fan-out with `g.SetLimit(runtime.GOMAXPROCS(0))` (container-aware), and bound I/O pools explicitly to `8` to `32` workers.
- **Fixed worker pools**: Feed bounded channels (`make(chan Job, workers)`) to fixed `wg.Go` workers instead of spawning one goroutine per stream item.
- **Coalesce herds and hot atomics**: Deduplicate concurrent refreshes with `golang.org/x/sync/singleflight`, use typed `sync/atomic` values for hot counters or snapshots, and never hold a mutex across I/O.
- **Buffer carefully**: Use unbuffered channels or small bounded queues, and check `ctx.Done()` in every blocking `select`.

### Graceful shutdown and drains

- **Signal-aware entry points**: Wrap `main` with `ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)` and `defer stop()`.
- **HTTP drain**: On `<-ctx.Done()`, call `srv.Shutdown(shutdownCtx)` with a bounded timeout (for example 10 seconds), then close DB pools and flush telemetry.
- **Per-call timeouts**: Enforce deadlines with `context.WithTimeout` (always `defer cancel()`), and never fire-and-forget goroutines from handlers without a shutdown hook.

### Verification and leak prevention

- **Deterministic clocks (`testing/synctest`)**: Run timer, retry, and cancellation tests inside `synctest.Test` with `t.Context()` to avoid `time.Sleep` flakes.
- **Always run `-race`**: Run the full suite with race detection and shuffling on every PR and before delivery (`mise run test`).
- **Goroutine leak profile**: Inspect `runtime/pprof.Lookup("goroutineleak")` or `/debug/pprof/goroutineleak` to isolate leaked goroutines.

```bash
gotestsum --format pkgname --format-hide-empty-pkg -- -race -count=1 -shuffle=on ./...
```

## Documentation

- [testing/synctest](https://pkg.go.dev/testing/synctest)
- [golang.org/x/sync/errgroup](https://pkg.go.dev/golang.org/x/sync/errgroup)
- [Go Memory Model](https://go.dev/ref/mem)
- [engineering/performance](../../engineering/references/performance.md)
- [testing](testing/GUIDE.md)
- [performance](performance.md)
- [http-api](http-api/GUIDE.md)
