---
name: testing
description: "Write fast, offline Python tests with pytest, pytest-socket, anyio, and Hypothesis."
---

# Python Testing

Fast, hermetic Python tests layered on [engineering/craft](../../engineering/references/craft.md#testing-discipline--proof-ladder).

## pytest Workflow & Gotchas

- **Strict config**: Keep `[tool.pytest] strict = true` (pytest 9+, or `[tool.pytest.ini_options]` on customer repos pinned to pytest 8, never both).
- **Collect & seeds**: Exit `5` means zero tests collected (`--collect-only`).
- **Random seeds**: Keep the header visible on full runs to see `--randomly-seed=<N>`, and stress async/DB tests across 5 fresh seeds.
- **Offline network guard**: `pytest-socket` blocks non-loopback sockets by default.
- **Live socket opt-in**: Pass `-m integration --force-enable-socket` for live/Docker runs (never `--disable-socket`).
- **Doubles & warnings**: Prefer typed fakes or `create_autospec(..., spec_set=True)` over loose mocks, and keep `filterwarnings = ["error"]`.
- **Async**: Set `anyio_mode = "auto"` with a non-parametrized `anyio_backend` fixture returning `"asyncio"` (or `pytest-asyncio` `asyncio_mode = "auto"`, never both).
- **Parallelism**: Pass `-n auto` on slow suites (`pytest-xdist`), never in `addopts` (breaks `--pdb`), and debug cleanly via `-x -l --lf`.
- **API & CLI recipes**: Test FastAPI in-process via `TestClient` (`openapi.json`, RFC 9457, DB savepoints) and CLIs via `main([...])` + `capsys`.
- **Adapter & data recipes**: Test agent/MCP adapters behind fake `Protocol`s and Polars `LazyFrame` edge cases (`None`, `NaN`, `inf`).

```bash
uv run --locked pytest -q --tb=short --maxfail=3 <target>
uv run --locked pytest -m "not integration"
```

## Property Tests (Hypothesis)

- Add `hypothesis` (`@given`, `RuleBasedStateMachine`) for parsers, codecs, and state transitions.
- Reset mutable state inside test bodies and gitignore `.hypothesis/`.
- Register fast/ci/deep profiles in `tests/conftest.py` (`derandomize=True` in CI) and drive fast in-process APIs rather than cold subprocesses.
