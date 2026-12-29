---
name: testing
description: "Write Python tests with pytest, Hypothesis profiles, Schemathesis, mutation probes, and acceptance specs."
---

# Python Testing

Python tooling for fast, hermetic tests on [engineering/testing](../../../engineering/references/testing.md).

Approved [ty baselines](../foundation/GUIDE.md#ruff-and-ty) only shrink.

## Layers & Verification Ladder

- **Unit and contracts (`tests/test_<module>.py`)**: Mirror `src/<pkg>/` with unit, boundary, error, and property tests.
- **Claims (`tests/claims/`)**: Prove public boundaries with `pytest-claims` and zero internal `monkeypatch` per [acceptance](acceptance.md) (omit on tiny utilities).

| Tier                   | Tools (Project-Local)                                                                                       | Scope                                                        |
| :--------------------- | :---------------------------------------------------------------------------------------------------------- | :----------------------------------------------------------- |
| **1. Baseline**        | `ty`, Pydantic, Ruff (`PGH`, `PT`), `pytest` (`randomly`, `socket`, `timeout`), opt-in `pytest-cov`, `tach` | Every repo (fast local and PR CI gate).                      |
| **2. Behavioral/Fuzz** | `hypothesis` (`@given`, `RuleBasedStateMachine`), `schemathesis`, scoped `mutmut`                           | Parsers, codecs, state transitions, ASGI APIs, domain logic. |

For pre-code distributed protocol checks, see Quint in [adr-rfc.md](../../../docs/references/adr-rfc.md).

## pytest Workflow & Gotchas

- **Strict config**: Keep `[tool.pytest] strict = true` and drop `[tool.pytest.ini_options]`, because having both exits `4`.
- **Collect and seeds**: Exit `5` means zero tests collected (`--collect-only`).
- Keep the header visible on full runs for `Using --randomly-seed=<N>`, and stress async/concurrent/DB tests across 5 fresh seeds.
- **Doubles and lints**: Rely on `PGH005` and `PT008`, ignore `SLF001` in unit `tests/`, and prefer typed fakes or `create_autospec(..., spec_set=True)`.
- **Plugins and warnings**: Set `timeout = "60"` as a TOML string, and pass `-p no:hypothesispytest` on unit loops (~350 ms saved).
- Startup plugin warnings hit `filterwarnings = ["error"]` and abort with exit `3`.
- **Network**: `pytest-socket` blocks non-loopback traffic (`-m integration --force-enable-socket`, never `--disable-socket`).
- **Async**: Set `anyio_mode = "auto"` with a non-parametrized `anyio_backend` returning `"asyncio"` (avoids `trio` and extra `pytest-claims` columns).
- Or use `pytest-asyncio` `asyncio_mode = "auto"` with `asyncio_default_fixture_loop_scope = "function"`, never both.
- **Parallelism**: Add `-n auto` (`--dist loadscope` for module fixtures or claims) past ~10s serial, never in `addopts` (`-n <N> --pdb` errors).
- **Isolation**: `chmod` sensitive temp paths, isolate `UV_CACHE_DIR`/`DPRINT_CACHE_DIR` per worker, and use `Barrier`/`Event` over `sleep()`.
- **Snapshots and debug**: Run `inline-snapshot` serially with `dirty-equals`, and debug via `-x -l --lf` or non-interactive `pdb` (exits `0` after exceptions).
- **Domain recipes**: Test APIs in-process (`openapi.json`, RFC 9457, savepoints per [database-and-jobs](../database-and-jobs.md)) and CLIs per [argparse](../argparse/GUIDE.md#parser-streams--testing).
- Fake agent/MCP adapters behind `Protocol`s, and test small Polars `LazyFrame` edge cases (`None`, `NaN`, `inf`).

```bash
uv run --locked pytest -q --tb=short --maxfail=3 <target>
uv run --locked pytest tests/claims --claims
uv run python -m pdb -c continue -c 'p <expr>' -c quit script.py < /dev/null
```

## Hypothesis, Schemathesis & Mutation Probes

- **Invariants**: Assert round-trips, idempotence, metamorphic checks, oracles, and multi-principal security equivalence.
- Reset mutable state inside test bodies (fixtures run once). `CI` enables derandomized replay via `@reproduce_failure(...)`.
- **Profiles**: Register tiered profiles once in `tests/conftest.py`, capping collections (`max_size=5`) and ID pools (`st.sampled_from(["a", "b", "c"])`).
- Drive fast in-process APIs (never cold subprocesses per `@rule`), and gitignore `.hypothesis/`.

```python
settings.register_profile("fast", max_examples=25, stateful_step_count=15, deadline=None)
settings.register_profile("ci", max_examples=75, stateful_step_count=25, derandomize=True, deadline=None)
settings.register_profile("deep", max_examples=300, stateful_step_count=50, deadline=None)
settings.load_profile(os.getenv("HYPOTHESIS_PROFILE", "ci" if os.getenv("CI") else "fast"))
```

- **Schemathesis**: Load FastAPI `"/openapi.json"` via `schemathesis.openapi.from_asgi(path, app)` with `call_and_validate()`.
- Use `schema.as_state_machine()` overriding `before_call` for auth on CRUD flows.
- **Scoped `mutmut`**: Probe security, money, or data-loss code in a disposable [git worktree](../../../git-delivery/references/worktree.md) using `only_mutate` and test selection, adding tests for real survivors.

```bash
uv run --with 'mutmut==<version>' mutmut run --max-children 2
uv run --with 'mutmut==<version>' mutmut results
```
