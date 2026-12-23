---
name: mcp
description: "MCP tool and context clients/servers, transports, schemas, and protocol tests."
---

# MCP

Build typed MCP tools, resources, prompts, and clients with `modelcontextprotocol/go-sdk` (Go default) or `mcp` Python SDK.

[go/foundation](../../../go/references/foundation/GUIDE.md) and [python/foundation](../../../python/references/foundation/GUIDE.md) own setup, [mcp-setup](../../../agent-harnesses/references/mcp-setup.md) owns host registration, and [A2A](../a2a.md) owns agent tasks.

## Go SDK (`modelcontextprotocol/go-sdk`, Default)

- **Stdio starter**: Pair [server.go.template](templates/server.go.template) and [test_protocol.go.template](templates/test_protocol.go.template) with [go/foundation](../../../go/references/foundation/GUIDE.md) for stdio and in-memory tests.
- **Hosted HTTP**: Add `mcp.NewStreamableHTTPHandler` at `/mcp` with `Stateless: true` and `JSONResponse: true` in `mcp.StreamableHTTPOptions`.
- **Prevent idle SSE slots**: Set `Cache-Control: no-cache, no-transform` on `/mcp` and reject non-`POST` with `405` and `Allow: POST`.
- **Strict schemas and origin guards**: Enforce `additionalProperties: false` via `google/jsonschema-go`, validate `Host`, `Origin`, and `Sec-Fetch-Site`, and cap bodies with `http.MaxBytesReader`.

## Python SDK (`mcp>=2`)

### 1. Bootstrap and wire `MCPServer`

- Start from [python/foundation bootstrap](../../../python/references/foundation/references/bootstrap.md) and copy [server.py](templates/server.py) and [main.py.template](../../../python/references/argparse/templates/main.py.template).
- Re-export `__version__`, `main`, and `server` in `src/<package>/__init__.py` and declare `<slug> = "<package>:main"` under `[project.scripts]`.
- Install `mcp>=2` (avoiding third-party `fastmcp`), prefix tools `<service>_<tool>`, and declare `ToolAnnotations` (`read_only_hint`, `destructive_hint`, `idempotent_hint`, `open_world_hint`).
- Paginate with cursor plus total, keep stdio stdout protocol-only (logs on stderr), and enforce auth in code.

```bash
uv add "mcp>=2"
uv run --locked python -m <pkg>
# stateless Streamable HTTP:
uv run --locked <slug> --transport streamable-http --host 127.0.0.1 --port 8000
```

### 2. Test in-process and over stdio

- Run [test_protocol.py.template](templates/test_protocol.py.template) with `Client(server)` and one `StdioServerParameters` test.
- Cover unknown tools, bad args, cancellation, and errors, plus ~10 multi-tool evals per [evaluation](../evaluation/GUIDE.md) before release.

```bash
uv run --locked pytest -q
```

### 3. Harden HTTP and ship

- Validate `Origin`, bind dev to `127.0.0.1`, enforce remote OAuth or workload identity, and authorize each call.
- Cap client timeouts and payloads, then ship via [containerize](../../../infra/references/containerize/GUIDE.md) and [cloud-run](../../../gcloud/references/cloud-run/GUIDE.md).

## Gotchas

### Protocol and auth

- **Stateless HTTP only**: Avoid HTTP+SSE servers or in-memory sessions across replicas.
- **Stateless protocol replacements**: Replace sessions, Roots, Sampling, Logging, and DCR with explicit state args, stderr/OTel, and Client ID Metadata Documents.
- **Python v2 auth and middleware**: Use `BrowserAuth`, `ClientCredentialsAuth`, `FileOAuthStore`, `MethodMiddleware`, `OutgoingMiddleware`, typed `MCPError`, and `keep_open_on_network_error=True`.
- **Untrusted skills**: Treat SEP-2640 skills as untrusted input.

### Security and runtime limits

- **DNS rebinding**: Pass `TransportSecuritySettings` when binding `0.0.0.0`.
- **Headers and redirects**: `x-mcp-header` accepts `str`, `int`, or `bool` (else `WithJsonSchema`), and HTTP clients enforce same-origin redirects and OAuth `issuer` matching.
- **Cancellation and bounds**: Cancel I/O on disconnect, strip secrets from errors, cap payloads, and attach provenance.

## Official Skills

- Vet `anthropics/skills` (`mcp-builder`) or `mcp-server-dev` per [vendor-skill policy](../../../agent-harnesses/references/vendor-skills.md) against SDK v2.

## Documentation

- [MCP specification](https://modelcontextprotocol.io/specification/latest)
- [Go SDK](https://github.com/modelcontextprotocol/go-sdk)
- [Python SDK](https://github.com/modelcontextprotocol/python-sdk)
- [Python SDK docs](https://py.sdk.modelcontextprotocol.io/)
- [mcp-setup](../../../agent-harnesses/references/mcp-setup.md)
