---
name: mcp-setup
description: "Add, vet, or fix MCP servers across coding hosts and verify live access."
---

# MCP Setup

Register only the MCP capability a task needs using the host's native CLI ([spec changelog](https://modelcontextprotocol.io/specification/latest/changelog), [registry](https://registry.modelcontextprotocol.io), [GCP MCP](https://docs.cloud.google.com/mcp/supported-products)).

[MCP](../../agent-frameworks/references/mcp.md) owns server code, and [project-setup](project-setup.md) owns shared repo layout.

## Workflow

### 1. Prefer CLIs and skills first

- Add an MCP server only when no CLI or skill covers the capability or the host requires MCP.

### 2. Vet and register via native host CLI

- Audit source, transport, tools, auth flow, and permissions before registering.

```bash
# Antigravity stdio (user scope only, flags precede <name>):
agy mcp add --env KEY=value <name> -- uvx --from '<package>==<version>' <command>
# Antigravity HTTP (pass a bare URL):
agy mcp add <name> <url>
# Copilot stdio / HTTP (user scope):
copilot mcp add --env KEY=value <name> -- uvx --from '<package>==<version>' <command>
copilot mcp add --transport http <name> <url>
# Pi stdio / HTTP (add -l for project scope, --exposure codemode|deferred|direct|hidden):
pi mcp add <name> --env KEY=value -- uvx --from '<package>==<version>' <command>
pi mcp add <name> --url <url>
```

### 3. Verify live access

- List the registered server, inspect exposed tools, and run one bounded read-only call.

## Host rules & configuration files

| Host        | User scope                                         | Project scope                                                          |
| ----------- | -------------------------------------------------- | ---------------------------------------------------------------------- |
| Antigravity | `~/.gemini/config/mcp_config.json` (`agy mcp add`) | `.agents/mcp_config.json` (hand-edited, CLI add is user-only)          |
| Copilot     | `~/.copilot/mcp-config.json`                       | `.mcp.json` (wins over `.github/mcp.json`, ignores `.vscode/mcp.json`) |
| Pi          | `~/.pi/agent/mcp.json` (`pi mcp add`)              | `.pi/mcp.json` (`pi mcp add -l`, trusted projects only)                |

### Cross-host security

- **Pin executables**: Use `uvx --from '<package>==<version>'`, never bare `uvx <package>`.
- **Local checkouts**: Point at the locked `.venv` binary (like `<checkout>/.venv/bin/<server>`).
- **Runtime scope**: `uvx` pins only the top-level package, and `agy` runs `bash -c` without shell init.
- **No secrets in args**: Keep `KEY=value` non-sensitive and pass secrets via `${NAME}`, Pi `--bearer-token-env-var`, OAuth, or [fnox](../../mise/references/fnox.md).
- **Antigravity transport**: Remote servers require Streamable HTTP (`serverUrl`/`url`, no legacy SSE) and `mcp_config.json` mode `0600`.
- **Antigravity GCP auth**: Set `authProviderType: "google_credentials"` for [GCP ADC](https://docs.cloud.google.com/mcp/authenticate-mcp).
- **Unique server names**: Avoid duplicate server names across global and workspace configs, checking built-in `agy-customizations` for Antigravity OAuth, tool-loading, and timeout fields.

## Gotchas

- **Hold the trust boundary**: Vet repo MCP configs before launching, restrict exposed tools (`copilot mcp add --tools`), and gate out-of-scope remote writes.
