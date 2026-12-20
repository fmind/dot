---
name: testing
description: "Write Python tests with pytest, fixtures, property, mutation, and black-box acceptance specs."
---

# Python Testing

Prove every behavior change with test-first red -> green -> refactor using fast, hermetic tests.

Approved [ty baselines](../foundation/GUIDE.md#ty) only ever shrink.

## Test Layers

- **Unit and contract tests (`tests/test_<module>.py`, mirroring `src/<pkg>/`)**: Fast plain pytest unit, boundary, failure-path, contract, and property tests ([pytest craft](references/pytest.md), [property tests](references/property-tests.md)).
- **Black-box acceptance tests (`tests/claims/`, default for public boundaries on apps, CLIs, APIs, and agents; omit on tiny utilities)**: `pytest-claims` subprocess, loopback, or `TestClient` proofs of public boundaries with zero internal `monkeypatch`, emitting deterministic `claims/*.md` and `claims/json/*.json` specs with zero `ty` overrides ([black-box acceptance specs](references/acceptance.md)).

## Workflow

### 1. Follow red -> green -> refactor with a frozen red checkpoint

- Write the test or `@claim` first and prove assertion-level red (contract failure, not import or syntax error) before editing production code.
- Before refactoring untested legacy code, add green-first characterization tests capturing observable behavior and freeze them before editing production code.
- Freeze tests during implementation, write minimal code to turn green, then refactor while staying green and regenerate `claims/` Markdown and JSON artifacts (`pytest tests/claims --claims`) when public boundaries change.

### 2. Audit test diffs and keep proof proportional

- Audit `git diff -- tests/` before claiming green to confirm frozen assertions stayed intact, claim docstrings match what assertions prove, and no skips, weakened assertions, or broadened ignores crept in.
- Escalate along the [verification ladder](references/property-tests.md#verification-ladder) (`hypothesis`, `schemathesis`, scoped [mutation probes](#mutation-tests)) on high-risk logic.
- Keep `pytest-cov` opt-in rather than a default gate (global `fail_under` floors encourage padding), watching for > 1.5x test/source ratios from mirrored internal-helper assertions.

## Gotchas

### Assertions, mocks, and scope

- **Hand-checked expectations**: Use literal expected values (never recomputed by the system under test) and assert observable public behavior rather than source text or private internals.
- **Anti-cheating lints and mock hygiene**: Rely on Ruff `PGH` and `PT` to catch blanket ignores, uncalled mock assertions (`PGH005`), and dummy lambda patches (`PT008`), preferring typed fakes, `create_autospec(..., spec_set=True)`, or `AsyncMock` over bare `Mock` or `MagicMock`.
- **Private vs public scope**: Keep `SLF001` ignored in unit `tests/` for focused internal checks, while `tests/claims/` enforce public-only boundaries with zero internal `monkeypatch` ([acceptance specs](references/acceptance.md)).
- **Why-only test comments**: Record non-obvious invariants or stub constraints, never bulleted inventories of assertions below.

### Collaborators and stateful I/O

- **Real collaborators**: Use real parsers, temp dirs, SQLite or in-memory stores, and `MockTransport`, faking only paid, destructive, slow, or flaky externals behind narrow owned `Protocol` interfaces.
- **Operational edges**: On stateful I/O boundaries, include real lock-contention, persistence-across-reopen, and advancing-clock fake tests.

### Determinism and fast loops

- **Order independence and flake stress**: Replay `pytest-randomly` failures via `--randomly-seed=<N>`, and stress new async, concurrent, database, or browser tests across several fresh seeds (e.g., a 5-run loop over the targeted test file) before claiming green.
- **Hermetic paths, caches, and sync**: Explicitly `chmod` permission-sensitive temp paths (never assume `umask 0022` over `0002`), isolate `UV_CACHE_DIR` and `DPRINT_CACHE_DIR` per `xdist` worker under `tmp_path_factory.getbasetemp()`, and synchronize concurrency or async tests with `Barrier` or `Event` instead of `sleep()`.
- **Fast, token-efficient test loops**: Default to `--tb=short` in `[tool.pytest] addopts`, iterate via `uv run --locked pytest -q --tb=short --maxfail=3 <target>`, and keep the default `mise run test` header so `Using --randomly-seed=<N>` stays visible.
- **Unit speed and task split**: Avoid sleeps, live network calls, and repeated cold subprocesses in unit tests, unifying unit and `--claims-check` specs in `mise run test` once claims exist and isolating Docker integration tests in a separate task.

## Mutation Tests

Run scoped `mutmut` probes on security, money, or data-loss boundaries, never as a routine gate or score target.

### 1. Isolate and run `mutmut`

- Run in a disposable [git worktree](../../../git-delivery/references/git-worktree/GUIDE.md) or scratch copy because `mutmut` writes `mutants/`.
- Configure `[tool.mutmut]` with `source_paths = ["src/"]`, `only_mutate = ["src/<package>/<module>.py"]`, and `pytest_add_cli_args_test_selection = ["tests/test_<module>.py"]`.

```bash
# then run `mutmut results` and `mutmut show <mutant>` with the same flags:
UV_MALWARE_CHECK=1 uv run --preview-features malware-check --with 'mutmut==<version>' mutmut run --max-children 2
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
