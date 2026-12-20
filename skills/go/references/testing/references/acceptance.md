# Black-Box Acceptance Tests in Go

Verify public contracts across real process, HTTP, or protocol boundaries in `package <pkg>_test` without importing internal packages or mocking domain logic.

## Patterns by Surface

- **CLIs**: Build the real binary once into `t.TempDir()` (`go build -o bin .`), invoke via `exec.CommandContext(t.Context(), bin, args...)` with clean `cmd.Env`, and assert stdout, stderr, exit code, and filesystem side effects (never `init()` globals).
- **HTTP APIs and Web UIs**: Mount the real `NewHandler(...)` behind `httptest.NewServer` (or `httptest.NewRecorder` for warm in-process checks), exercising status codes, RFC 9457 error bodies, `CrossOriginProtection` refusals, HTML fragments, and embedded `/static/` cache headers.
- **MCP servers**: Test both in-process via `mcp.NewInMemoryTransports()` and once over a real stdio child process (`mcp.CommandTransport`).
- **Databases**: Test real `modernc.org/sqlite` temp files (including reopen persistence and WAL contention) and gate Docker Postgres tests behind `//go:build integration` with `testcontainers-go`.

## Living Context and `go-claims`

- Record agreed system boundaries, non-goals, and cross-test assumptions in a hand-written `claims/CONTEXT.md` (matching the workflow in [spec](../../../../spec/SKILL.md)).
- Pair every happy-path acceptance test with at least one refusal, malformed-input, or fail-closed boundary test, using literal expected values rather than recomputing them with code under test.
- Run with `-shuffle=on` to catch hidden ordering coupling, and layer `github.com/fmind/go-claims` (the Go counterpart to `pytest-claims`) for deterministic Markdown (`claims/*.md`) and JSON (`claims/json/*.json`) reporting on top of `package <pkg>_test` without changing test isolation.
