---
name: testing
description: "Write Python tests with pytest, fixtures, property, mutation, and black-box acceptance specs."
---

# Python Testing

Prove every behavior change with fast, hermetic tests that fail before the fix and pass with it. Approved [ty baselines](../foundation/GUIDE.md#ty) only ever shrink.

## Test Layers

- **Unit and contract tests (`tests/test_<module>.py`, mirroring `src/<pkg>/`)**: Fast plain pytest unit, boundary, failure-path, contract, and property tests ([pytest craft](references/pytest.md), [property tests](references/property-tests.md)).
- **Black-box acceptance tests (`tests/acceptance/`, opt-in for apps, CLIs, APIs, and agents)**: Allure-annotated pytest subprocess, loopback, or `TestClient` proofs of real public boundaries with zero internal `monkeypatch`, emitting `.cache/allure-results/` for single-file Allure 3 HTML review (project-pinned `"npm:allure"` or `allure-spec` on managed workstations) without duplicating unit tests ([black-box acceptance specs](references/acceptance.md)).

## Workflow

### 1. Confirm red to green

- Verify every new or modified test fails against unfixed code before passing with the fix.

### 2. Keep tests honest and proportional

- Inspect test diffs for weakened assertions, new skips, or broadened ignores, keeping unit tests on real contracts, boundaries, and failure paths.
- Escalate along the [verification ladder](references/property-tests.md#verification-ladder) (`hypothesis`, `schemathesis`, scoped [mutation probes](#mutation-tests)) on high-risk logic.
- Keep `pytest-cov` and `diff-cover` opt-in rather than default gates (global `fail_under` floors encourage padding), and watch for > 1.5x test/source ratios from mirrored internal-helper assertions.

## Gotchas

- **Hand-checked expectations**: Use literal expected values (never recomputed by the system under test) and assert observable public behavior rather than source text or private internals.
- **Mechanical mock lint**: Ruff `TID251` bans bare `unittest.mock.Mock` and `MagicMock`, so use `create_autospec(..., spec_set=True)`, `AsyncMock`, or typed fakes instead.
- **Real collaborators first**: Use real parsers, temp dirs, SQLite or in-memory stores, and `MockTransport`, faking only paid, destructive, slow, or flaky external systems behind narrow owned `Protocol` interfaces.
- **Order-independent and hermetic**: `pytest-randomly` catches shared-state coupling on every run (`--randomly-seed=<N>` replays failures). Explicitly `chmod` permission-sensitive temp paths (never assume `umask 0022` over `0002`), keep ephemeral tool caches (`UV_CACHE_DIR`, `DPRINT_CACHE_DIR`) per-worker under `tmp_path_factory.getbasetemp()` under `xdist`, and synchronize concurrency or async tests with explicit `Barrier` or `Event` primitives rather than `sleep()`.
- **Sub-minute unit suites**: Avoid sleeps, live network calls, and repeated cold subprocesses in unit tests, keeping acceptance specs and Docker integration tests in separate tasks.
- **Why-only test comments**: Record non-obvious invariants or stub constraints, never bulleted inventories of assertions below.

## Mutation Tests

Run scoped `mutmut` probes on security, money, or data-loss boundaries, never as a routine gate or score target.

### 1. Isolate and run `mutmut`

- Run in a disposable [git worktree](../../../git-delivery/references/git-worktree/GUIDE.md) or scratch copy because `mutmut` writes `mutants/`.
- Configure `[tool.mutmut]` with `source_paths = ["src/"]`, `only_mutate = ["src/<package>/<module>.py"]`, and `pytest_add_cli_args_test_selection = ["tests/test_<module>.py"]`.

```bash
uv run --with 'mutmut==<version>' mutmut run --max-children 2
uv run --with 'mutmut==<version>' mutmut results
uv run --with 'mutmut==<version>' mutmut show <mutant>
```

### 2. Add red-capable tests for real survivors

- Add tests in the real repo for surviving boundary, boolean, or call mutations, ignoring message-string or equivalent mutants unless wording is contractual.

## Documentation

- [pytest craft and domain recipes](references/pytest.md)
- [Property tests](references/property-tests.md)
- [Black-box acceptance specs](references/acceptance.md)
- [pytest changelog](https://docs.pytest.org/en/stable/changelog.html)
- [mutmut](https://mutmut.readthedocs.io/en/latest/) ([changelog](https://github.com/boxed/mutmut/blob/main/HISTORY.rst))
- Companion skills: [mise](../../../mise/SKILL.md).
