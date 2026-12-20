---
name: performance
description: "Profile Python CPU/memory and benchmark CLIs/HTTP with hyperfine, oha, Locust, and 3.15 sampling."
---

# Performance

Measure against a same-session baseline first (`hyperfine` for CLIs, `oha` for single endpoints, `locust` for multi-user flows), then profile hot paths.

## Benchmarks

- **Tool pins and authority**: Pin `hyperfine` and `oha` per project (`mise use --pin hyperfine oha`, [mise](../../mise/SKILL.md)) and `locust` via `UV_MALWARE_CHECK=1 uv add --preview-features malware-check --dev locust`. Never load-test unowned targets or production without explicit approval (bound rate, duration, and worker count).
- **Method**: Run >= 3 warmups and >= 10 runs (or >= 30s load), keeping changes only when gains beat variance with green tests and recording reverted attempts.

```bash
hyperfine --warmup 3 --runs 10 'old-cmd' 'new-cmd'
hyperfine --warmup 3 --prepare 'uv sync --locked' --export-markdown bench.md --export-json bench.json 'uv run --locked pytest -q'
oha --no-tui -z 30s -c 50 -q 100 --latency-correction --output-format json -o oha.json http://localhost:8080/health
uv run locust -f locustfile.py --headless --host http://127.0.0.1:8000 --users 2 --spawn-rate 1 --run-time 10s --stop-timeout 5 --csv smoke --exit-code-on-error 1
```

## Benchmark Gotchas

- **`hyperfine 2.x`**: Runs shell-less by default, so pass `-S` / `--shell=bash` for pipes, `&&`, globs, or `$VAR`, and `--env 'NAME=value'` instead of inline `NAME=value` prefixes (schema v2 JSON is incompatible with `1.x`).
- **`oha`**: Counts `4xx`, `5xx`, and unfollowed `3xx` (`--redirect 0` default since `1.15`) as HTTP responses and exits `0`, so inspect `statusCodeDistribution` in JSON, noting `--latency-correction` requires `-q`.
- **`locust` and Cloud Run**: `--exit-code-on-error` checks errors rather than latency SLOs (validate business responses via `catch_response=True`), and separate Cloud Run cold starts from steady state with known `--min-instances` ([cloud-run](../../gcloud/references/cloud-run/GUIDE.md)).

## Python Profiling

Keep captures private (contain paths and data) and open only trusted profile files:

- **Time (Python `3.15+` default)**: Use stdlib `uv run python -m profiling.sampling run --flamegraph -o profile.html workload.py` (`--mode cpu`, `-a`, `--async-aware`, `--subprocesses`, `--diff-flamegraph base.bin`, noting `--mode` cannot combine with `--async-aware`).
- **Time (`< 3.15` or call-tree view)**: Run `UV_MALWARE_CHECK=1 uv run --preview-features malware-check --with pyinstrument pyinstrument -r html -o profile.html workload.py` (0 transitive deps, wall time plus waits).
- **Memory**: Run `UV_MALWARE_CHECK=1 uv run --preview-features malware-check --with memray memray run -o capture.bin workload.py` (`--native` for C or Rust extensions) followed by `memray stats` or `memray flamegraph --confidential-files=all -o memory.html capture.bin` (untracked RSS points to native buffers, `mmap`, or child processes).
- **Ptrace-restricted hosts**: When Linux Yama `ptrace_scope >= 1` blocks PID attach (`py-spy`, `profiling.sampling attach`, `pdb -p`, `sys.remote_exec`), spawn as parent at scope 1 (`UV_MALWARE_CHECK=1 uv run --preview-features malware-check --with py-spy py-spy record -o profile.svg --subprocesses -- python workload.py`), and pre-arm `faulthandler.register(signal.SIGUSR1)` on scope 2/3 or macOS.
- **Headless local inspection**: Inspect failing locals via `uv run --locked pytest -x -l --lf <path>` or `uv run python -m pdb -c continue -c 'p <expr>' -c quit script.py < /dev/null` (note `pdb` exits `0` even after an exception).

## Documentation

- [hyperfine](https://github.com/sharkdp/hyperfine) ([releases](https://github.com/sharkdp/hyperfine/releases))
- [oha](https://github.com/hatoo/oha) ([releases](https://github.com/hatoo/oha/releases))
- [Locust](https://docs.locust.io/en/stable/running-without-web-ui.html) ([releases](https://github.com/locustio/locust/releases))
- [Pyinstrument](https://pyinstrument.readthedocs.io/)
- [Memray](https://bloomberg.github.io/memray/) ([releases](https://github.com/bloomberg/memray/releases))
- [py-spy](https://github.com/benfred/py-spy) ([releases](https://github.com/benfred/py-spy/releases))
- [Python profiling](https://docs.python.org/3/library/profiling.html)
