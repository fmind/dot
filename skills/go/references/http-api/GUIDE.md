---
name: http-api
description: "Build Go HTTP APIs with net/http ServeMux, chi/v5, huma/v2 OpenAPI 3.1/RFC 9457, urfave/cli/v3 serve, and graceful drain."
---

# Go HTTP & OpenAPI Services

Use `net/http` `ServeMux` (Go 1.22+ method and path-value patterns) for simple internal services, and `go-chi/chi/v5` + `danielgtaylor/huma/v2` (`humachi`) when exposing typed REST APIs requiring automatic OpenAPI 3.1 schemas and RFC 9457 Problem Details ([api-design](../../../engineering/references/api-design.md)).

## Workflow

### 1. Add dependencies and wire `serve`

- Keep configuration unified in `urfave/cli/v3` (`HOST`, `PORT`, `ENVIRONMENT` via `Sources: cli.EnvVars(...)`, [cli](../cli/GUIDE.md)).
- Copy [main.go.template](templates/main.go.template), [server.go.template](templates/server.go.template), [server_test.go.template](templates/server_test.go.template), and [env.example](templates/env.example).

```bash
go get github.com/go-chi/chi/v5@latest github.com/danielgtaylor/huma/v2@latest github.com/urfave/cli/v3@latest
```

### 2. Harden server timeouts, bounds, and errors

- Always construct `&http.Server{...}` with explicit `ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, and `IdleTimeout`, and cap inbound bodies with `http.MaxBytesReader`.
- Never expose stack traces or raw SQL errors in `500` responses; emit RFC 9457 `application/problem+json` (Huma defaults to RFC 9457) and log structured details via `log/slog`.
- Add `net/http.CrossOriginProtection` on browser-facing cookie endpoints ([security-and-auth](../security-and-auth.md)) and `otelhttp` only when exporting traces ([observability](../observability.md)).

### 3. Test routes and OpenAPI offline

- Test handlers with `httptest.NewRequestWithContext(t.Context(), ...)` and `httptest.NewRecorder()` (no live sockets needed), asserting `/health`, happy paths, validation errors, and `/openapi.json` schema version `3.1`.
- Snapshot and diff `/openapi.json` in tests when external clients consume the API so breaking contract drift surfaces immediately.

## Gotchas

- **Default `http.Server` has no timeouts**: Never call bare `http.ListenAndServe` in production; Slowloris connections can hold goroutines indefinitely.
- **Shutdown order**: On `SIGTERM` or `SIGINT`, call `srv.Shutdown(shutdownCtx)` with a bounded timeout before closing DB pools and telemetry providers.
- **Wire tags (`omitzero` vs `omitempty`)**: With Go 1.27's `encoding/json/v2`, pick `omitzero` for zero-value structs/booleans and `omitempty` for empty collections against the OpenAPI contract.

## Documentation

- [Huma v2](https://huma.rocks/)
- [Chi v5](https://github.com/go-chi/chi)
- [net/http ServeMux](https://pkg.go.dev/net/http#ServeMux)
- Companion guides: [engineering/api-design](../../../engineering/references/api-design.md), [cli](../cli/GUIDE.md), [api-client](../api-client.md), [web-ui](../web-ui/GUIDE.md), [security-and-auth](../security-and-auth.md).
