---
name: testing
description: "Write Python tests with pytest, fixtures, property, mutation, and black-box acceptance specs."
---

# Python Testing

Python tooling and mechanics for fast, hermetic tests, building on shared discipline in [engineering/testing](../../../engineering/references/testing.md).

Approved [ty baselines](../foundation/GUIDE.md#ty) only ever shrink.

## Test Layers

- **Unit and contract tests (`tests/test_<module>.py`)**: Mirror `src/<pkg>/` with plain pytest unit, boundary, error-path, and property tests per [pytest craft](references/pytest.md) and [property tests](references/property-tests.md).
- **Black-box acceptance tests (`tests/claims/`)**: Prove public CLI, loopback, or `TestClient` boundaries with `pytest-claims` and zero internal `monkeypatch`, emitting `claims/*.md` and `claims/json/*.json` per [acceptance](references/acceptance.md).
- **Tiny utilities**: Omit `tests/claims/` on small single-purpose utilities.

## Workflow

### 1. Run red-green-refactor and diff audits

- Follow [engineering/testing](../../../engineering/references/testing.md) for assertion-level red, characterization tests, frozen assertions, literal expectations, real collaborators, and `git diff -- tests/` audits.
- Keep `pytest-cov` opt-in while watching `> 1.5x` test-to-source ratios.

### 2. Regenerate claims and escalate

- Regenerate `claims/` artifacts whenever public boundaries change, then escalate via [property tests](references/property-tests.md#verification-ladder) or scoped [mutation probes](#mutation-tests).
- Iterate on focused targets with short tracebacks, keeping the pytest header visible on full runs so `Using --randomly-seed=<N>` prints.

```bash
uv run --locked pytest -q --tb=short --maxfail=3 <target>
# Regenerate acceptance specs when public boundaries change:
uv run --locked pytest tests/claims --claims
```

## Gotchas

### Lints, mocks, and scope

- **Anti-cheating Ruff checks**: Rely on `PGH005` for uncalled mock assertions and `PT008` for dummy lambda patches.
- **Typed test doubles**: Prefer typed fakes, `create_autospec(..., spec_set=True)`, or `AsyncMock` over bare `Mock` or `MagicMock`.
- **Private vs public scope**: Keep `SLF001` ignored in unit `tests/` for focused internal checks, while `tests/claims/` forbids internal `monkeypatch`.

### Determinism and worker isolation

- **Seed replay and stress**: Replay `pytest-randomly` failures with `--randomly-seed=<N>`, and stress new async, concurrent, DB, or browser tests across 5 fresh seeds.
- **Hermetic temp permissions**: Explicitly `chmod` permission-sensitive temp paths instead of assuming `umask 0022` over `0002`.
- **Worker-local caches**: Isolate `UV_CACHE_DIR` and `DPRINT_CACHE_DIR` per `xdist` worker under `tmp_path_factory.getbasetemp()`.
- **Sync and speed**: Synchronize concurrency tests with `Barrier` or `Event` instead of `sleep()`, and isolate Docker integration tests outside unit `mise run test`.

## Mutation Tests

Run scoped `mutmut` probes on security, money, or data-loss boundaries rather than as a routine gate.

### 1. Isolate and run `mutmut`

- Run inside a disposable [git worktree](../../../git-delivery/references/git-worktree.md) or scratch copy because `mutmut` writes `mutants/`.
- Configure `[tool.mutmut]` with `source_paths = ["src/"]`, `only_mutate = ["src/<package>/<module>.py"]`, and `pytest_add_cli_args_test_selection = ["tests/test_<module>.py"]`.

```bash
uv run --with 'mutmut==<version>' mutmut run --max-children 2
# Inspect survivors with the same flags:
mutmut results
mutmut show <mutant>
```

### 2. Add red-capable tests for real survivors

- Add tests in the real repo for surviving boundary, boolean, or call mutations, ignoring equivalent or non-contractual message mutants.

## Documentation

- [pytest craft and domain recipes](references/pytest.md)
- [Property tests](references/property-tests.md)
- [Black-box acceptance specs](references/acceptance.md)
- [pytest changelog](https://docs.pytest.org/en/stable/changelog.html)
- [mutmut](https://mutmut.readthedocs.io/en/latest/)
- [mutmut changelog](https://github.com/boxed/mutmut/blob/main/HISTORY.rst)
- [engineering/testing](../../../engineering/references/testing.md)
- [mise](../../../mise/SKILL.md)
