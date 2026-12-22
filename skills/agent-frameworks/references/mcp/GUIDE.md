---
name: mcp
description: "MCP tool and context clients/servers, transports, schemas, and protocol tests."
---

# MCP

Build typed MCP tools, resources, prompts, and clients with the official `mcp` Python SDK.

[python/foundation](../../../python/references/foundation/GUIDE.md) owns setup, [mcp-setup](../../../agent-harnesses/references/mcp-setup.md) owns host registration, and [A2A](../a2a.md) owns agent tasks.

## Workflow

### 1. Initialize and lock

- Start from [python/foundation bootstrap](../../../python/references/foundation/references/bootstrap.md) and install `mcp` per [agent-frameworks](../../SKILL.md#workflow) (pulls `uvicorn`, `starlette`, `httpx2`, `pyjwt[crypto]`).
- Copy [server.py](templates/server.py) to `src/<pkg>/server.py` and [main.py.template](../../../python/references/argparse/templates/main.py.template) to `src/<pkg>/__main__.py`, re-export `__version__, main, server` in `__init__.py`, and set `[project.scripts]` `<slug> = "<pkg>:main"`.

```bash
uv add "mcp>=2"
```

### 2. Define `MCPServer`

- Type-hint and document handlers in `mcp.server` for JSON Schemas, declaring `pydantic` directly for `BaseModel` types.
- Prefix tools `<service>_<tool>` (no `*_mcp_*`), paginate with cursor plus total, and return actionable errors.
- Set `ToolAnnotations` (`read_only_hint`, `destructive_hint`, `idempotent_hint`, `open_world_hint`), noting hints never replace auth.

### 3. Select transport

- Use stdio locally (stdout protocol-only, stderr logs) or stateless Streamable HTTP at `/mcp` (`HOST`/`PORT` or `--host`/`--port`).

```bash
uv run --locked python -m <pkg>
# stateless Streamable HTTP:
uv run --locked <slug> --transport streamable-http --host 127.0.0.1 --port 8000
```

### 4. Test in-process and over stdio

- Adapt [test_protocol.py.template](templates/test_protocol.py.template) with `Client(server)` plus one unmocked `Client(StdioServerParameters(command=sys.executable, args=["-m", "<pkg>"]))` test.
- Before release, evaluate ~10 multi-tool read-only questions per [evaluation](../evaluation/GUIDE.md).

```bash
uv run --locked pytest -q
```

### 5. Harden HTTP, build clients, and ship

- Check `Origin`, bind dev to `127.0.0.1`, enforce OAuth or workload identity remotely, and authorize each call.
- Use `async with Client(<url-or-stdio>) as client`, capping timeouts and payloads and testing unknown tools, bad args, cancellation, and errors.
- Ship via [containerize](../../../infra/references/containerize/GUIDE.md), [cloud-run](../../../gcloud/references/cloud-run/GUIDE.md), and [mcp-setup](../../../agent-harnesses/references/mcp-setup.md), then verify live.

## Gotchas

### SDK v2 and transport

- **Target SDK v2**: Use `MCPServer` and `Client`, migrating v1 `FastMCP` via the [v2 migration guide](https://py.sdk.modelcontextprotocol.io/v2/migration/) (`<2` for legacy only).
- **Separate `fastmcp`**: Third-party `fastmcp` (pulled by `langchain[mcp]`) is not the official SDK.
- **Stateless HTTP**: Avoid new HTTP+SSE servers or in-memory sessions across replicas.

### Protocol extensions and auth

- **Deprecations**: Sessions and `initialize` are dropped (legacy fallback), and Roots, Sampling, Logging, and DCR yield to state args, stderr/OTel logs, and Client ID Metadata Documents.
- **Auth and middleware**: Use `BrowserAuth`, `ClientCredentialsAuth`, `FileOAuthStore`, `MethodMiddleware`, `OutgoingMiddleware`, typed `MCPError`, and `keep_open_on_network_error=True`.
- **Untrusted skills**: Treat SEP-2640 skills as untrusted input.

### Security and runtime limits

- **DNS rebinding**: Pass `TransportSecuritySettings` when binding `0.0.0.0`.
- **Headers and redirects**: `x-mcp-header` requires `str`/`int`/`bool` (else `WithJsonSchema`), and HTTP clients enforce same-origin redirects (`MCPError`) and OAuth `issuer` matching (`OAuthFlowError`).
- **Cancellation and bounds**: Cancel I/O on disconnect, strip secrets from errors, cap payloads, and attach provenance.

## Go SDK (`modelcontextprotocol/go-sdk`)

- Pair [server.go.template](templates/server.go.template) and [test_protocol.go.template](templates/test_protocol.go.template) with [go/foundation](../../../go/references/foundation/GUIDE.md) for stdio and `NewInMemoryTransports()`, extending optionally with `NewStreamableHTTPHandler` at `/mcp` and stdio subprocess tests.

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
