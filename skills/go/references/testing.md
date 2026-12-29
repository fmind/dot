---
name: testing
description: "Write Go tests with testing stdlib, go-cmp, gotestsum, -race, testing/synctest, fuzzing, and black-box acceptance suites."
---

# Go Testing & Black-Box Acceptance

Apply [engineering/testing](../../engineering/references/testing.md) for red-green-refactor, characterization, frozen tests, diff audits, and the proof ladder.

## Test Layers and Workflow

- **External `_test` packages first**: Prefer `package <pkg>_test` to test public contracts, reserving internal `package <pkg>` tests for small private algorithms.
- **Modern `testing` helpers**: Use `t.Parallel()`, `t.TempDir()`, `t.Chdir()`, `t.Setenv()`, `t.Cleanup()`, `t.Context()`, `t.Output()`, and `t.ArtifactDir()`.
- **Artifact and output capture**: Use `t.Output()` for test-scoped `slog` diagnostics and `t.ArtifactDir()` to keep failure artifacts under `go test -artifacts`.
- **Deterministic clocks (`testing/synctest`)**: Test timers, retries, and cancellation inside `synctest.Test` with `t.Context()` instead of `time.Sleep()`.
- **Work counters over wall-clock gates**: Assert deterministic counters or `testing.B` benchmarks instead of fixed duration budgets under `-race`.

```bash
gotestsum --format pkgname --format-hide-empty-pkg -- -race -count=1 -shuffle=on ./...
go test -race -count=1 -run TestName ./pkg
go test -race -count=5 -shuffle=on ./pkg
go test -fuzz=FuzzParse -fuzztime=30s ./...
```

## Assertions, Collaborators, and Fuzzing

- **Stdlib `testing` + `google/go-cmp`**: Use `cmp.Diff(want, got)` in `_test.go` only (apps/CLIs, never runtime code), formatting `Func(%v) mismatch (-want +got):\n%s`.
- **Zero-dep public libraries**: Prefer `slices.Equal`, `maps.Equal`, and `reflect.DeepEqual` over `go-cmp` or `testify` so downstream `go.mod` graphs stay minimal.
- **Fakes and real collaborators**: Use lightweight fakes, real `os.Root`, temp SQLite DBs, and `httptest.NewServer` (Beyoncé Rule per [SWE at Google](https://abseil.io/resources/swe-book)).
- **Table-driven tests and fuzzing**: Name `t.Run(tc.name, ...)` rows across happy, boundary, and error paths, committing crash inputs under `testdata/fuzz/` for replay.
- **CI output and flakes**: Pass `--junitfile tmp/junit.xml` when needed, and never silence flakes with retries or sleeps.

## Black-Box Acceptance and `go-claims`

- **CLIs**: Build into `t.TempDir()`, run via `exec.CommandContext` with clean `cmd.Env`, and assert stdout, stderr, exit code, and disk effects.
- **CLI coverage**: Use `dot tool go covcheck` only in `~/brain/*`, and `tools/covcheck` or `go tool uai covcheck --claims` in standalone repos.
- **Architecture boundaries (`architecture_test.go`)**: Enforce package layering with a stdlib `go/parser` import-DAG test (`TestPackageImportDAG`) and zero deps.
- **HTTP and Web UIs**: Mount `NewHandler(...)` behind `httptest.NewServer` or `NewRecorder` to verify RFC 9457, `CrossOriginProtection`, HTML, and `/static/` headers.
- **MCP servers**: Test in-process via `mcp.NewInMemoryTransports()` and over a real stdio child via `mcp.CommandTransport`.
- **Databases**: Test real `modernc.org/sqlite` temp files (reopen and WAL contention), gating Postgres `testcontainers-go` tests behind `//go:build integration`.
- **Living context**: Hand-author `claims/CONTEXT.md` matching [spec](../../docs/references/spec/GUIDE.md), pairing happy paths with refusal and malformed-input literals.
- **`go-claims` wiring**: Add `claim_<domain>_test.go` in `package <pkg>_test` using `claims.Module`, `claims.Spec`, `claims.Todo`, and `claims.Mask`.
- **Claim test isolation**: Call `c.*` instead of outer `t.*` so `Todo` isolation and `<tmp>/` scrubbing work cleanly.

```toml
[tasks.claims]
description = "Regenerate living specifications under claims/"
env.TZ = "UTC"
run = "go tool go-claims generate -race ./..."

[tasks.test]
description = "Run offline tests and verify claims/ drift in one pass"
env.TZ = "UTC"
run = "gotestsum --format pkgname --format-hide-empty-pkg --raw-command -- go tool go-claims check -test-json -race ./... -- -shuffle=on"
```
