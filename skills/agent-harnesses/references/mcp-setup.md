---
name: mcp-setup
description: "Add, vet, or fix MCP servers across coding hosts and verify live access."
---

# MCP Setup

Register only the MCP capability a task needs using the host's native CLI.

[MCP](../../agent-frameworks/references/mcp/GUIDE.md) owns server code, and [project-setup](project-setup.md) owns shared repo layout.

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

## Host Rules & Configuration Files

| Host        | User scope                                         | Project scope                                                          |
| ----------- | -------------------------------------------------- | ---------------------------------------------------------------------- |
| Antigravity | `~/.gemini/config/mcp_config.json` (`agy mcp add`) | `.agents/mcp_config.json` (hand-edited, CLI add is user-only)          |
| Copilot     | `~/.copilot/mcp-config.json`                       | `.mcp.json` (wins over `.github/mcp.json`, ignores `.vscode/mcp.json`) |
| Pi          | `~/.pi/agent/mcp.json` (`pi mcp add`)              | `.pi/mcp.json` (`pi mcp add -l`, trusted projects only)                |

### Cross-host security

- **Pin executables**: Use `uvx --from '<package>==<version>'`, never bare `uvx <package>`.
- **Local checkouts**: Point at the locked `.venv` binary (like `<checkout>/.venv/bin/bf mcp --brain <brain>`) because `uvx` pins only the top-level package and `agy` runs `bash -c` without shell init.
- **No secrets in args**: Keep `KEY=value` non-sensitive and supply credentials via host env refs (`${NAME}`), Pi `--bearer-token-env-var`, OAuth, or `dot secret` per [scoped credentials](../../dot-cli/references/authentication.md#scoped-credentials).

### Antigravity MCP specifics

- **Transport and permissions**: Remote servers require Streamable HTTP (`serverUrl` or `url`, no legacy SSE or `httpUrl`), cross-origin redirects strip custom `headers`, and `mcp_config.json` requires mode `0600`.
- **Precedence**: Avoid duplicate server names across global and workspace MCP config files.
- **OAuth and ADC**: OAuth 2.0 PKCE supports RFC 9728, RFC 8707 `resource`, CIMD, DCR, manual `oauth`, and `authProviderType: "google_credentials"` for GCP ADC.
- It stores `offline_access` refresh tokens in `~/.gemini/antigravity/mcp_oauth_tokens.json`.
- **Tool loading and timeouts**: Tools lazy-load into `~/.gemini/antigravity-cli/mcp/<server>/` (including `agy acp` client MCPs).
- Configure `tools.<name>.eager: true`, `background: "always"|"off"`, `enabledTools`, `disabledTools`, and `timeoutSeconds` (180s call, 300s connect, `-1` disables).

## Gotchas

- **Hold the trust boundary**: Vet repo MCP configs before launching, restrict exposed tools (`copilot mcp add --tools`), and gate out-of-scope remote writes.

## Documentation

- [Model Context Protocol](https://modelcontextprotocol.io)
- [MCP specification changelog](https://modelcontextprotocol.io/specification/latest/changelog)
- [MCP protocol releases](https://github.com/modelcontextprotocol/modelcontextprotocol/releases)
- [MCP registry](https://registry.modelcontextprotocol.io)
- [Google Cloud managed MCP products](https://docs.cloud.google.com/mcp/supported-products)
- [Google Cloud MCP authentication](https://docs.cloud.google.com/mcp/authenticate-mcp)
- [gcloud](../../gcloud/SKILL.md)
