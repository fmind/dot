---
name: performance
description: "Profile and benchmark Go code with testing.B Loop, benchstat, pprof (including goroutineleak), FlightRecorder, and oha."
---

# Go Performance & Profiling

Measure before optimizing, keeping benchmarks reproducible and checking allocation counts alongside wall time.

Shared benchmark discipline, `hyperfine`, `oha`, and Locust gotchas live in [engineering/performance](../../engineering/references/performance.md).

## Micro-Benchmarks (`testing.B` + `benchstat`)

- Use `for b.Loop()` (blocks dead-code elimination and excludes setup outside the loop) with `-benchmem`, comparing `-count=10` runs statistically via `benchstat`.

```bash
go test -run='^$' -bench=. -benchmem -count=10 ./... > old.txt
go test -run='^$' -bench=. -benchmem -count=10 ./... > new.txt
go run golang.org/x/perf/cmd/benchstat@<version> old.txt new.txt
```

## Profiling and Traces

- **Standard profiles**: Capture CPU (`-cpuprofile=cpu.prof`), heap (`-memprofile=mem.prof`), and leaked goroutines (`runtime/pprof.Lookup("goroutineleak")`).
- **Low-overhead incident traces**: Run `runtime/trace.NewFlightRecorder` in production to snapshot trailing traces when latency spikes or invariants trip.
- **Loopback only**: Bind `net/http/pprof` strictly to loopback or authenticated admin ports, never public ingress.
- **Container memory (`GOMEMLIMIT`)**: Set `GOMEMLIMIT` near ~80-85% of container limit (`420MiB` on `512Mi` Cloud Run) with container-aware `GOMAXPROCS`.

## Speed & Allocation Efficiency

- **Preallocate**: Size slices and maps upfront (`make([]T, 0, n)`), grow `strings.Builder`, and add `sync.Pool` only after `pprof -alloc_space` proves pressure.
- **Stream pipelines**: Use `MarshalWrite`/`UnmarshalRead`, `bufio`, `io.Copy`, and `iter.Seq` helpers (`strings.SplitSeq`) instead of buffering payloads.

```bash
go build -gcflags='-m' ./...
go tool pprof -top -cum mem.prof
```

## End-to-End Load & CLI Speed

```bash
hyperfine --warmup 3 './bin/<slug> --version'
oha -n 1000 -c 20 http://127.0.0.1:8080/health
```
