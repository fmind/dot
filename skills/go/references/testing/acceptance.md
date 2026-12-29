# Black-Box Acceptance Tests in Go

Verify public contracts across real process, HTTP, or protocol boundaries in `package <pkg>_test` without importing internal packages or mocking domain logic.

## Patterns by Surface

- **CLIs**: Build the binary into `t.TempDir()`, tracking black-box coverage with `dot tool go covcheck` (or `go build -cover` with `GOCOVERDIR` and `go tool covdata`).
- **CLI assertions**: Run via `exec.CommandContext` with clean `cmd.Env`, and assert stdout, stderr, exit code, and filesystem effects without `init()` globals.
- **HTTP APIs and Web UIs**: Mount `NewHandler(...)` behind `httptest.NewServer` or `httptest.NewRecorder`. Verify status codes, RFC 9457 bodies, `CrossOriginProtection` refusals, HTML fragments, and `/static/` headers.
- **MCP servers**: Test both in-process via `mcp.NewInMemoryTransports()` and over a real stdio child process via `mcp.CommandTransport`.
- **Databases**: Test real `modernc.org/sqlite` temp files (including reopen and WAL contention) and gate Docker Postgres tests behind `//go:build integration` with `testcontainers-go`.

## Living Context and `go-claims`

- Record agreed system boundaries, non-goals, and cross-test assumptions in a hand-written `claims/CONTEXT.md` matching [spec](../../../docs/references/spec/GUIDE.md).
- Pair every happy-path test with a refusal, malformed-input, or fail-closed boundary test using literal expected values.
- Layer `github.com/fmind/go-claims` on `package <pkg>_test` for deterministic Markdown (`claims/*.md`) and JSON (`claims/json/*.json`) reporting without changing test isolation.
- Put claim tests in `claim_<domain>_test.go` using `claims.Module`, `claims.Spec`, `claims.Todo`, and `claims.Mask`, calling `c.*` rather than outer `t.*` for `Todo` isolation and `<tmp>/` scrubbing.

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
