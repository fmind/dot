---
name: testing
description: "Write Go tests with testing stdlib, go-cmp, gotestsum, -race, testing/synctest, fuzzing, and black-box acceptance suites."
---

# Go Testing

Prove every behavior change test-first (red -> green -> refactor) using fast, hermetic tests run via `gotestsum` with `-race` and `-shuffle=on` enabled.

Shared red-green-refactor, characterization, diff-audit, operational-edge, and verification-ladder rules live in [engineering/testing](../../../engineering/references/testing.md).

## Test Layers

- **Unit and contract tests (`<file>_test.go` in `package <pkg>_test`)**: Prefer external `_test` packages so Go's compiler enforces public-API testing; keep internal white-box tests (`package <pkg>`) strictly for small private algorithms.
- **Black-box acceptance tests ([acceptance](references/acceptance.md))**: Default on CLIs, HTTP APIs, web UIs, and MCP servers using real compiled binaries in `t.TempDir()`, `httptest.NewServer`, or in-memory MCP transports.

## Workflow

### 1. Red -> green -> refactor

- Write the failing test first and confirm assertion-level failure (not a compile error) before editing production code.
- Freeze tests during implementation, write minimal code to pass, refactor cleanly, and audit `git diff -- '*_test.go'` before claiming green.

### 2. Run with `-race` and deterministic clocks

- Execute `gotestsum --format pkgname --format-hide-empty-pkg -- -race -count=1 -shuffle=on ./...` (`mise run test`) and use `t.Parallel()`, `t.TempDir()`, `t.Setenv()`, `t.Cleanup()`, and `t.Context()`.
- Run token-efficient focused loops (`go test -race -count=1 -run TestName ./pkg`) during iteration, and stress new concurrent or DB tests with `go test -race -count=5 -shuffle=on ./pkg`.
- Run `testing/synctest` for timers, retries, and concurrent cancellation instead of `time.Sleep()`.

```bash
gotestsum --format pkgname --format-hide-empty-pkg -- -race -count=1 -shuffle=on ./...
# coverage-guided fuzzing for parsers and decoders:
go test -fuzz=FuzzParse -fuzztime=30s ./...
```

## Defaults & Gotchas

### Assertions and dependencies

- **Stdlib `testing` + `google/go-cmp` default**: Use `t.Fatalf`/`t.Errorf` and `cmp.Diff(want, got)` for deep structural comparisons with zero bloated mocking frameworks.
- **Keep `stretchr/testify` opt-in on apps only**: Avoid adding `testify` to public libraries so downstream `go.mod` graphs stay minimal.
- **Real collaborators**: Use real `os.Root`, temp SQLite DBs, `httptest.NewServer`, and `testcontainers-go` (isolated behind build tag `//go:build integration`) instead of mocking internals.

### Table tests, fuzzing, and mutation

- **Table-driven tests**: Name cases clearly, use `t.Run(tc.name, ...)`, and include happy-path, boundary, and error-path rows.
- **Permanent fuzz regressions**: Commit any crash inputs discovered under `testdata/fuzz/` so future `go test` runs replay them automatically.
- **Property tests and `go-claims`**: Add `pgregory.net/rapid` optionally alongside stdlib `-fuzz` for stateful invariants, and layer `github.com/fmind/go-claims` on `package <pkg>_test` for black-box specs ([acceptance](references/acceptance.md)).
- **Optional JUnit and flake replay**: Pass `--junitfile tmp/junit.xml` in CI when needed, and never silence flakes with retries or sleeps.

## Documentation

- [testing package](https://pkg.go.dev/testing)
- [testing/synctest](https://pkg.go.dev/testing/synctest)
- [google/go-cmp](https://pkg.go.dev/github.com/google/go-cmp/cmp)
- [gotestsum](https://github.com/gotestyourself/gotestsum)
- [Go fuzzing](https://go.dev/doc/security/fuzz/)
- Companion guides: [engineering/testing](../../../engineering/references/testing.md), [acceptance](references/acceptance.md), [concurrency](../concurrency.md), [performance](../performance.md).
