# pytest Craft & Domain Recipes

Reuse the project's `pytest` config and task ([foundation](../../foundation/GUIDE.md) owns the baseline).

## Core Mechanics

1. **Collect & focus**: verify discovery with `uv run --locked pytest --collect-only -q <path>` (exit `5` = zero collected), iterate via `uv run --locked pytest -q --tb=short --maxfail=3 <path>::<test>` and `--lf`/`--sw`, then rerun the full suite with its header visible so `Using --randomly-seed=<N>` prints (`-q` and `--no-header` both suppress the seed).
1. **Tight assertions & strict config**: parametrize partitions (empty, zero, boundary, malformed, error), wrap only the failing call in `pytest.raises(..., match=...)`, reset mutable state per [Hypothesis example](property-tests.md), and inspect skips/deselections.
   - Keep `[tool.pytest] strict = true` (move any `[tool.pytest.ini_options]` keys there, since having both exits `4`).

- **High-ROI plugin set (~0 ms startup overhead)**:
  - `pytest-randomly`: keep the default pytest header without `-q` in CI/tasks so `Using --randomly-seed=<N>` stays visible for flake replay.
  - `pytest-socket`: blocks non-loopback, so gate live tests under `-m integration` + `--force-enable-socket` (never `--disable-socket`).
  - `pytest-timeout`: set `timeout = "60"` (string value required).
  - **Opt-in coverage**: add `pytest-cov` (`branch = true`) only when opting into coverage tracking.
  - **Subtests, factories, runtime typing, & time**: `pytest 9` ships native subtests (`subtests` fixture), `monkeypatch` + `unittest.mock` cover mocking, `polyfactory` generates typed test fixtures for dataclasses/Pydantic/msgspec without boilerplate, `beartype.claw` optionally checks runtime types in dynamic or ML test suites, and `time-machine` (`3.6+`, `@pytest.mark.time_machine(...)`) freezes wall time without breaking `time.monotonic`.
- **Fast loops with Hypothesis**: `hypothesis`'s auto-loaded pytest plugin adds ~350 ms to every pytest invocation even when zero property tests run. Pass `-p no:hypothesispytest` during rapid non-property unit loops (or isolate Hypothesis in its own dependency group).
- **Async plugins (`pytest 9.2` + `filterwarnings = ["error"]`)**: startup plugin warnings abort with exit `3`.
  - Use `anyio`'s bundled plugin (`@pytest.mark.anyio` or `anyio_mode = "auto"`) with a plain non-parametrized `anyio_backend` fixture returning `"asyncio"` in `tests/conftest.py` (skips missing `trio` and avoids adding an `anyio_backend` column to `pytest-claims` tables); otherwise add `pytest-asyncio` (`asyncio_mode = "auto"`, `asyncio_default_fixture_loop_scope = "function"`), never enabling both auto modes.
- **Parallelism (`pytest-xdist`)**: add `-n auto` (with `--dist loadscope` when combining `xdist` and `pytest-claims` or module-scoped fixtures) only when serial wall time exceeds ~10s on I/O/subprocesses (`-n auto` is ~3.6x slower on tiny suites), and keep `-n` out of `addopts` (`-n <N> --pdb` errors).
- **Subprocess coverage overhead**: enable `[tool.coverage.run] patch = ["subprocess"]` only when `python -m <package>` tests supply needed coverage (adds 1.7x-2.6x overhead on subprocess and `xdist` suites).
- **Snapshots (`inline-snapshot` + `dirty-equals`)**: use `assert result == snapshot()` for large structured outputs (`--inline-snapshot=create` / `fix` serially outside `xdist`).
  - Set `[tool.inline-snapshot] format-command = "ruff format --stdin-filename {filename}"` and match volatile fields via `IsUUID()`, `IsDatetime()`, `IsStr(regex=...)`.

## Domain Unit-Test Recipes

- **Web & APIs (FastAPI / Django / Litestar)**: test routes in-process (`TestClient`, Django test client, or `AsyncTestClient`) covering status codes, RFC 9457 `application/problem+json` errors, auth/CORS/security headers, payload caps, and exception redaction.
  - Check in `openapi.json` and assert equality offline to catch silent wire drift.
  - Against session-scoped DB containers, migrate once and roll back a savepoint per test ([database-and-jobs](../../database-and-jobs.md)).
- **CLIs (`argparse` / Click / Typer)**: run `main([...])` in-process with `capsys` and `NO_COLOR=1` (stripping `FORCE_COLOR`/`PYTHON_COLORS`) asserting `(exit_code, stdout, stderr)` across `0`, `1`, `2`, `130`, side-effect-free `-h`/`--help`/`--version`, `--json` schemas, and error redaction.
  - Snapshot multi-command `--help` trees under `COLUMNS=80` and keep one `python -m <package>` smoke test.
- **AI Agents & MCP**: inject deterministic fake model/tool adapters behind small `Protocol` interfaces to test structured parsing, tool trajectories, budget/token caps, timeouts, and `asyncio.CancelledError` stream cleanup offline. Keep stochastic grading in [agent-frameworks/evaluation](../../../../agent-frameworks/references/evaluation/GUIDE.md).
- **Data, ML, & Pure Domain**: use small deterministic Polars `LazyFrame` fixtures (empty, `None`, `NaN`, `inf`, out-of-range) with Pandera `SchemaError` checks and fixed seeds. Pair parametrized edge partitions with [Hypothesis](property-tests.md) round-trip and stateful invariants on parsers, codecs, and schedulers.

Sources: [pytest-randomly](https://github.com/pytest-dev/pytest-randomly), [pytest-socket](https://github.com/miketheman/pytest-socket), [pytest-timeout](https://github.com/pytest-dev/pytest-timeout), [inline-snapshot](https://15r10nk.github.io/inline-snapshot/latest/), [dirty-equals](https://dirty-equals.helpmanual.io/latest/), [time-machine](https://time-machine.readthedocs.io/), [pytest docs](https://docs.pytest.org/en/stable/).
