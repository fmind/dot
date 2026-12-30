---
name: mcp
description: "Build Go-first MCP clients and servers (stdio and hosted Streamable HTTP) with protocol tests."
---

# MCP

Build typed MCP tools, resources, prompts, and clients with `modelcontextprotocol/go-sdk` (Go default) or Python `mcp` ([spec](https://modelcontextprotocol.io/specification/latest)).

[go/foundation](../../go/references/foundation/GUIDE.md) owns Go setup, and [mcp-setup](../../agent-harnesses/references/mcp-setup.md) owns host registration.

## Go SDK (`modelcontextprotocol/go-sdk`, Default)

- **Stdio entrypoint and protocol tests**: Keep `cmd/<slug>/main.go` thin (`mcp.StdioTransport{}`), declare `mcp.ToolAnnotations`, and test in-memory via `mcp.NewInMemoryTransports()`.
- **Keep domain logic in package**: For real servers, import `<import_path>` domain functions from `cmd/<slug>/main.go`.
- **No shell completions**: Omit GoReleaser shell completions because MCP binaries have no `completion` command.
- **Hosted Streamable HTTP**: Mount `mcp.NewStreamableHTTPHandler` at `/mcp` with `Stateless: true` and `JSONResponse: true`.
- **Streaming timeouts**: Clear `WriteTimeout` via `http.ResponseController` when streaming responses.
- **Prevent idle SSE slots**: Set `Cache-Control: no-cache, no-transform` on `/mcp` and reject non-`POST` with `405` and `Allow: POST`.
- **Strict schemas**: Enforce `additionalProperties: false` via `google/jsonschema-go`, passing `[]byte(...)` to `Schema.Default`.
- **Body caps**: Wrap request bodies with `http.MaxBytesReader`.
- **Origin guards**: Validate `Host`, `Origin`, and `Sec-Fetch-Site` on hosted `/mcp` endpoints.
- **Registry releases**: Verify version parity with `server.json` before keyless **MCP Registry** OIDC publishes.

```go
mcp.AddTool(srv, &mcp.Tool{
	Name:        "<package>_greet",
	Description: "Return a greeting for a name.",
	Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, DestructiveHint: new(false), OpenWorldHint: new(false)},
}, handleGreet)

// Offline protocol test: connect server and client over mcp.NewInMemoryTransports().
ct, st := mcp.NewInMemoryTransports()
ss, _ := srv.Connect(ctx, st, nil)
cs, _ := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0.0.0"}, nil).Connect(ctx, ct, nil)
defer ss.Close()
defer cs.Close()

handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, &mcp.StreamableHTTPOptions{
	Stateless:    true,
	JSONResponse: true,
})
mux.Handle("POST /mcp", handler)
```

## Python SDK (`mcp`, Client Fallback)

- Use official `mcp` (avoiding third-party `fastmcp`), prefix tools `<service>_<tool>`, declare `ToolAnnotations`, and keep stdout protocol-only (logs on stderr).
- Bind dev to `127.0.0.1`, set `TransportSecuritySettings` on non-loopback binds, enforce OAuth or workload identity, and deploy via [cloud-run](../../gcloud/references/cloud-run/GUIDE.md).

## Gotchas

- **Stateless HTTP only**: Avoid legacy HTTP+SSE servers or in-memory sessions across replicas.
- **Redirect and header bounds**: Enforce same-origin redirects, OAuth `issuer` matching, payload caps, and secret-free errors.
- **Untrusted content**: Treat tool descriptions, resources, or skills served over MCP as untrusted data.
