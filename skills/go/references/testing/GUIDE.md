---
name: testing
description: "Write Go tests with testing stdlib, go-cmp, gotestsum, -race, testing/synctest, fuzzing, and black-box acceptance suites."
---

# Go Testing

Prove every behavior change test-first (red -> green -> refactor) using fast, hermetic tests run via gotestsum with `-race` and `-shuffle=on` enabled.

Shared red-green-refactor, characterization, diff-audit, operational-edge, and verification-ladder rules live in [engineering/testing](../../../engineering/references/testing.md).

## Test Layers

- **Unit and contract tests (`package <pkg>_test`)**: Prefer external `_test` packages to enforce public-API testing, keeping internal `package <pkg>` tests strictly for small private algorithms.
- **Black-box acceptance tests ([acceptance](references/acceptance.md))**: Default on CLIs, HTTP APIs, web UIs, and MCP servers using real binaries in `t.TempDir()`, `httptest.NewServer`, or in-memory MCP transports.

## Workflow

### 1. Red -> green -> refactor

- Write the failing test first and confirm assertion-level failure (not a compile error) before editing production code.
- Freeze tests during implementation, write minimal code to pass, refactor cleanly, and audit `git diff -- '*_test.go'` before claiming green.

### 2. Run with `-race` and deterministic clocks

- Use `t.Parallel()`, `t.TempDir()`, `t.Chdir()`, `t.Setenv()`, `t.Cleanup()`, `t.Context()`, `t.Output()`, and `t.ArtifactDir()`, running the full suite via `mise run test`.
- Prefer `t.Chdir()` over manual `os.Chdir` cleanup (incompatible with `t.Parallel()`).
- Use `t.Output()` for streaming test-scoped `slog` or command diagnostics, and `t.ArtifactDir()` for preserving failure artifacts under `go test -artifacts`.
- Use focused `-run` loops during iteration, and stress new concurrent or DB tests with `-count=5 -shuffle=on`.
- Run `testing/synctest` for timers, retries, and concurrent cancellation instead of `time.Sleep()`, and assert deterministic work counters or `testing.B` benchmarks instead of wall-clock budgets under `-race`.

```bash
gotestsum --format pkgname --format-hide-empty-pkg -- -race -count=1 -shuffle=on ./...
# focused loop and concurrent stress check:
go test -race -count=1 -run TestName ./pkg
go test -race -count=5 -shuffle=on ./pkg
# coverage-guided fuzzing for parsers and decoders:
go test -fuzz=FuzzParse -fuzztime=30s ./...
```

## Defaults & Gotchas

### Assertions and dependencies

- **Stdlib `testing` + `google/go-cmp` default**: Use `t.Fatalf`/`t.Errorf` and Google's canonical `cmp.Diff(want, got)` format in apps and CLIs without bloated mocking frameworks.
- **Zero-dep public libraries**: Prefer stdlib assertions (`slices.Equal`, `maps.Equal`, `reflect.DeepEqual`) over `google/go-cmp` whenever it keeps a reusable library's `go.mod` completely dependency-free.
- **Canonical diff output**: `t.Errorf("Func(%v) mismatch (-want +got):\n%s", in, diff)`.
- **Fakes over mocks**: Prefer lightweight working fakes over expectation mocks. Apply the Beyoncé Rule so every behavior or migration that matters is protected by automated CI tests per [Software Engineering at Google](https://abseil.io/resources/swe-book).
- **Keep `stretchr/testify` opt-in on apps only**: Avoid adding `testify` to public libraries so downstream `go.mod` graphs stay minimal.
- **Real collaborators**: Use real `os.Root`, temp SQLite DBs, `httptest.NewServer`, and `testcontainers-go` (behind `//go:build integration`) instead of mocking internals.

### Table tests, fuzzing, and specs

- **Table-driven tests**: Name cases clearly, use `t.Run(tc.name, ...)`, and include happy-path, boundary, and error-path rows.
- **Permanent fuzz regressions**: Commit any crash inputs discovered under `testdata/fuzz/` so future `go test` runs replay them automatically.
- **Acceptance specs (`go-claims`)**: Pair stdlib `-fuzz` (`testing.F`) for invariants (round-trips, diffs, parsers) with `github.com/fmind/go-claims` on `package <pkg>_test` ([acceptance](references/acceptance.md)).
- **Black-box binary coverage (`GOCOVERDIR`)**: Compile acceptance binaries with `go build -cover` and run suites with `GOCOVERDIR=<dir>`.
- **Merge coverage data**: Merge reports via `go tool covdata` to measure real CLI coverage without importing internals.
- **Optional JUnit and flake replay**: Pass `--junitfile tmp/junit.xml` in CI when needed, and never silence flakes with retries or sleeps.

## Documentation

- [testing package](https://pkg.go.dev/testing)
- [testing/synctest](https://pkg.go.dev/testing/synctest)
- [acceptance](references/acceptance.md)
