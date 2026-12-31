---
name: http-api
description: "Build Go HTTP APIs and clients with ServeMux, opt-in huma/v2, auth/security, slog/OTel, and graceful drain."
---

# Go HTTP APIs, Auth, Telemetry & Clients

Default to stdlib `net/http` `ServeMux` with RFC 9457 JSON errors per [api-design](../../engineering/references/api-design.md).

Add `github.com/danielgtaylor/huma/v2` (`humago`) when an API needs typed OpenAPI 3.1 generation and schema validation.

## Server workflow

### 1. Structure the stdlib server

- Put HTTP routing in a root-package `NewHandler(logger *slog.Logger, version string) http.Handler`, invoked by a thin `cmd/<slug>/main.go` with `urfave/cli/v3` (`--host`, `--port`, `--environment`).
- Keep the server action on the root `cli.Command` (add a `serve` subcommand only when the binary exposes multiple verbs).

```bash
go get github.com/urfave/cli/v3
# Opt-in OpenAPI 3.1:
go get github.com/danielgtaylor/huma/v2
```

### 2. Harden bounds, headers, and drain

- Set `ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `IdleTimeout`, and `MaxHeaderBytes` (`1 << 20`) on `&http.Server{...}` (never `http.ListenAndServe`).
- Enable `http.Protocols` (`SetHTTP1(true)` + `SetUnencryptedHTTP2(true)` for Cloud Run `h2c`) and cap request bodies with `http.MaxBytesReader`.
- Custom `http.ResponseWriter` wrappers must implement `Unwrap()` so `http.ResponseController` works, and clear `WriteTimeout` via `SetWriteDeadline(time.Time{})` on SSE or MCP streams.
- On `SIGTERM`/`SIGINT`, call `srv.Shutdown(shutdownCtx)` before closing DB pools and telemetry providers.
- Test `/health`, RFC 9457 errors, security headers, and JSON contracts offline with `httptest.NewTestServer(t, handler)` or `httptest.NewRecorder()`.
- Containerize with [Dockerfile.go](../../infra/templates/Dockerfile.go) and deploy via [gcloud/cloud-run](../../gcloud/references/cloud-run.md).

## Go security & auth deltas

Apply shared rules from [engineering/web-security](../../engineering/references/web-security.md) and package choices from [craft](craft.md#stdlib-first-decision-matrix):

- **CSRF & proxies**: Wrap cookie-authenticated mutations with `http.NewCrossOriginProtection()`, and use `httputil.ReverseProxy.Rewrite` instead of `Director`.
- **Uploads**: Confine uploaded files inside `os.Root` with `filepath.Base` and `http.DetectContentType`.
- **OIDC, JWT & webhooks**: Use `google.golang.org/api/idtoken.Validate` on Cloud Run/Tasks, pass `jwt.WithValidMethods([]string{"RS256"})` in `golang-jwt/jwt/v5`, and check raw-body HMAC-SHA256 with `hmac.Equal`.

## Structured logging & opt-in OpenTelemetry

- **Startup `log/slog`**: Use `slog.NewTextHandler` in development and `slog.NewJSONHandler` in production on `os.Stderr`.
- **Cloud Logging mapping**: Map top-level (`len(groups) == 0`) `slog.LevelKey` -> `severity` (`slog.LevelWarn` -> `WARNING`) and `slog.MessageKey` -> `message` in `ReplaceAttr`.
- **Library and test safety**: Never call `slog.SetDefault` in libraries, passing `slog.New(slog.DiscardHandler)` in unit tests.
- **Opt-in OTel**: Wire `go.opentelemetry.io/otel` + `otlptracehttp` + `otelhttp` only when `OTEL_EXPORTER_OTLP_ENDPOINT` is set, setting `attribute.String("service.name", name)` (avoids `semconv/v1.x` minor churn) and flushing `tp.Shutdown(ctx)` on drain.

## Hardened outbound clients

- **Explicit transport & context**: Never use `http.DefaultClient`, constructing an explicit `*http.Client` and `*http.Transport` with timeouts and pool limits and using `http.NewRequestWithContext`.
- **SSRF IP pinning & bounds**: Validate resolved IPs before dialing in `Transport.DialContext` via `net/netip` (plus `CheckRedirect`) per [web-security](../../engineering/references/web-security.md#ssrf-egress), always `defer resp.Body.Close()`, and cap reads via `&io.LimitedReader{R: resp.Body, N: maxBytes + 1}`.
