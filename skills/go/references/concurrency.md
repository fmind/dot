---
name: concurrency
description: "Build safe Go concurrency with context propagation, errgroup, signal.NotifyContext drain, testing/synctest, and leak checks."
---

# Go Concurrency & Lifecycle

Bound every goroutine's lifetime, propagate cancellation down the call stack, and drain gracefully on shutdown signals.

## Patterns

### Lifecycle and cancellation

- **Context first**: Pass `ctx context.Context` as the first parameter to I/O, RPC, database, or long-running functions, never storing it in a struct.
- **Structured fan-out (`errgroup`)**: Use `errgroup.WithContext(ctx)` with `g.SetLimit(n)` to bound concurrency, cancel siblings on first error, and wait for workers.
- **Plain `sync.WaitGroup`**: Use `wg.Go(func() { ... })` when no error is returned so zero goroutines outlive their owner.

### Backpressure and synchronization

- **CPU vs I/O sizing**: Size CPU-bound fan-out with `g.SetLimit(runtime.GOMAXPROCS(0))` (container-aware), and bound I/O pools explicitly to `8` to `32` workers.
- **Fixed worker pools**: Feed bounded channels (`make(chan Job, workers)`) to fixed `wg.Go` workers instead of spawning one goroutine per item.
- **Coalesce herds and hot atomics**: Deduplicate refreshes with `x/sync/singleflight`, use typed `sync/atomic` values for counters, and never hold a mutex across I/O.
- **Buffer carefully**: Use unbuffered channels or small bounded queues, and check `ctx.Done()` in every blocking `select`.

### Graceful shutdown and drains

- **Signal-aware entry points**: Wrap server `main` with `signal.NotifyContext(..., os.Interrupt, syscall.SIGTERM)` and `defer stop()` (use [cli](cli/GUIDE.md) for `130`/`143`).
- **Bounded drain**: On `<-ctx.Done()`, drain HTTP (`srv.Shutdown`), close DB pools, and flush telemetry under a bounded timeout per [http-api](http-api/GUIDE.md#server-gotchas).
- **Per-call timeouts**: Enforce deadlines with `context.WithTimeout` (always `defer cancel()`), avoiding fire-and-forget goroutines from handlers.

### Verification and leak prevention

- **Deterministic clocks (`testing/synctest`)**: Run timer, retry, and cancellation tests inside `synctest.Test` with `t.Context()` instead of `time.Sleep`.
- **Race and leak checks**: Run `-race -shuffle=on` before delivery and inspect `runtime/pprof.Lookup("goroutineleak")` when debugging hangs.

```bash
gotestsum --format pkgname --format-hide-empty-pkg -- -race -count=1 -shuffle=on ./...
```
