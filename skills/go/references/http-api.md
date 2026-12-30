---
name: http-api
description: "Build Go HTTP APIs and clients with ServeMux, opt-in huma/v2, auth/security, slog/OTel, and graceful drain."
---

# Go HTTP APIs, Auth, Telemetry & Clients

Default to stdlib `net/http` `ServeMux` with RFC 9457 JSON errors per [api-design](../../engineering/references/api-design.md).

Add `github.com/danielgtaylor/huma/v2` (`humago`) when an API needs typed OpenAPI 3.1 generation and schema validation.

## Server Workflow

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
- Custom `http.ResponseWriter` wrappers must implement `Unwrap()` so `http.ResponseController` works.
- Clear `WriteTimeout` via `SetWriteDeadline(time.Time{})` on SSE or MCP streams.
- On `SIGTERM`/`SIGINT`, call `srv.Shutdown(shutdownCtx)` before closing DB pools and telemetry providers.
- Test `/health`, RFC 9457 errors, security headers, and JSON contracts offline with `httptest.NewTestServer(t, handler)` or `httptest.NewRecorder()`.
- Containerize with [Dockerfile.go](../../infra/templates/Dockerfile.go) and deploy via [gcloud/cloud-run](../../gcloud/references/cloud-run/GUIDE.md).

## Security & Authentication

Apply shared auth, cookie, CSP, and SSRF rules from [engineering/web-security](../../engineering/references/web-security.md):

- **CSRF**: Wrap cookie-authenticated mutations with `http.NewCrossOriginProtection()`.
- **Uploads**: Confine uploaded files inside `os.Root` with `filepath.Base` and `http.DetectContentType`.
- **OIDC**: Verify OIDC via `coreos/go-oidc/v3` (or `google.golang.org/api/idtoken.Validate` on Cloud Run/Tasks).
- **JWT**: Pin algorithms in `golang-jwt/jwt/v5` with `jwt.WithValidMethods([]string{"RS256"})`.
- **Passwords**: Hash passwords with `golang.org/x/crypto/argon2` (Argon2id + `crypto/rand` salt + `crypto/subtle.ConstantTimeCompare`).
- **Webhooks**: Check raw-body HMAC-SHA256 signatures with `hmac.Equal`.
- **Proxies**: Use `httputil.ReverseProxy.Rewrite` instead of `Director`.

## Structured Logging & Opt-In OpenTelemetry

- **Startup `log/slog`**: Use `slog.NewTextHandler` in development and `slog.NewJSONHandler` in production, both on `os.Stderr`.
- **Cloud Logging fields**: Map top-level `level` -> `severity` (`Warn` -> `WARNING`) and `msg` -> `message` in `ReplaceAttr`.
- **Library and test safety**: Never call `slog.SetDefault` in libraries, passing `slog.New(slog.DiscardHandler)` in unit tests.
- **Opt-in OTel**: Wire `go.opentelemetry.io/otel` + `otlptracehttp` + `otelhttp` only when `OTEL_EXPORTER_OTLP_ENDPOINT` is set.
- **OTel attributes**: Set `attribute.String("service.name", name)` to avoid pinned `semconv/v1.x` minor churn, and flush `tp.Shutdown(ctx)` on drain.

```go
slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{
	Level: slog.LevelInfo,
	ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
		if len(groups) != 0 {
			return a
		}
		switch a.Key {
		case slog.LevelKey:
			a.Key = "severity"
			if lvl, ok := a.Value.Any().(slog.Level); ok && lvl == slog.LevelWarn {
				a.Value = slog.StringValue("WARNING")
			}
		case slog.MessageKey:
			a.Key = "message"
		}
		return a
	},
}))
```

## Hardened Outbound Clients

- **Explicit transport**: Never use `http.DefaultClient`. Construct an explicit `*http.Client` and `*http.Transport` with timeouts and pool limits.
- **Context-bound requests**: Always build outbound requests with `http.NewRequestWithContext`.
- **SSRF IP pinning**: Validate resolved IPs before dialing in `Transport.DialContext` using `net/netip`.
- **Blocked ranges and redirects**: Reject `Unmap()`/zone escapes, RFC 6890, CGNAT, NAT64, and metadata IPs, and re-check `CheckRedirect`.
- **Bounded reads**: Always `defer resp.Body.Close()` and cap reads via `&io.LimitedReader{R: resp.Body, N: maxBytes + 1}`.
- **Redirect auth**: Re-check custom auth headers across redirects.
