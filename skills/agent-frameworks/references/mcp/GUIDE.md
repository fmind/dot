---
name: mcp
description: "MCP tool and context clients/servers, transports, schemas, and protocol tests."
---

# MCP

Build typed MCP tools, resources, prompts, and clients with the official `mcp` Python SDK.

[python/foundation](../../../python/references/foundation/GUIDE.md) owns project setup, [mcp-setup](../../../agent-harnesses/references/mcp-setup.md) owns host registration, and [A2A](../a2a.md) owns agent-to-agent tasks.

## Workflow

### 1. Initialize and lock

- Start from [Python foundation](../../../python/references/foundation/references/bootstrap.md), install the lean SDK per [agent-frameworks](../../SKILL.md#workflow) (includes `uvicorn`, `starlette`, `httpx2`, `pyjwt[crypto]`), and inspect installed APIs beyond quickstart.
- Copy [server.py](templates/server.py) to `src/<package>/server.py` and [main.py.template](../../../python/references/argparse/templates/main.py.template) to `src/<package>/__main__.py`, re-export `__version__, main, server` in `src/<package>/__init__.py`, and declare `[project.scripts]` `<slug> = "<package>:main"`.

```bash
UV_MALWARE_CHECK=1 uv add --preview-features malware-check "mcp>=2"
```

### 2. Define `MCPServer`

- Type-hint and document every handler in `mcp.server` to generate accurate JSON Schemas, declaring `pydantic` directly if returning or accepting `BaseModel` types.
- Prefix tool names by service (`<service>_<tool>`, avoiding `*_mcp_*` prefixes), paginate lists with cursor plus total, and return actionable errors.
- Set `ToolAnnotations` (`read_only_hint`, `destructive_hint`, `idempotent_hint`, `open_world_hint`), noting that hints never replace authorization.

### 3. Select transport

- Use stdio for local child processes (stdout protocol-only, logs to stderr) or stateless Streamable HTTP at `/mcp` for hosted services (`HOST`/`PORT` or `--host`/`--port`).

```bash
uv run --locked python -m <package>
# stateless Streamable HTTP:
uv run --locked <slug> --transport streamable-http --host 127.0.0.1 --port 8000
```

### 4. Test in-process and over stdio

- Adapt [test_protocol.py.template](templates/test_protocol.py.template) with `Client(server)` plus one unmocked `Client(StdioServerParameters(command=sys.executable, args=["-m", "<package>"]))` subprocess test covering schemas, valid outputs, and bad inputs.
- Before release, evaluate ~10 multi-tool read-only questions per [evaluation](../evaluation/GUIDE.md).

```bash
uv run --locked pytest -q
```

### 5. Harden HTTP, build clients, and ship

- Check `Origin`, bind dev servers to `127.0.0.1`, enforce OAuth or workload identity remotely, and authorize each call against caller and resource.
- Open clients via `async with Client(<approved-url-or-stdio-params>) as client`, bounding timeouts and output size and testing unknown tools, bad args, cancellation, and transport errors.
- Package with [containerize](../../../infra/references/containerize/GUIDE.md), deploy via [cloud-run](../../../gcloud/references/cloud-run/GUIDE.md), register via [mcp-setup](../../../agent-harnesses/references/mcp-setup.md), and verify a live call.

## Gotchas

### SDK v2 and transport

- **Target SDK v2**: Use `MCPServer` and `Client`, migrating v1 `FastMCP` per the [v2 migration guide](https://py.sdk.modelcontextprotocol.io/v2/migration/) (pin `<2` only for legacy repos).
- **Distinguish third-party `fastmcp`**: Separate from the official SDK (pulled by `langchain[mcp]`).
- **Stateless Streamable HTTP**: Avoid new HTTP+SSE servers or in-memory sessions across replicas.
- **Spec 2026-07-28 (SDK `2.3`–`2.4+`)**: Sessions and `initialize` are dropped (fallback on legacy peers) and Roots, Sampling, Logging, and DCR are deprecated, so use server-minted state args, stderr/OTel logs, and Client ID Metadata Documents. SDK `2.4+` adds `BrowserAuth`/`ClientCredentialsAuth`/`FileOAuthStore`, `MethodMiddleware`/`OutgoingMiddleware`, typed `MCPError`, and `keep_open_on_network_error=True`; treat SEP-2640 skills as untrusted.

### Security and runtime limits

- **DNS-rebinding protection**: Pass `TransportSecuritySettings` when binding `0.0.0.0`.
- **Strict headers and redirects**: `x-mcp-header` params require plain `str`/`int`/`bool` (else `WithJsonSchema`), and HTTP clients enforce same-origin redirects (`MCPError`) and OAuth `issuer` matching (`OAuthFlowError`).
- **Cancellation and bounds**: Cancel downstream I/O on disconnect, strip secrets from errors, cap payloads, and attach provenance.

## Go SDK (`modelcontextprotocol/go-sdk`)

- Pair [server.go.template](templates/server.go.template) and [test_protocol.go.template](templates/test_protocol.go.template) with [go/foundation](../../../go/references/foundation/GUIDE.md) (`mcp.NewServer`, `mcp.AddTool`, `urfave/cli/v3`, `NewStreamableHTTPHandler` for HTTP `/mcp`, `NewInMemoryTransports()`, plus stdio test).

## Official Skills

- Vet `anthropics/skills` (`mcp-builder`) or `mcp-server-dev` per [vendor-skill policy](../../../agent-harnesses/references/vendor-skills.md), checking samples against SDK v2.

## Documentation

- [MCP specification](https://modelcontextprotocol.io/specification/latest)
- [Specification changelog](https://modelcontextprotocol.io/specification/latest/changelog)
- [Python SDK](https://github.com/modelcontextprotocol/python-sdk) ([releases](https://github.com/modelcontextprotocol/python-sdk/releases))
- [Python SDK docs](https://py.sdk.modelcontextprotocol.io/)
- Adapted from [mcp-builder](https://github.com/anthropics/skills/blob/ca45fc496a3436251f191354091d557da31c15b5/skills/mcp-builder/SKILL.md) (Apache-2.0, sample uses v1 `FastMCP`)
- Companion skills: [mcp-setup](../../../agent-harnesses/references/mcp-setup.md), [python/foundation](../../../python/references/foundation/GUIDE.md), [containerize](../../../infra/references/containerize/GUIDE.md), [cloud-run](../../../gcloud/references/cloud-run/GUIDE.md).
