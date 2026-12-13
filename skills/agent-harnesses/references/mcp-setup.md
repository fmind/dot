---
name: mcp-setup
description: "Add, vet, or fix MCP servers across coding hosts and verify live access."
---

# MCP Setup

Register only the MCP capability a task needs using the host's native CLI. [MCP](../../agent-frameworks/references/mcp/GUIDE.md) owns server code, and [project-setup](project-setup.md) owns shared repo layout.

## Workflow

### 1. Prefer CLIs and skills first

- Add an MCP server only when no CLI or skill covers the capability or the host requires MCP.

### 2. Vet and register via native host CLI

- Audit source, transport, tools, auth flow, and permissions before registering.
- For HTTP servers, pass a bare URL in Antigravity, `copilot mcp add --transport http <name> <url>` in Copilot, or `pi mcp add <name> --url <url>` in Pi.

```bash
# Antigravity (user scope only, flags precede <name>):
agy mcp add --env KEY=value <name> -- uvx --from '<package>==<version>' <command>
# Copilot (user scope):
copilot mcp add --env KEY=value <name> -- uvx --from '<package>==<version>' <command>
# Pi 1.8+ (add -l for project scope, --exposure codemode|deferred|direct|hidden):
pi mcp add <name> --env KEY=value -- uvx --from '<package>==<version>' <command>
```

### 3. Verify live access

- List the registered server, inspect exposed tools, and run one bounded read-only call.

## Host Rules & Configuration Files

| Host        | User scope                                         | Project scope                                                          |
| ----------- | -------------------------------------------------- | ---------------------------------------------------------------------- |
| Antigravity | `~/.gemini/config/mcp_config.json` (`agy mcp add`) | `.agents/mcp_config.json` (hand-edited, CLI add is user-only)          |
| Copilot     | `~/.copilot/mcp-config.json`                       | `.mcp.json` (wins over `.github/mcp.json`, ignores `.vscode/mcp.json`) |
| Pi (`1.8+`) | `~/.pi/agent/mcp.json` (`pi mcp add`)              | `.pi/mcp.json` (`pi mcp add -l`, trusted projects only)                |

- **Pin executables and local projects**: Use `uvx --from '<package>==<version>'`, never bare `uvx <package>`. For local checkouts, point at the locked `.venv` binary (such as `<checkout>/.venv/bin/bf mcp --brain <brain>`) because `uvx` pins only the top-level package and `agy` runs `bash -c` without shell init.
- **Keep secrets out of args and tracked files**: `KEY=value` is non-sensitive only. Supply credentials via host env refs (`${NAME}`, Pi `--bearer-token-env-var`), OAuth, or `with-secret` ([scoped credentials](../../dot-cli/references/authentication.md#scoped-credentials)).
- **Antigravity transport and precedence**: Remote servers require Streamable HTTP (`serverUrl` or `url`, no legacy SSE or `httpUrl`), and `1.5.9+` strips custom `headers` on cross-origin redirects. Avoid duplicate server names across global and workspace files, and note `1.5.29+` enforces `0600` on `mcp_config.json`.
- **Antigravity OAuth and ADC**: OAuth 2.0 PKCE supports RFC 9728, RFC 8707 `resource`, CIMD, DCR, manual `oauth`, and `authProviderType: "google_credentials"` for GCP ADC, storing `offline_access` refresh tokens in `~/.gemini/antigravity/mcp_oauth_tokens.json`.
- **Antigravity tool loading and timeouts**: Tools lazy-load by default (including `agy acp` client MCPs in `1.5.26+`), caching schemas in `~/.gemini/antigravity-cli/mcp/<server>/`. Configure `tools.<name>.eager: true` for hot tools, `background: "always"|"off"`, `enabledTools`/`disabledTools`, or `timeoutSeconds` (180s call, 300s connect, `-1` disables).

## Gotchas

- **Hold the trust boundary**: Vet repo MCP configs before launching, restrict exposed tools (`copilot mcp add --tools`), and gate out-of-scope remote writes.

## Documentation

- [Model Context Protocol](https://modelcontextprotocol.io) ([specification changelog](https://modelcontextprotocol.io/specification/latest/changelog), [protocol releases](https://github.com/modelcontextprotocol/modelcontextprotocol/releases))
- [MCP registry](https://registry.modelcontextprotocol.io)
- Google Cloud managed MCP: [supported products](https://docs.cloud.google.com/mcp/supported-products), [authentication](https://docs.cloud.google.com/mcp/authenticate-mcp) (scope IAM via [gcloud](../../gcloud/SKILL.md), since enabling the product API suffices without separate MCP enablement and local ADC support varies by host)
