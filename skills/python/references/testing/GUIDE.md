---
name: testing
description: "Write Python tests with pytest, fixtures, property, mutation, and opt-in BDD tests."
---

# Python Testing

Prove every behavior change with fast, hermetic tests that fail before the fix and pass with it. Keep three layers strictly non-overlapping:

- **Low-level code (`tests/`, always-on)**: `pytest` unit, boundary, failure-path, contract, and property tests ([pytest craft](references/pytest.md), [property tests](references/property-tests.md)).
- **Technical middleground (`openspec/`, opt-in)**: `SHALL/MUST` technical contracts and change history ([openspec](../../../docs/references/openspec/GUIDE.md)).
- **High-level stakeholders (`features/` + `tests/bdd/`, opt-in)**: business-language `pytest-bdd` + Allure 3 reports (or lightweight `allure-pytest`), isolated from unit tests ([BDD & stakeholder reports](references/bdd.md)).

Approved [ty baselines](../foundation/GUIDE.md#ty) only ever shrink.

## Workflow

1. **Confirm red -> green**: verify the test fails against unfixed code, then passes with the fix.
1. **Audit test diffs for weakening** (run on non-trivial test edits; explain every hit):

   ```bash
   git diff -U0 <base> -- '*.py' '*.toml' | rg -s \
     -e '^-\s*assert\b' -e '^-.*match=' \
     -e '^\+.*(\bskip(if)?\b|xfail|mark\.wip\b|pragma: no cover|noqa|ignore\[|type: ignore|fail_under|filterwarnings|deselect|omit|exclude_also|ty-baseline\.json|--update-baseline)'
   git diff -U0 <base> -- '*.feature' | rg -s -e '^-[^-]' -e '^\+.*@(skip|xfail|wip)\b'
   git ls-files -z -o --exclude-standard -- '*.py' '*.feature' \
     | xargs -0 -r rg -s -nH '\bskip(if)?\b|xfail|@wip\b|mark\.wip\b|pragma: no cover|noqa|ignore\['
   ```

   (`xargs -0 -r` requires GNU xargs or macOS 14+; on older BSD hosts inspect untracked files with `python3 -I`.)

1. **Changed-line coverage (`diff-cover`, preferred over global coverage padding)**: global `fail_under` gates push LLMs to write bloated, low-value defensive branch tests. Focus unit tests on real contracts, boundaries, and failure paths, and use `diff-cover` (opt-in `dev` dep via `UV_MALWARE_CHECK=1 uv add --preview-features malware-check --dev diff-cover`) to verify non-trivial PR diffs:

   ```bash
   uv run --locked coverage xml -q --fail-under=0 -o .cache/coverage.xml
   uv run --locked diff-cover .cache/coverage.xml \
     --branch-coverage --compare-branch=<base> --include-untracked \
     --format markdown:.cache/diff-cover.md --fail-under=90
   ```

   Omit `--fail-under=90` for a non-blocking PR summary (`if [ -f .cache/diff-cover.md ]; then cat .cache/diff-cover.md >> "$GITHUB_STEP_SUMMARY"; fi`; see [github/ci-cd](../../../github/references/ci-cd/GUIDE.md#principles)). Escalate along the [verification ladder](references/property-tests.md#verification-ladder) (`hypothesis`, `schemathesis`, scoped [mutation probes](#mutation-tests)) on high-risk logic. Keep test suites proportional (watch for > 1.5x test/source ratios caused by mirrored internal-helper assertions).

## Gotchas

- **Hand-checked expectations**: use literal expected values (never recomputed by the system under test), assert observable behavior rather than source text or wording constants, and type-check mocks via `create_autospec(..., spec_set=True)` or `AsyncMock` for `async def` collaborators (never un-specced `MagicMock()`).
- **Real collaborators first**: use real parsers, temp dirs, SQLite/in-memory stores, and `MockTransport`; fake only paid, destructive, slow, or flaky external systems behind narrow owned `Protocol` interfaces.
- **Order-independent & hermetic**: `pytest-randomly` catches shared-state coupling on every run (`--randomly-seed=<N>` replays failures); explicitly `chmod` temp dirs/files in permission-sensitive tests (never assume `umask 0022` over `0002`), keep ephemeral tool caches (`UV_CACHE_DIR`, `DPRINT_CACHE_DIR`) per-worker under `tmp_path_factory.getbasetemp()` under `xdist` to avoid concurrent cold-cache races, and synchronize concurrency/async tests on explicit `Barrier`/`Event` primitives rather than `sleep()`.
- **Sub-minute unit suites**: avoid sleeps, live network calls, and repeated cold subprocesses in unit tests; keep BDD and Docker integration tests in separate tasks.
- **Why-only test comments**: record non-obvious invariants or stub constraints, never bulleted inventories of assertions below (they drift on edits).

## References & Docs

- [pytest craft & domain recipes](references/pytest.md) · [Property tests](references/property-tests.md) · [BDD & stakeholder reports](references/bdd.md) (opt-in) · [pytest changelog](https://docs.pytest.org/en/stable/changelog.html) · [mise](../../../mise/SKILL.md).

## Mutation Tests

Run scoped `mutmut` probes on security, money, or data-loss boundaries — never as a routine gate or score target:

1. Isolate in a disposable [git worktree](../../../git-delivery/references/git-worktree/GUIDE.md) or scratch copy (`mutmut` writes `mutants/`).
1. Configure `[tool.mutmut]` with `source_paths = ["src/"]`, `only_mutate = ["src/<package>/<module>.py"]`, and `pytest_add_cli_args_test_selection = ["tests/test_<module>.py"]`, then run `uv run --with 'mutmut==<version>' mutmut run --max-children 2`, `mutmut results`, and `mutmut show <mutant>`.
1. Add red-capable tests in the real repo for surviving boundary, boolean, or call mutations (ignore message-string or equivalent mutants unless wording is contractual) ([mutmut](https://mutmut.readthedocs.io/en/latest/) · [changelog](https://github.com/boxed/mutmut/blob/main/HISTORY.rst)).
