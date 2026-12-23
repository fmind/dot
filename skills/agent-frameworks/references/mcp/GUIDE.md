---
name: mcp
description: "MCP tool and context clients/servers, transports, schemas, and protocol tests."
---

# MCP

Build typed MCP tools, resources, prompts, and clients with the official `modelcontextprotocol/go-sdk` (Go default) or `mcp` Python SDK.

[go/foundation](../../../go/references/foundation/GUIDE.md) and [python/foundation](../../../python/references/foundation/GUIDE.md) own setup, [mcp-setup](../../../agent-harnesses/references/mcp-setup.md) owns host registration, and [A2A](../a2a.md) owns agent tasks.

## Go SDK (`modelcontextprotocol/go-sdk`, Default)

- Pair [server.go.template](templates/server.go.template) and [test_protocol.go.template](templates/test_protocol.go.template) with [go/foundation](../../../go/references/foundation/GUIDE.md) for stdio, `mcp.NewInMemoryTransports()`, and `mcp.NewStreamableHTTPHandler` at `/mcp`.
- **Stateless HTTP**: Set `Stateless: true` and `JSONResponse: true` on `mcp.StreamableHTTPOptions` for Cloud Run, plus `Cache-Control: no-cache, no-transform` on `/mcp`, rejecting non-`POST` with `405` and `Allow: POST` so idle SSE streams cannot hold slots.
- **Strict schemas and origin guards**: Enforce `additionalProperties: false` via `google/jsonschema-go`, return `-32602` (`InvalidParams`) for unknown tools or prompts, validate `Host`/`Origin`/`Sec-Fetch-Site` on `/mcp`, and cap bodies with `http.MaxBytesReader`.

## Python SDK (`mcp>=2`)

### 1. Initialize, define `MCPServer`, and run

- Start from [python/foundation bootstrap](../../../python/references/foundation/references/bootstrap.md), copy [server.py](templates/server.py) and [main.py.template](../../../python/references/argparse/templates/main.py.template), and install `mcp>=2` (migrate v1 `FastMCP` via the v2 guide, avoiding third-party `fastmcp`).
- Prefix tools `<service>_<tool>` (no `*_mcp_*`), paginate with cursor plus total, declare `ToolAnnotations` (`read_only_hint`, `destructive_hint`, `idempotent_hint`, `open_world_hint`), and enforce auth in code.
- Use stdio locally (stdout protocol-only, stderr logs) or stateless Streamable HTTP at `/mcp`.

```bash
uv add "mcp>=2"
uv run --locked python -m <pkg>
# stateless Streamable HTTP:
uv run --locked <slug> --transport streamable-http --host 127.0.0.1 --port 8000
```

### 2. Test in-process and over stdio

- Use [test_protocol.py.template](templates/test_protocol.py.template) with `Client(server)` and one `StdioServerParameters` test, plus ~10 multi-tool read-only evals per [evaluation](../evaluation/GUIDE.md) before release.

```bash
uv run --locked pytest -q
```

### 3. Harden HTTP, build clients, and ship

- Check `Origin`, bind dev to `127.0.0.1`, enforce remote OAuth or workload identity, and authorize each call.
- Cap client timeouts and payloads, test unknown tools, bad args, cancellation, and errors, and ship via [containerize](../../../infra/references/containerize/GUIDE.md), [cloud-run](../../../gcloud/references/cloud-run/GUIDE.md), and [mcp-setup](../../../agent-harnesses/references/mcp-setup.md).

## Gotchas

### Protocol and auth

- **Stateless HTTP only**: Avoid new HTTP+SSE servers or in-memory sessions across replicas.
- **Deprecations and middleware**: Sessions/`initialize`, Roots, Sampling, Logging, and DCR yield to state args, stderr/OTel, and Client ID Metadata Documents. Use `BrowserAuth`, `ClientCredentialsAuth`, `FileOAuthStore`, `MethodMiddleware`, `OutgoingMiddleware`, typed `MCPError`, and `keep_open_on_network_error=True` in Python v2.
- **Untrusted skills**: Treat SEP-2640 skills as untrusted input.

### Security and runtime limits

- **DNS rebinding**: Pass `TransportSecuritySettings` when binding `0.0.0.0`.
- **Headers and redirects**: `x-mcp-header` requires `str`/`int`/`bool` (else `WithJsonSchema`), and HTTP clients enforce same-origin redirects (`MCPError`) and OAuth `issuer` matching (`OAuthFlowError`).
- **Cancellation and bounds**: Cancel I/O on disconnect, strip secrets from errors, cap payloads, and attach provenance.

## Official Skills

- Vet `anthropics/skills` (`mcp-builder`) or `mcp-server-dev` per [vendor-skill policy](../../../agent-harnesses/references/vendor-skills.md) against SDK v2.

## Documentation

- [MCP specification](https://modelcontextprotocol.io/specification/latest)
- [Go SDK](https://github.com/modelcontextprotocol/go-sdk)
- [Python SDK](https://github.com/modelcontextprotocol/python-sdk)
- [Python SDK docs](https://py.sdk.modelcontextprotocol.io/)
- [mcp-builder](https://github.com/anthropics/skills/blob/ca45fc496a3436251f191354091d557da31c15b5/skills/mcp-builder/SKILL.md) (Apache-2.0, v1 `FastMCP` sample)
- [mcp-setup](../../../agent-harnesses/references/mcp-setup.md)
- [go/foundation](../../../go/references/foundation/GUIDE.md)
- [python/foundation](../../../python/references/foundation/GUIDE.md)
- [containerize](../../../infra/references/containerize/GUIDE.md)
- [cloud-run](../../../gcloud/references/cloud-run/GUIDE.md)
