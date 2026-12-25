---
name: mcp
description: "MCP tool and context clients/servers, transports, schemas, and protocol tests."
---

# MCP

Build typed MCP tools, resources, prompts, and clients with `modelcontextprotocol/go-sdk` (Go default) or `mcp` Python SDK.

[go/foundation](../../../go/references/foundation/GUIDE.md) owns Go setup, [mcp-setup](../../../agent-harnesses/references/mcp-setup.md) owns host registration, and [A2A](../a2a.md) owns agent tasks.

## Go SDK (`modelcontextprotocol/go-sdk`, Default)

- **Stdio starter**: Pair [server.go.template](templates/server.go.template) and [test_protocol.go.template](templates/test_protocol.go.template) with [go/foundation](../../../go/references/foundation/GUIDE.md) for stdio and in-memory tests.
- **Hosted HTTP**: Add `mcp.NewStreamableHTTPHandler` at `/mcp` with `Stateless: true` and `JSONResponse: true` in `mcp.StreamableHTTPOptions`.
- **Prevent idle SSE slots**: Set `Cache-Control: no-cache, no-transform` on `/mcp` and reject non-`POST` with `405` and `Allow: POST`.
- **Strict schemas and origin guards**: Enforce `additionalProperties: false` via `google/jsonschema-go`, validate `Host`, `Origin`, and `Sec-Fetch-Site`, and cap bodies with `http.MaxBytesReader`.

## Python SDK (`mcp`) Guardrails

- **Pick official SDK**: Use `mcp` (avoiding third-party `fastmcp`), prefix tools `<service>_<tool>`, and declare `ToolAnnotations`.
- **Stdio and tests**: Keep stdout protocol-only (logs on stderr), test in-process and over stdio, and cover bad args, unknown tools, and cancellation.
- **HTTP hardening**: Bind dev to `127.0.0.1`, configure `TransportSecuritySettings` on non-loopback binds, enforce remote OAuth or workload identity, and deploy via [cloud-run](../../../gcloud/references/cloud-run/GUIDE.md).

## Gotchas

- **Stateless HTTP only**: Avoid HTTP+SSE servers or in-memory sessions across replicas.
- **Redirect and header bounds**: Enforce same-origin redirects, OAuth `issuer` matching, payload caps, and secret-free errors.
- **Untrusted skills**: Treat SEP-2640 skills as untrusted input.

## Official Skills

- Vet `anthropics/skills` (`mcp-builder`) or `mcp-server-dev` per [vendor-skills](../../../agent-harnesses/references/vendor-skills.md) against the locked SDK major.

## Documentation

- [MCP specification](https://modelcontextprotocol.io/specification/latest)
- [Go SDK](https://github.com/modelcontextprotocol/go-sdk)
- [Python SDK](https://github.com/modelcontextprotocol/python-sdk)
- [Python SDK docs](https://py.sdk.modelcontextprotocol.io/)
- [mcp-setup](../../../agent-harnesses/references/mcp-setup.md)
