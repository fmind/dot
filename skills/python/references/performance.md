---
name: performance
description: "Profile Python CPU/memory and benchmark CLIs/HTTP with hyperfine, oha, Locust, and stdlib profiling.sampling."
---

# Performance

Measure against a same-session baseline before profiling hot paths per [engineering/performance](../../engineering/references/performance.md).

## Benchmarks

- Pin `hyperfine` and `oha` in `mise.toml` per [mise](../../mise/SKILL.md), and add `locust` as a dev dependency with `UV_MALWARE_CHECK=1`.

```bash
mise use --pin hyperfine oha
UV_MALWARE_CHECK=1 uv add --dev locust
hyperfine --warmup 3 --prepare 'uv sync --locked' --export-markdown bench.md --export-json bench.json 'uv run --locked pytest -q'
uv run locust -f locustfile.py --headless --host http://127.0.0.1:8000 --users 2 --spawn-rate 1 --run-time 10s --stop-timeout 5 --csv smoke --exit-code-on-error 1
```

## Python Profiling

Keep captures private since they contain paths and data, and open only trusted profile files.

### CPU and wall time

- Default to stdlib `profiling.sampling` (`--mode cpu`, `-a`, `--async-aware`, `--subprocesses`, or `--diff-flamegraph base.bin`).
- Never combine `--mode` with `--async-aware`.
- Use `pyinstrument` (zero transitive deps) on older Python or for wall-time plus wait call trees.

```bash
uv run python -m profiling.sampling run --flamegraph -o profile.html workload.py
uv run --with pyinstrument pyinstrument -r html -o profile.html workload.py
```

### Memory and ptrace-restricted hosts

- Add `--native` on Memray for C or Rust extensions.
- Memory missing from Memray points to native buffers, `mmap`, or child processes.
- Linux Yama `ptrace_scope >= 1` blocks PID attach for `py-spy`, `profiling.sampling attach`, `pdb -p`, and `sys.remote_exec`, so spawn the workload as a child process.
- On `ptrace_scope` `2`/`3` or macOS, pre-arm `faulthandler.register(signal.SIGUSR1)` for stack dumps without ptrace.

```bash
uv run --with memray memray run -o capture.bin workload.py
uv run --with memray memray flamegraph --confidential-files=all -o memory.html capture.bin
uv run --with py-spy py-spy record -o profile.svg --subprocesses -- python workload.py
```
