---
name: performance
description: "Profile Python CPU/memory and benchmark CLIs/HTTP with hyperfine, oha, Locust, and stdlib profiling.sampling."
---

# Performance

Measure against a same-session baseline before profiling hot paths, following shared rules in [engineering/performance](../../engineering/references/performance.md).

## Benchmarks

- **Project pins**: Pin `hyperfine` and `oha` in `mise.toml` per [mise](../../mise/SKILL.md), and add `locust` as a dev dependency with malware checking.

```bash
mise use --pin hyperfine oha
uv add --dev locust
# CLI baseline benchmark:
hyperfine --warmup 3 --prepare 'uv sync --locked' --export-markdown bench.md --export-json bench.json 'uv run --locked pytest -q'
# Multi-user HTTP smoke test:
uv run locust -f locustfile.py --headless --host http://127.0.0.1:8000 --users 2 --spawn-rate 1 --run-time 10s --stop-timeout 5 --csv smoke --exit-code-on-error 1
```

## Python Profiling

Keep captures private since they contain paths and data, and open only trusted profile files.

### CPU and wall time

- **Default**: Use stdlib `profiling.sampling`, adding `--mode cpu`, `-a`, `--async-aware`, `--subprocesses`, or `--diff-flamegraph base.bin` as needed.
- **Flag conflict**: Never combine `--mode` with `--async-aware`.
- **Fallback or call-tree view**: Use `pyinstrument` (0 transitive deps) on older Python or to capture wall time plus waits.

```bash
uv run python -m profiling.sampling run --flamegraph -o profile.html workload.py
# Older Python or call-tree view:
uv run --with pyinstrument pyinstrument -r html -o profile.html workload.py
```

### Memory profiling

- **Track allocations**: Add `--native` for C or Rust extensions, then inspect with `memray stats` or `memray flamegraph`.
- **Untracked RSS**: Memory missing from Memray points to native buffers, `mmap`, or child processes.

```bash
uv run --with memray memray run -o capture.bin workload.py
uv run --with memray memray flamegraph --confidential-files=all -o memory.html capture.bin
```

### Ptrace-restricted hosts

- **Scope 1 workaround**: Linux Yama `ptrace_scope >= 1` blocks PID attach for `py-spy`, `profiling.sampling attach`, `pdb -p`, and `sys.remote_exec`, so spawn the workload as a child process.
- **Scope 2/3 or macOS**: Pre-arm `faulthandler.register(signal.SIGUSR1)` for stack dumps without ptrace.

```bash
uv run --with py-spy py-spy record -o profile.svg --subprocesses -- python workload.py
```

## Documentation

- [engineering/performance](../../engineering/references/performance.md)
- [hyperfine](https://github.com/sharkdp/hyperfine)
- [hyperfine releases](https://github.com/sharkdp/hyperfine/releases)
- [oha](https://github.com/hatoo/oha)
- [oha releases](https://github.com/hatoo/oha/releases)
- [Locust](https://docs.locust.io/en/stable/running-without-web-ui.html)
- [Locust releases](https://github.com/locustio/locust/releases)
- [Pyinstrument](https://pyinstrument.readthedocs.io/)
- [Memray](https://bloomberg.github.io/memray/)
- [Memray releases](https://github.com/bloomberg/memray/releases)
- [py-spy](https://github.com/benfred/py-spy)
- [py-spy releases](https://github.com/benfred/py-spy/releases)
- [Python profiling](https://docs.python.org/3/library/profiling.html)
