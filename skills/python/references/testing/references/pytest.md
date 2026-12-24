# pytest Craft & Domain Recipes

Reuse the project's pytest config and task owned by [foundation](../../foundation/GUIDE.md).

## Core Mechanics

### Discovery and strict config

- **Collect and iterate**: Exit `5` means zero tests collected, so verify with `--collect-only` and iterate with `--tb=short --maxfail=3`, `--lf`, or `--sw`.
- **Visible seed**: Run the full suite without `-q` or `--no-header` so `Using --randomly-seed=<N>` prints.
- **Partitions and errors**: Cover empty, zero, boundary, malformed, and error inputs, wrap only the failing call in `pytest.raises(..., match=...)`, and reset state per [Hypothesis](property-tests.md).
- **Strict config**: Keep `[tool.pytest] strict = true` and drop `[tool.pytest.ini_options]`, since having both exits `4`.

```bash
uv run --locked pytest --collect-only -q <path>
uv run --locked pytest -q --tb=short --maxfail=3 <path>::<test>
```

### Core plugins

- **`pytest-randomly`**: Keep the default header visible in CI so `--randomly-seed=<N>` prints on failures.
- **`pytest-socket`**: Blocks non-loopback traffic, so gate live tests under `-m integration` with `--force-enable-socket` (never `--disable-socket`).
- **Timeouts and coverage**: Set `timeout = "60"` as a TOML string, keeping `pytest-cov` (`branch = true`) opt-in.
- **Fixtures and time**: Use native `subtests`, `monkeypatch` or `unittest.mock`, `polyfactory`, optional `beartype.claw`, and `time-machine` (`@pytest.mark.time_machine(...)`) without breaking `time.monotonic`.
- **Hypothesis startup**: Pass `-p no:hypothesispytest` on pure unit loops to save ~350 ms per run.

### Async and parallelism

- **Warnings exit `3`**: On pytest `9.2` with `filterwarnings = ["error"]`, startup plugin warnings abort with exit `3`.
- **AnyIO default**: Set `anyio_mode = "auto"` with a non-parametrized `anyio_backend` fixture returning `"asyncio"` in `tests/conftest.py` to skip missing `trio` and avoid extra `pytest-claims` columns.
- **`pytest-asyncio`**: Set `asyncio_mode = "auto"` and `asyncio_default_fixture_loop_scope = "function"`, never enabling both auto modes.
- **`pytest-xdist`**: Add `-n auto` (plus `--dist loadscope` for `pytest-claims` or module fixtures) only past ~10s serial wall time, keeping `-n` out of `addopts` since `-n <N> --pdb` errors.
- **Subprocess coverage**: Set `patch = ["subprocess"]` only when `python -m <package>` tests matter (1.7x to 2.6x overhead).

### Snapshots and failure inspection

- **Snapshots**: Run `inline-snapshot` (`--inline-snapshot=create` or `fix`) serially outside `xdist`.
- Set `format-command = "ruff format --stdin-filename {filename}"` and use `dirty-equals` (`IsUUID()`, `IsDatetime()`, `IsStr(regex=...)`).
- **Headless debugging**: Inspect failing locals with pytest `-x -l --lf` or non-interactive `pdb`, noting `pdb` exits `0` after exceptions.

```bash
uv run --locked pytest -x -l --lf <path>
uv run python -m pdb -c continue -c 'p <expr>' -c quit script.py < /dev/null
```

## Domain Unit-Test Recipes

### Web APIs and CLIs

- **Web APIs**: Test routes in-process for status codes, RFC 9457 `application/problem+json`, auth/CORS/headers, payload caps, and redaction.
- **OpenAPI and DB**: Assert committed `openapi.json` equality offline, and migrate session DB containers once with savepoint rollbacks per [database](../../database.md).
- **CLIs**: Call `main([...])` with `capsys` and `NO_COLOR=1` (stripping `FORCE_COLOR` and `PYTHON_COLORS`), asserting exits `0`, `1`, `2`, `130`, `-h`/`--version`, `--json`, and redaction.
- **Help snapshots**: Snapshot `--help` trees at `COLUMNS=80` and keep one `python -m <package>` smoke test.

### AI agents and data

- **Agents and MCP**: Fake model and tool adapters behind `Protocol` interfaces for parsing, trajectories, budgets, timeouts, and `CancelledError` cleanup, keeping stochastic grading in [evaluation](../../../../agent-frameworks/references/evaluation/GUIDE.md).
- **Data and ML**: Test small Polars `LazyFrame` fixtures (empty, `None`, `NaN`, `inf`, out-of-range) with Pandera `SchemaError`, fixed seeds, and [Hypothesis](property-tests.md) round-trips.

## Documentation

- [pytest docs](https://docs.pytest.org/en/stable/)
- [pytest-randomly](https://github.com/pytest-dev/pytest-randomly)
- [pytest-socket](https://github.com/miketheman/pytest-socket)
- [pytest-timeout](https://github.com/pytest-dev/pytest-timeout)
- [inline-snapshot](https://15r10nk.github.io/inline-snapshot/latest/)
- [dirty-equals](https://dirty-equals.helpmanual.io/latest/)
- [time-machine](https://time-machine.readthedocs.io/)
