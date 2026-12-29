---
name: testing
description: "Apply red-green-refactor, frozen checkpoints, literal expectations, real collaborators, multi-seed stress, and the verification ladder."
---

# Testing Discipline

Prove behavior changes with fast, hermetic tests that catch real regressions without mocking away boundaries or padding coverage.

## Red-Green-Refactor and Diff Audits

- **Red before green**: Confirm an assertion-level failure (not a compile or import error) before editing production code.
- **Characterize legacy code**: Lock in existing observable behavior with green tests before refactoring untested code.
- **Freeze and audit**: Keep test assertions untouched while implementing, then inspect `git diff` on tests for weakened assertions, skips, or broadened ignores.

## Honest Assertions and Real Collaborators

- **Literal expectations**: Assert hand-checked literals on public behavior, never recomputed production expressions or private source text.
- **Why-only comments**: Record non-obvious invariants or stub constraints instead of narrating assertions.
- **Real collaborators first**: Use real parsers, temp dirs, embedded DBs, and local HTTP servers, faking only paid, slow, or flaky externals.
- **Stateful I/O edges**: Cover lock contention, persistence across reopen, and advancing fake clocks on storage and retry boundaries.

## Determinism and Fast Loops

- **Order independence**: Run suites shuffled (`pytest-randomly` or `go test -shuffle=on`) to expose shared state.
- **Multi-seed stress**: Re-run new concurrent, async, database, or browser tests across 5 fresh seeds before claiming green.
- **Hermetic sync and permissions**: Set temp dir permissions explicitly and synchronize with barriers, events, or virtual clocks rather than sleeps.
- **No wall-clock gates**: Prove complexity or amplification bounds with deterministic work counters or benchmarks, never fixed duration thresholds.
- **Compact fast loops**: Iterate on a targeted test filter with concise failure output before running the full gate.

## Verification Ladder and Coverage

- **Escalate proportionally**: Add property/fuzz checks, acceptance specs (`pytest-claims` or `go-claims`), and mutation probes on high-risk boundaries.
- **Opt-in coverage floors**: Avoid mandatory global coverage floors that invite padding, watching test-to-source ratios for over-coupled assertions.

### Proof ladder

- Claim only the highest proven rung with artifact ID, environment, command, and timestamp.
- Rungs: `source-ready` -> `local-green` -> `exact-head-CI` -> `runtime-proven` -> `deployed` -> `release-published`.
