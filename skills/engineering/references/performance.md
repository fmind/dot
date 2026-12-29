---
name: performance
description: "Benchmark CLIs and HTTP with hyperfine, oha, and Locust, and apply concurrency, parallelism, streaming, and low-allocation principles."
---

# Performance, Concurrency & Benchmarking

Measure against a same-session baseline before optimizing, keep profiles private, and match concurrency to the real bottleneck.

## Baseline Method and Benchmarks

- **Authorized targets only**: Never load-test unowned targets or production without explicit approval, bounding rate, duration, and workers.
- **Statistical discipline**: Run at least 3 warmups and 10 runs or 30 seconds of load, keeping changes only when gains beat variance with green tests.
- **Separate cold starts**: Measure cold starts and steady-state latency separately on serverless platforms such as Cloud Run.

```bash
hyperfine --warmup 3 --runs 10 'old-cmd' 'new-cmd'
oha --no-tui -z 30s -c 50 -q 100 --latency-correction --output-format json -o oha.json http://127.0.0.1:8080/health
```

### Tool quirks

- **hyperfine shell-less default**: Pass `-S` or `--shell=bash` for pipes, globs, or `$VAR`, and use `--env NAME=value` instead of inline env prefixes.
- **oha exit codes**: Inspect `statusCodeDistribution` in JSON because `4xx`, `5xx`, and `3xx` still exit `0`, pairing `--latency-correction` with `-q`.
- **Locust business validation**: Validate payloads via `catch_response=True` since `--exit-code-on-error` misses semantic failures.

## Concurrency and Efficiency

- **Match model to bottleneck**: Use async tasks or goroutines for I/O waits, and parallel workers sized to CPU cores for CPU-bound work.
- **Bound fan-out and queues**: Use fixed pools and bounded queues with backpressure, propagating cancellation and draining under a deadline on `SIGTERM`.
- **Stream and check memory**: Stream large payloads instead of buffering whole bodies, preallocate known capacities, and track heap allocations alongside wall time.
