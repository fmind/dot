---
name: performance
description: "Profile Python CPU/memory and benchmark CLIs/HTTP with hyperfine, oha, Locust, and 3.15 sampling."
---

# Performance

Measure against a same-session baseline first (`hyperfine` for CLIs, `oha` for single endpoints, `locust` for multi-user flows), then profile hot paths. Shared benchmark method, `hyperfine`/`oha`/`locust` gotchas, and concurrency principles live in [engineering/performance](../../engineering/references/performance.md).

## Benchmarks

- **Tool pins**: Pin `hyperfine` and `oha` per project (`mise use --pin hyperfine oha`, [mise](../../mise/SKILL.md)) and `locust` via `UV_MALWARE_CHECK=1 uv add --preview-features malware-check --dev locust`.

```bash
hyperfine --warmup 3 --prepare 'uv sync --locked' --export-markdown bench.md --export-json bench.json 'uv run --locked pytest -q'
uv run locust -f locustfile.py --headless --host http://127.0.0.1:8000 --users 2 --spawn-rate 1 --run-time 10s --stop-timeout 5 --csv smoke --exit-code-on-error 1
```

## Python Profiling

Keep captures private (contain paths and data) and open only trusted profile files:

- **Time (Python `3.15+` default)**: Use stdlib `uv run python -m profiling.sampling run --flamegraph -o profile.html workload.py` (`--mode cpu`, `-a`, `--async-aware`, `--subprocesses`, `--diff-flamegraph base.bin`, noting `--mode` cannot combine with `--async-aware`).
- **Time (`< 3.15` or call-tree view)**: Run `UV_MALWARE_CHECK=1 uv run --preview-features malware-check --with pyinstrument pyinstrument -r html -o profile.html workload.py` (0 transitive deps, wall time plus waits).
- **Memory**: Run `UV_MALWARE_CHECK=1 uv run --preview-features malware-check --with memray memray run -o capture.bin workload.py` (`--native` for C or Rust extensions) followed by `memray stats` or `memray flamegraph --confidential-files=all -o memory.html capture.bin` (untracked RSS points to native buffers, `mmap`, or child processes).
- **Ptrace-restricted hosts**: When Linux Yama `ptrace_scope >= 1` blocks PID attach (`py-spy`, `profiling.sampling attach`, `pdb -p`, `sys.remote_exec`), spawn as parent at scope 1 (`UV_MALWARE_CHECK=1 uv run --preview-features malware-check --with py-spy py-spy record -o profile.svg --subprocesses -- python workload.py`), and pre-arm `faulthandler.register(signal.SIGUSR1)` on scope 2/3 or macOS.
- **Headless local inspection**: Inspect failing locals via `uv run --locked pytest -x -l --lf <path>` or `uv run python -m pdb -c continue -c 'p <expr>' -c quit script.py < /dev/null` (note `pdb` exits `0` even after an exception).

## Documentation

- Companion guide: [engineering/performance](../../engineering/references/performance.md)
- [hyperfine](https://github.com/sharkdp/hyperfine) ([releases](https://github.com/sharkdp/hyperfine/releases))
- [oha](https://github.com/hatoo/oha) ([releases](https://github.com/hatoo/oha/releases))
- [Locust](https://docs.locust.io/en/stable/running-without-web-ui.html) ([releases](https://github.com/locustio/locust/releases))
- [Pyinstrument](https://pyinstrument.readthedocs.io/)
- [Memray](https://bloomberg.github.io/memray/) ([releases](https://github.com/bloomberg/memray/releases))
- [py-spy](https://github.com/benfred/py-spy) ([releases](https://github.com/benfred/py-spy/releases))
- [Python profiling](https://docs.python.org/3/library/profiling.html)
