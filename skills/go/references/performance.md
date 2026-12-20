---
name: performance
description: "Profile and benchmark Go code with testing.B Loop, benchstat, pprof (including goroutineleak), FlightRecorder, and oha."
---

# Go Performance & Profiling

Measure before optimizing, keeping benchmarks reproducible and checking allocation counts alongside wall time.

Shared benchmark discipline, `hyperfine`, `oha`, and `locust` gotchas live in [engineering/performance](../../engineering/references/performance.md).

## Micro-Benchmarks (`testing.B` + `benchstat`)

- Use Go's `for b.Loop()` idiom (prevents dead-code elimination and excludes setup outside the loop) and run `-benchmem` to track heap allocations per op.
- Compare before and after runs statistically with `benchstat` (`-count=10`) instead of eyeballing a single run.

```bash
go test -run='^$' -bench=. -benchmem -count=10 ./... > old.txt
# after change:
go test -run='^$' -bench=. -benchmem -count=10 ./... > new.txt
go run golang.org/x/perf/cmd/benchstat@latest old.txt new.txt
```

## Profiling and Traces

- **Standard profiles**: Capture CPU (`-cpuprofile=cpu.prof`), heap (`-memprofile=mem.prof`), and Go 1.27 leaked goroutines (`runtime/pprof.Lookup("goroutineleak")`).
- **Low-overhead incident traces**: Run `runtime/trace.NewFlightRecorder` in production services to snapshot the trailing execution trace only when latency spikes or invariants trip.
- **Keep `/debug/pprof` off public listeners**: Bind `net/http/pprof` strictly to loopback or behind authenticated admin ports, never on public ingress.

## Go 1.27 Speed & Allocation Efficiency

- **Preallocate and avoid churn**: Size slices and maps upfront (`make([]T, 0, n)`), build strings with `strings.Builder` and `Grow`, and add `sync.Pool` only when `pprof -alloc_space` proves GC pressure.
- **Stream instead of buffering**: Use `encoding/json/v2` `MarshalWrite`/`UnmarshalRead`, `bufio`, `io.Copy`, and `iter.Seq` helpers (`strings.SplitSeq`) for low-allocation pipelines.
- **Inspect escapes and alloc profiles**: Check heap escapes with `go build -gcflags='-m'` and compare `alloc_space` or `alloc_objects` against `inuse_space` in `go tool pprof -top -cum` alongside `goroutineleak` and `FlightRecorder`.

## End-to-End Load & CLI Speed

- Benchmark compiled CLI binaries with `hyperfine` and HTTP services with `oha` (comparing latency percentiles and memory under realistic payload sizes).

```bash
# CLI startup and execution:
hyperfine --warmup 3 './bin/<slug> --version'
# loopback HTTP load check:
oha -n 1000 -c 20 http://127.0.0.1:8080/health
```

## Documentation

- [Go diagnostics](https://go.dev/doc/diagnostics)
- [benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat)
- [runtime/trace.FlightRecorder](https://pkg.go.dev/runtime/trace#FlightRecorder)
- Companion guides: [engineering/performance](../../engineering/references/performance.md), [concurrency](concurrency.md), [observability](observability.md), [testing](testing/GUIDE.md).
