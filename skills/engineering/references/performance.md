---
name: performance
description: "Benchmark CLIs and HTTP with hyperfine, oha, and Locust, and apply concurrency, parallelism, streaming, and low-allocation principles."
---

# Performance, Concurrency & Benchmarking

Measure against a same-session baseline before optimizing, keep profiles private, and match the concurrency model to the actual bottleneck.

## Baseline Method and Benchmarks

### Baseline method

- **Authorized targets only**: Never load-test unowned targets or production without explicit approval, bounding rate, duration, and worker count.
- **Statistical discipline**: Run at least 3 warmups and 10 runs or 30 seconds of load, keeping changes only when gains beat variance with green tests and recording reverted attempts.
- **Separate cold starts**: Measure cold starts and steady-state latency separately on serverless platforms like Cloud Run.

```bash
hyperfine --warmup 3 --runs 10 'old-cmd' 'new-cmd'
oha --no-tui -z 30s -c 50 -q 100 --latency-correction --output-format json -o oha.json http://127.0.0.1:8080/health
```

### Tool quirks

- **hyperfine 2.x shell-less default**: Pass `-S` or `--shell=bash` for pipes, globs, or `$VAR`, and pass `--env NAME=value` instead of inline env prefixes.
- **oha exit codes and flags**: Inspect `statusCodeDistribution` in JSON because `4xx`, `5xx`, and unfollowed `3xx` still exit `0`, and pair `--latency-correction` with `-q`.
- **Locust business validation**: Validate responses via `catch_response=True` since `--exit-code-on-error` misses semantic failures.

## Concurrency, Parallelism, and Efficiency

- **Match model to bottleneck**: Use async tasks or goroutines for concurrent I/O waits, and true parallel workers sized to CPU cores for CPU-bound work.
- **Bound fan-out and queues**: Use fixed worker pools and bounded channels or queues with backpressure instead of spawning unbounded tasks per item.
- **Cancel and drain cleanly**: Propagate cancellation through every blocking call and drain in-flight work under a bounded deadline on `SIGTERM`.
- **Stream and reduce allocations**: Stream large JSON, HTTP, and file payloads instead of buffering whole bodies, preallocate known capacities, and avoid re-parsing inside hot loops.
- **Track memory alongside latency**: Measure heap allocations and RSS alongside wall time before adding caching or pooling complexity.

## Documentation

### Tool docs

- [hyperfine](https://github.com/sharkdp/hyperfine)
- [oha](https://github.com/hatoo/oha)
- [Locust](https://docs.locust.io/en/stable/running-without-web-ui.html)

### Companion guides

- [python/performance](../../python/references/performance.md)
- [python/async](../../python/references/async.md)
- [go/performance](../../go/references/performance.md)
- [go/concurrency](../../go/references/concurrency.md)
- [gcloud/cloud-run](../../gcloud/references/cloud-run/GUIDE.md)
