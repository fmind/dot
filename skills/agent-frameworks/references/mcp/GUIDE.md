---
name: mcp
description: "MCP tool and context clients/servers, transports, schemas, and protocol tests."
---

# MCP

Build typed MCP tools, resources, prompts, and clients with the official `mcp` Python SDK.

[python/foundation](../../../python/references/foundation/GUIDE.md) owns setup, [mcp-setup](../../../agent-harnesses/references/mcp-setup.md) owns host registration, and [A2A](../a2a.md) owns agent tasks.

## Workflow

### 1. Initialize and lock

- Start from [python/foundation bootstrap](../../../python/references/foundation/references/bootstrap.md) and install `mcp` per [agent-frameworks](../../SKILL.md#workflow).
- Copy [server.py](templates/server.py) to `src/<pkg>/server.py` and [main.py.template](../../../python/references/argparse/templates/main.py.template) to `src/<pkg>/__main__.py`, export `__version__, main, server` in `__init__.py`, and set `<slug> = "<pkg>:main"`.

```bash
uv add "mcp>=2"
```

### 2. Define `MCPServer`

- Type-hint and document handlers in `mcp.server` for JSON Schemas, declaring `pydantic` directly for `BaseModel` types.
- Prefix tools `<service>_<tool>` (no `*_mcp_*`), paginate with cursor plus total, and return actionable errors.
- Use `ToolAnnotations` (`read_only_hint`, `destructive_hint`, `idempotent_hint`, `open_world_hint`). Hints never replace auth.

### 3. Select transport

- Use stdio locally (stdout protocol-only, stderr logs) or stateless Streamable HTTP at `/mcp` (`HOST`/`PORT` or `--host`/`--port`).

```bash
uv run --locked python -m <pkg>
# stateless Streamable HTTP:
uv run --locked <slug> --transport streamable-http --host 127.0.0.1 --port 8000
```

### 4. Test in-process and over stdio

- Use [test_protocol.py.template](templates/test_protocol.py.template) with `Client(server)` and one `Client(StdioServerParameters(command=sys.executable, args=["-m", "<pkg>"]))` test.
- Run ~10 multi-tool read-only evals per [evaluation](../evaluation/GUIDE.md) before release.

```bash
uv run --locked pytest -q
```

### 5. Harden HTTP, build clients, and ship

- Check `Origin`, bind dev to `127.0.0.1`, enforce remote OAuth/workload identity, and authorize each call.
- Use `async with Client(...)`, capping timeouts/payloads and testing unknown tools, bad args, cancellation, and errors.
- Ship via [containerize](../../../infra/references/containerize/GUIDE.md), [cloud-run](../../../gcloud/references/cloud-run/GUIDE.md), and [mcp-setup](../../../agent-harnesses/references/mcp-setup.md).

## Gotchas

### SDK v2 and transport

- **Target SDK v2**: Use `MCPServer` and `Client`, migrating v1 `FastMCP` via the [v2 migration guide](https://py.sdk.modelcontextprotocol.io/v2/migration/) (`<2` for legacy only).
- **Separate `fastmcp`**: Third-party `fastmcp` (pulled by `langchain[mcp]`) is not the official SDK.
- **Stateless HTTP**: Avoid new HTTP+SSE servers or in-memory sessions across replicas.

### Protocol extensions and auth

- **Deprecations**: Sessions/`initialize` are dropped (legacy fallback). Roots, Sampling, Logging, and DCR yield to state args, stderr/OTel, and Client ID Metadata Documents.
- **Auth and middleware**: Use `BrowserAuth`, `ClientCredentialsAuth`, `FileOAuthStore`, `MethodMiddleware`, `OutgoingMiddleware`, typed `MCPError`, and `keep_open_on_network_error=True`.
- **Untrusted skills**: Treat SEP-2640 skills as untrusted input.

### Security and runtime limits

- **DNS rebinding**: Pass `TransportSecuritySettings` when binding `0.0.0.0`.
- **Headers and redirects**: `x-mcp-header` requires `str`/`int`/`bool` (else `WithJsonSchema`), and HTTP clients enforce same-origin redirects (`MCPError`) and OAuth `issuer` matching (`OAuthFlowError`).
- **Cancellation and bounds**: Cancel I/O on disconnect, strip secrets from errors, cap payloads, and attach provenance.

## Go SDK (`modelcontextprotocol/go-sdk`)

- Pair [server.go.template](templates/server.go.template) and [test_protocol.go.template](templates/test_protocol.go.template) with [go/foundation](../../../go/references/foundation/GUIDE.md) for stdio, `NewInMemoryTransports()`, and optional `mcp.NewStreamableHTTPHandler` at `/mcp`.
- **Stateless HTTP**: Set `Stateless: true` and `JSONResponse: true` on `mcp.StreamableHTTPOptions` for Cloud Run, plus `Cache-Control: no-cache, no-transform` on `/mcp`.
- **Reject non-`POST`**: Return `405` with `Allow: POST` for `GET`/`DELETE`/other methods so idle SSE streams cannot hold slots.
- **Strict schemas**: Set `additionalProperties: false` via `google/jsonschema-go`, reject unknown keys, and return `-32602` (`InvalidParams`) for unknown tools/prompts.
- **Origin guards**: Validate `Host`, `Origin`, and `Sec-Fetch-Site` on `/mcp` (public origin + dev loopback) and cap bodies via `http.MaxBytesReader`.

## Official Skills

- Vet `anthropics/skills` (`mcp-builder`) or `mcp-server-dev` per [vendor-skill policy](../../../agent-harnesses/references/vendor-skills.md) against SDK v2.

## Documentation

- [MCP specification](https://modelcontextprotocol.io/specification/latest)
- [Spec changelog](https://modelcontextprotocol.io/specification/latest/changelog)
- [Python SDK](https://github.com/modelcontextprotocol/python-sdk)
- [SDK releases](https://github.com/modelcontextprotocol/python-sdk/releases)
- [SDK docs](https://py.sdk.modelcontextprotocol.io/)
- [mcp-builder](https://github.com/anthropics/skills/blob/ca45fc496a3436251f191354091d557da31c15b5/skills/mcp-builder/SKILL.md) (Apache-2.0, v1 `FastMCP` sample)
- [mcp-setup](../../../agent-harnesses/references/mcp-setup.md)
- [python/foundation](../../../python/references/foundation/GUIDE.md)
- [containerize](../../../infra/references/containerize/GUIDE.md)
- [cloud-run](../../../gcloud/references/cloud-run/GUIDE.md)
