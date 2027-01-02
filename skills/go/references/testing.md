---
name: testing
description: "Write Go tests, architecture DAG checks, and benchmarks with testing stdlib, go-cmp, -race, synctest, fuzzing, benchstat, and pprof."
---

# Go Testing, Benchmarks & Profiling

Apply [engineering/craft](../../engineering/references/craft.md#testing-discipline--proof-ladder) for real collaborators, literal expectations, and the proof ladder.

## Unit, concurrency & fuzz tests

- **External `_test` packages first**: Prefer `package <pkg>_test` for public contracts, reserving internal `package <pkg>` tests for small private algorithms.
- **Modern `testing` helpers**: Use `t.Parallel()`, `t.TempDir()`, `t.Chdir()`, `t.Setenv()`, `t.Cleanup()`, `t.Context()`, `t.Output()`, and `t.ArtifactDir()`.
- **Deterministic clocks**: Run timer, retry, and cancellation tests inside `synctest.Test` with `synctest.Sleep` and `t.Context()`.
- **Assertions**: Use `google/go-cmp` (`cmp.Diff(want, got)`) in `_test.go` only (never runtime code), or stdlib `slices.Equal`/`maps.Equal` in zero-dep public libraries.
- **Real collaborators**: Use real `os.Root`, temp SQLite DBs, `httptest.NewTestServer(t, handler)` (in-memory, `synctest`-safe), or `httptest.NewServer` for TCP sockets.
- **Table-driven tests and fuzzing**: Name `t.Run(tc.name, ...)` rows across happy, boundary, and error paths, committing crash inputs under `testdata/fuzz/`.
- **Acceptance recipes**: Compile CLIs into `t.TempDir()` and test HTTP APIs via `httptest` on `/health`, errors, and headers.
- **Workers and specs**: Test workers via deterministic cancel/idempotency suites, mapping executable acceptance claims 1-to-1 per [docs/spec](../../docs/references/spec.md).
- **Reproduce flakes**: Never hide flakes with sleeps or retries, rerunning concurrent suites with `-race -count=5 -shuffle=on`.
- **macOS FIFO waits**: Avoid `SetReadDeadline` on named pipes (unsupported on macOS), reading in a goroutine with `select` plus `time.NewTimer` and closing the FIFO on timeout.

```bash
go test -race -count=1 -shuffle=on -cover ./...
go test -race -count=1 -run TestName ./pkg
go test -race -count=5 -shuffle=on ./pkg
go test -fuzz=FuzzParse -fuzztime=30s ./...
```

## Architecture and layer tests

- **Enforce one-way package layers**: On repos adopting `go-claims`, declare layers, `ForbidDeps`, and `ForbidExternal` via `github.com/fmind/go-claims/packages` (`packages.Check`) in `claim_architecture_test.go` to emit `claims/diagrams/packages.md` automatically. Without `go-claims`, classify packages in `architecture_test.go`, parse non-test `.go` imports via `go/parser.ImportsOnly` and `filepath.WalkDir`, and fail `go test` on unclassified packages or upward/same-layer edges (relying on `.golangci.yml` `gochecknoinits` and `revive:deep-exit` for `init()` and `os.Exit` bans).
- **Drift-check the C3 Mermaid diagram**: Derive the deterministic transitive reduction of the verified internal import DAG (keeping edge `u -> v` only when no longer path `u -> ... -> v` exists, with a `visited` cycle guard), sort nodes by layer descending then path ascending, and assert exact equality against a `<!-- arch:layers:start -->` ... `<!-- arch:layers:end -->` `flowchart TB` block in `docs/architecture.md` per [docs/repository](../../docs/references/repository.md#architecture-doc-diagrams).
- **Stay fail-closed and zero-dep**: Normalize `\r\n`, require exactly one ordered marker pair, print the expected block on drift instead of mutating docs during tests, and prefer this stdlib AST test over third-party DOT generators (`goda`, `go-callvis`) that lack layer semantics and Mermaid output.

## Benchmarks & profiling

- **Micro-benchmarks**: Use `for b.Loop()` with `-benchmem` and compare `-count=10` runs statistically with `benchstat`.
- **External benchmarks**: Use [http-probing](../../engineering/references/http-probing.md) for CLI `hyperfine` and HTTP `oha`.
- **Profiles**: Capture CPU (`-cpuprofile=cpu.prof`) and heap (`-memprofile=mem.prof`) profiles.
- **Safe `pprof`**: Keep `net/http/pprof` strictly on loopback or authenticated admin ports.

```bash
go test -run='^$' -bench=. -benchmem -count=10 ./... > old.txt
go run golang.org/x/perf/cmd/benchstat@latest old.txt new.txt
go tool pprof -top -cum mem.prof
```
