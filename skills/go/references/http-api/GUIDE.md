---
name: http-api
description: "Build Go HTTP APIs and outbound clients with ServeMux, huma/v2, explicit timeouts, SSRF pinning, body caps, and graceful drain."
---

# Go HTTP APIs & Outbound Clients

Use `net/http` `ServeMux` by default, adding `danielgtaylor/huma/v2` (`humago`) for typed OpenAPI 3.1 and RFC 9457 APIs ([api-design](../../../engineering/references/api-design.md)).

Reach for `go-chi/chi/v5` (`humachi`) only when an API needs deeply nested route groups with per-group middleware stacks.

## Server Workflow

### 1. Wire dependencies and templates

- Wire `runServer` from root `cli.Command.Action` with `HOST`, `PORT`, and `ENVIRONMENT` via `cli.EnvVars(...)` ([cli](../cli/GUIDE.md)), adding `serve` only alongside other verbs.
- Copy [main.go.template](templates/main.go.template), [server.go.template](templates/server.go.template), [server_test.go.template](templates/server_test.go.template), [env.example](templates/env.example), and [lib.go.template](../foundation/templates/lib.go.template).

```bash
go get github.com/danielgtaylor/huma/v2@<version> github.com/urfave/cli/v3@<version>
```

### 2. Harden server bounds and errors

- Set `ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `IdleTimeout`, and `MaxHeaderBytes` (`1 << 20`) on `&http.Server{...}` (never bare `http.ListenAndServe`).
- Configure `http.Protocols` (`SetHTTP1(true)` plus `SetUnencryptedHTTP2(true)` for Cloud Run/proxy `h2c`) and cap bodies with `http.MaxBytesReader`.
- Return RFC 9457 `application/problem+json` on `500` responses, logging structured details internally via `log/slog` without stack traces or SQL.
- Add `net/http.CrossOriginProtection` on cookie routes ([security-and-auth](../security-and-auth.md)) and `otelhttp` only when exporting traces ([observability](../observability.md)).

### 3. Test routes and OpenAPI offline

- Test handlers with `httptest.NewRequestWithContext(t.Context(), ...)` and `httptest.NewRecorder()` covering `/health`, errors, and `/openapi.json` (`3.1`).
- Snapshot `/openapi.json` when external clients consume the API to catch breaking drift.

## Server Gotchas

- **`ResponseWriter` `Unwrap()`**: Custom middleware writers must expose `Unwrap()` so `ResponseController`, `Flusher`, and deadlines work for SSE and MCP.
- **Shutdown order**: On `SIGTERM` or `SIGINT`, call `srv.Shutdown(shutdownCtx)` with a bounded timeout before closing DB pools and telemetry providers.
- **Wire tags (`omitzero` vs `omitempty`)**: With `encoding/json/v2`, pick `omitzero` for zero-value structs or booleans and `omitempty` for empty collections.

## Hardened Outbound Clients

Follow [engineering/api-design](../../../engineering/references/api-design.md#client-resilience-and-egress) for shared retry, pagination, and egress rules.

- **Explicit client and transport**: Never use `http.DefaultClient`, building a reusable transport with timeouts, pool limits, and `context.WithTimeout`.
- **Stdlib over thin SDKs**: Use `net/http` plus `encoding/json/v2` for 1 to 2 JSON endpoints so status codes and body caps stay explicit.
- **SSRF IP pinning**: Pin IPs in `Transport.DialContext` via `net/netip` and `Unmap()` against private, CGNAT, and NAT64 ranges, re-checking in `CheckRedirect`.
- **Context and close**: Build requests via `http.NewRequestWithContext`, check `resp.StatusCode`, and `defer resp.Body.Close()` immediately.
- **Bounded response reads**: Wrap `resp.Body` with `&io.LimitedReader{R: resp.Body, N: maxBytes + 1}` and reject `limited.N == 0`.
- **Cross-origin auth headers**: Go strips `Authorization` across domains, so re-check custom auth headers in `CheckRedirect` before forwarding.
- **Offline client tests**: Use `httptest.NewServer` in `package <pkg>_test` to test headers, timeouts, `429` retries, oversized bodies, and malformed JSON.
