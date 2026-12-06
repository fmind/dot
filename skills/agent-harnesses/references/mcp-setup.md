---
name: mcp-setup
description: "Add, vet, or fix MCP servers across coding hosts and verify live access."
---

# MCP Setup

Register only the MCP capability a task needs using the host's native CLI. [MCP](../../agent-frameworks/references/mcp/GUIDE.md) owns server code, and [project-setup](project-setup.md) owns shared repo layout.

## Workflow

1. **Prefer CLIs and skills**: add an MCP server only when no CLI/skill covers the capability or the host requires MCP.
1. **Vet before registering**: audit source, transport, tools, auth flow, and permissions, then register via the host CLI below.
1. **Verify live**: list the server, inspect exposed tools, and run one bounded read-only call.

## Native host commands

Python stdio examples (for HTTP, pass a bare URL in Antigravity or `copilot mcp add --transport http <name> <url>` in Copilot):

```bash
agy mcp add --env KEY=value <name> -- uvx --from '<package>==<version>' <command>      # Antigravity: user scope only; flags must precede <name>
copilot mcp add --env KEY=value <name> -- uvx --from '<package>==<version>' <command>  # Copilot: user configuration
```

- **Pin executables & local projects**: use `uvx --from '<package>==<version>'`, never bare `uvx <package>`. For local Python checkouts, point directly at the locked `.venv` binary (e.g., `agy mcp add brain -- <brain-checkout>/.venv/bin/bf mcp --brain <brain>`) because `uvx --from` pins only the top-level package and agy spawns `bash -c` without shell init files.
- **Keep secrets out of args and tracked files**: `KEY=value` is non-sensitive only. Supply credentials via host env refs (`${NAME}`), OAuth, or `with-secret` ([scoped credentials](../../dot-cli/references/authentication.md#scoped-credentials)).
- **Antigravity transport & server precedence**: remote servers require Streamable HTTP (`serverUrl` or `url`, with no legacy SSE/`httpUrl`), and `1.5.9+` strips custom `headers` on cross-origin redirects. Avoid duplicate server names across global and workspace files (the running server wins).
- **Antigravity OAuth & ADC**: OAuth 2.0 PKCE supports Protected Resource Metadata (RFC 9728), RFC 8707 `resource` binding, CIMD (`https://antigravity.google/oauth/client-metadata.json`), DCR, manual `oauth` (`https://antigravity.google/oauth-callback`), and `authProviderType: "google_credentials"` for GCP ADC. In `1.5.17+`, Antigravity requests `offline_access` refresh tokens stored in `~/.gemini/antigravity/mcp_oauth_tokens.json`.
- **Antigravity tool loading, extensions & timeouts**: tools lazy-load by default (schemas cached in `~/.gemini/antigravity-cli/mcp/<server>/`). Set `tools.<name>.eager: true` for hot tools (`1.5.8+` enforces `mcp(...)` deny/ask rules on eager tools too), `background: "always"|"off"`, `enabledTools`/`disabledTools`, or `timeoutSeconds` (defaults to 180s call / 300s connect, and `-1` disables both). Modern MCP extensions include MCP Apps (`ui://` HTML in App, plain-text fallback in CLI), Elicitation (Form/URL), and async Tasks.

## Configuration files

| Host        | User scope                                         | Project scope                                                          |
| ----------- | -------------------------------------------------- | ---------------------------------------------------------------------- |
| Antigravity | `~/.gemini/config/mcp_config.json` (`agy mcp add`) | `.agents/mcp_config.json` (hand-edited, CLI add is user-only)          |
| Copilot     | `~/.copilot/mcp-config.json`                       | `.mcp.json` (wins over `.github/mcp.json`, ignores `.vscode/mcp.json`) |

## Gotchas

- **Hold the trust boundary**: vet repo MCP configs before launching, restrict exposed tools (`copilot mcp add --tools`), and gate out-of-scope remote writes.

## Documentation

- [Model Context Protocol](https://modelcontextprotocol.io) · [MCP registry](https://registry.modelcontextprotocol.io) · [specification changelog](https://modelcontextprotocol.io/specification/latest/changelog) · [protocol releases](https://github.com/modelcontextprotocol/modelcontextprotocol/releases)
- Google Cloud managed MCP: [supported products](https://docs.cloud.google.com/mcp/supported-products) · [authentication](https://docs.cloud.google.com/mcp/authenticate-mcp), scoping IAM via [gcloud](../../gcloud/SKILL.md) (enabling the product API suffices without separate MCP enablement, and local ADC support varies by host).
