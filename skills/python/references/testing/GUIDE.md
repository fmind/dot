---
name: testing
description: "Write Python tests with pytest, fixtures, property, mutation, and Allure acceptance specs."
---

# Python Testing

Prove every behavior change with fast, hermetic tests that fail before the fix and pass with it. Keep two layers strictly non-overlapping:

- **Unit and contract tests (`tests/test_<module>.py`, mirroring `src/<pkg>/`)**: fast plain `pytest` unit, boundary, failure-path, contract, and property tests without Allure ([pytest craft](references/pytest.md), [property tests](references/property-tests.md)).
- **Living acceptance specs (`tests/acceptance/`, default for apps/CLIs/APIs/agents)**: black-box `pytest` specs, adding `allure-pytest` when extracting zero-Node Markdown specs or opt-in Allure 3 HTML reports ([acceptance specs & Allure](references/acceptance.md)).

Approved [ty baselines](../foundation/GUIDE.md#ty) only ever shrink.

## Workflow

1. **Confirm red -> green**: verify the test fails against unfixed code, then passes with the fix.
1. **Run `mise run check:test-diff` (test-weakening audit + branch `diff-cover`)**: starter [mise.toml](../foundation/templates/mise.toml) and PR [ci.yml](../../../github/references/ci-cd/templates/ci.yml) run `check:test-diff` against `<base>` (defaulting to `origin/$GITHUB_BASE_REF`, `origin/main`, or `HEAD`). It flags net `assert`/`match=` drops and added `skip`/`xfail`/`mark.wip`/`pragma: no cover`/`noqa`/`ignore[`/`filterwarnings`/coverage exclusions across tracked and untracked files, then runs branch `diff-cover` (`--fail-under=90` by default, or pass `DIFF_COVER_FAIL_UNDER=0` for an advisory summary). Global `fail_under` gates push LLMs to pad low-value defensive branch tests. Keep unit tests on real contracts, boundaries, and failure paths, escalate along the [verification ladder](references/property-tests.md#verification-ladder) (`hypothesis`, `schemathesis`, scoped [mutation probes](#mutation-tests)) on high-risk logic, and watch for > 1.5x test/source ratios caused by mirrored internal-helper assertions.

## Gotchas

- **Hand-checked expectations & mechanical lint**: use literal expected values (never recomputed by the system under test) and assert observable public behavior rather than source text or private internals (`SLF001` stays enabled in `tests/`). Ruff `TID251` bans bare `unittest.mock.Mock` and `MagicMock`. Use `create_autospec(..., spec_set=True)`, `AsyncMock`, or typed fakes instead.
- **Real collaborators first**: use real parsers, temp dirs, SQLite/in-memory stores, and `MockTransport`. Fake only paid, destructive, slow, or flaky external systems behind narrow owned `Protocol` interfaces.
- **Order-independent & hermetic**: `pytest-randomly` catches shared-state coupling on every run (`--randomly-seed=<N>` replays failures). Explicitly `chmod` temp dirs/files in permission-sensitive tests (never assume `umask 0022` over `0002`), keep ephemeral tool caches (`UV_CACHE_DIR`, `DPRINT_CACHE_DIR`) per-worker under `tmp_path_factory.getbasetemp()` under `xdist` to avoid concurrent cold-cache races, and synchronize concurrency/async tests on explicit `Barrier`/`Event` primitives rather than `sleep()`.
- **Sub-minute unit suites**: avoid sleeps, live network calls, and repeated cold subprocesses in unit tests. Keep acceptance specs and Docker integration tests in separate tasks.
- **Why-only test comments**: record non-obvious invariants or stub constraints, never bulleted inventories of assertions below (they drift on edits).

## Mutation Tests

Run scoped `mutmut` probes on security, money, or data-loss boundaries, never as a routine gate or score target:

1. Isolate in a disposable [git worktree](../../../git-delivery/references/git-worktree/GUIDE.md) or scratch copy (`mutmut` writes `mutants/`).
1. Configure `[tool.mutmut]` with `source_paths = ["src/"]`, `only_mutate = ["src/<package>/<module>.py"]`, and `pytest_add_cli_args_test_selection = ["tests/test_<module>.py"]`, then run `uv run --with 'mutmut==<version>' mutmut run --max-children 2`, `mutmut results`, and `mutmut show <mutant>`.
1. Add red-capable tests in the real repo for surviving boundary, boolean, or call mutations (ignore message-string or equivalent mutants unless wording is contractual) ([mutmut](https://mutmut.readthedocs.io/en/latest/) · [changelog](https://github.com/boxed/mutmut/blob/main/HISTORY.rst)).

## References & Docs

- [pytest craft & domain recipes](references/pytest.md) · [Property tests](references/property-tests.md) · [Acceptance specs & Allure 3](references/acceptance.md) · [pytest changelog](https://docs.pytest.org/en/stable/changelog.html) · [mise](../../../mise/SKILL.md).
