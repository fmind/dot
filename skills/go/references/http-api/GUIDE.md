---
name: http-api
description: "Build Go HTTP APIs with net/http ServeMux, huma/v2 (humago) OpenAPI 3.1/RFC 9457, root urfave/cli/v3 wiring, and graceful drain."
---

# Go HTTP & OpenAPI Services

Use `net/http` `ServeMux` by default, adding `danielgtaylor/huma/v2` via `humago` when exposing typed REST APIs with OpenAPI 3.1 schemas and RFC 9457 Problem Details ([api-design](../../../engineering/references/api-design.md)).

Reach for `go-chi/chi/v5` (`humachi`) only when an API genuinely needs deeply nested route groups and per-group middleware stacks.

## Workflow

### 1. Add dependencies and wire the server

- Wire `runServer` directly from the root `cli.Command.Action` in [main.go.template](templates/main.go.template) with `HOST`, `PORT`, and `ENVIRONMENT` via `Sources: cli.EnvVars(...)` ([cli](../cli/GUIDE.md)).
- Add a `serve` subcommand only when combining the HTTP server with other CLI verbs such as `migrate`.
- Copy [main.go.template](templates/main.go.template), [server.go.template](templates/server.go.template), [server_test.go.template](templates/server_test.go.template), [env.example](templates/env.example), and [lib.go.template](../foundation/templates/lib.go.template) (defines `Greet`).

```bash
go get github.com/danielgtaylor/huma/v2@<version> github.com/urfave/cli/v3@<version>
```

### 2. Harden server timeouts, bounds, and errors

- Construct `&http.Server{...}` with explicit `ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `IdleTimeout`, and `MaxHeaderBytes` (`1 << 20`).
- Configure `http.Protocols` (`SetHTTP1(true)` + `SetUnencryptedHTTP2(true)` for Cloud Run/proxy `h2c`), and cap bodies with `http.MaxBytesReader`.
- Emit RFC 9457 `application/problem+json` on `500` responses (Huma default) and log structured details via `log/slog` instead of exposing stack traces or SQL errors.
- Add `net/http.CrossOriginProtection` on cookie endpoints ([security-and-auth](../security-and-auth.md)) and `otelhttp` only when exporting traces ([observability](../observability.md)).

### 3. Test routes and OpenAPI offline

- Test handlers with `httptest.NewRequestWithContext(t.Context(), ...)` and `httptest.NewRecorder()` to verify `/health`, happy paths, validation errors, and `/openapi.json` version `3.1`.
- Snapshot and diff `/openapi.json` in tests when external clients consume the API to catch breaking contract drift.

## Gotchas

- **Default `http.Server` has no timeouts**: Never call bare `http.ListenAndServe` in production because Slowloris connections can hold goroutines indefinitely.
- **Implement `Unwrap()` on `ResponseWriter` wrappers**: Custom middleware writers must expose `Unwrap() http.ResponseWriter`.
- **Preserve controller hooks**: Exposing `Unwrap()` lets `http.ResponseController`, `Flusher`, and deadlines work through middleware (critical for SSE and MCP streaming).
- **Shutdown order**: On `SIGTERM` or `SIGINT`, call `srv.Shutdown(shutdownCtx)` with a bounded timeout before closing DB pools and telemetry providers.
- **Wire tags (`omitzero` vs `omitempty`)**: With `encoding/json/v2`, pick `omitzero` for zero-value structs/booleans and `omitempty` for empty collections against the OpenAPI contract.

## Documentation

- [Huma v2](https://huma.rocks/)
- [net/http ServeMux](https://pkg.go.dev/net/http#ServeMux)
- [engineering/api-design](../../../engineering/references/api-design.md)
- [cli](../cli/GUIDE.md)
- [api-client](../api-client.md)
- [web-ui](../web-ui/GUIDE.md)
- [security-and-auth](../security-and-auth.md)
