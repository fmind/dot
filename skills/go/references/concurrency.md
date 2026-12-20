---
name: concurrency
description: "Build safe Go concurrency with context propagation, errgroup, signal.NotifyContext drain, testing/synctest, and leak checks."
---

# Go Concurrency & Lifecycle

Bound every goroutine's lifetime, propagate cancellation down the call stack, and drain gracefully on shutdown signals.

## Patterns

### Cancellation and bounded pools

- **Context first**: Pass `ctx context.Context` as the first parameter to every I/O, RPC, database, or long-running function, and never store a `context.Context` inside a struct.
- **Structured concurrency with `errgroup`**: Use `golang.org/x/sync/errgroup` (`g, ctx := errgroup.WithContext(ctx)`) with `g.SetLimit(n)` to bound parallel fan-out, cancel siblings on first error, and wait for every worker before returning.
- **CPU vs I/O parallelism**: Go 1.25+ makes `GOMAXPROCS` container/cgroup-aware automatically, so size CPU-bound fan-out with `g.SetLimit(runtime.GOMAXPROCS(0))` and bound network or disk I/O pools explicitly (typically `8` to `32`).
- **Fixed worker pools and backpressure**: For huge streams, feed bounded channels (`make(chan Job, workers)`) to fixed workers launched with `wg.Go(...)` instead of spawning one goroutine per item.
- **Coalesce herds and hot atomics**: Deduplicate concurrent cache or JWKS refreshes with `golang.org/x/sync/singleflight`, prefer typed `sync/atomic` (`atomic.Bool`, `atomic.Int64`, `atomic.Pointer[T]`) over mutexes for hot counters or config snapshots, and never hold a mutex across I/O.
- **Plain `sync.WaitGroup` when errors are absent**: Prefer Go 1.25+'s `wg.Go(func() { ... })` to launch and track goroutines before returning or closing shared resources so zero goroutines outlive their owner.
- **Buffer carefully**: Use unbuffered channels or small bounded queues; check `ctx.Done()` in every blocking `select` when upstream or downstream can cancel.

### Graceful shutdown and drains

- **Signal-aware entry points**: Wrap `main` with `ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)` and `defer stop()`.
- **HTTP drain**: On `<-ctx.Done()`, call `srv.Shutdown(shutdownCtx)` with a bounded timeout (e.g., 10 seconds), then close database pools and flush OpenTelemetry exporters.
- **Backpressure and timeouts**: Enforce per-call timeouts with `context.WithTimeout` (always `defer cancel()`), and never fire-and-forget goroutines from request handlers without a bounded shutdown hook.

### Verification and leak prevention

- **Deterministic tests with `testing/synctest`**: Run timer, retry, debounce, and cancellation logic inside `synctest.Test(t, func(t *testing.T) { ... })` using `t.Context()` so virtual time advances instantaneously with zero `time.Sleep` flakes.
- **Always run `-race`**: Execute `gotestsum --format pkgname -- -race -count=1 ./...` on every PR and locally before delivery.
- **Go 1.27 goroutine leak profile**: Inspect `runtime/pprof.Lookup("goroutineleak")` (or `/debug/pprof/goroutineleak`) to isolate leaked goroutines in long-running services.

```bash
gotestsum --format pkgname -- -race -count=1 ./...
```

## Documentation

- [testing/synctest](https://pkg.go.dev/testing/synctest)
- [golang.org/x/sync/errgroup](https://pkg.go.dev/golang.org/x/sync/errgroup)
- [Go Memory Model](https://go.dev/ref/mem)
- Companion guides: [engineering/performance](../../engineering/references/performance.md), [testing](testing/GUIDE.md), [performance](performance.md), [http-api](http-api/GUIDE.md).
