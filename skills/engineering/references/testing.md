---
name: testing
description: "Apply red-green-refactor, frozen checkpoints, literal expectations, real collaborators, multi-seed stress, and the verification ladder."
---

# Testing Discipline

Prove behavior changes with fast, hermetic, honest tests that catch real regressions without mocking away boundaries or padding coverage.

## Red-Green-Refactor and Diff Audits

- **Prove assertion-level red first**: Write the failing test before production code and verify a behavioral assertion fails rather than a compile or import error.
- **Characterize legacy code first**: Capture existing observable behavior with green characterization tests before refactoring untested code.
- **Freeze tests during implementation**: Keep test assertions untouched while implementing, then refactor cleanly while staying green.
- **Audit test diffs before claiming green**: Inspect `git diff` on tests to ensure no weakened assertions, skips, or broadened ignores crept in.

## Honest Assertions and Real Collaborators

- **Literal expectations**: Assert hand-checked literals on public observable behavior, never values recomputed by the system under test or private source text.
- **Why-only test comments**: Record non-obvious invariants or stub constraints instead of narrating assertion lists.
- **Real collaborators first**: Use real parsers, temp directories, embedded DBs, and local HTTP test servers, faking only paid, destructive, slow, or flaky externals behind narrow interfaces.
- **Stateful I/O edges**: Exercise lock contention, persistence across reopen, and advancing fake clocks on stateful storage and retry boundaries.

## Determinism and Token-Efficient Loops

- **Order independence**: Run suites with shuffled ordering via `pytest-randomly` or `go test -shuffle=on` to expose hidden shared state.
- **Multi-seed stress**: Re-run new concurrent, async, database, or browser tests across 5 fresh seeds before claiming green.
- **Hermetic sync and permissions**: Set temp directory permissions explicitly instead of assuming umask, and synchronize concurrent tests with barriers, events, or virtual clocks rather than sleeps.
- **No wall-clock complexity gates**: Prove algorithmic or amplification bounds with deterministic work counters or benchmarks instead of fixed duration thresholds that flake under sanitizers or busy CI runners.
- **Compact fast loops**: Iterate on a targeted test file or filter with concise failure output before running the full gate.

## Verification Ladder and Coverage

- **Escalate proportionally**: Combine unit tests with property/fuzz checks, black-box acceptance specs (`pytest-claims` or `go-claims`), and scoped mutation probes on security, money, or data-loss boundaries.
- **Keep coverage floors opt-in**: Skip mandatory global coverage thresholds that incentivize padding, watching test-to-source ratios for over-coupled internal assertions.

### Proof ladder

- Claim only the highest proven rung (`source-ready` -> `local-green` -> `exact-head-CI` -> `runtime-proven` -> `deployed` -> `release-published`) with artifact ID, environment, command, and timestamp.

## Documentation

- [python/testing](../../python/references/testing/GUIDE.md)
- [go/testing](../../go/references/testing/GUIDE.md)
- [spec](../../docs/references/spec/GUIDE.md)
