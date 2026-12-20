---
name: agy-cli
description: "Operate agy CLI sessions, managed settings, auth, hooks, and custom agents."
---

# Antigravity (`agy`)

Operate the Antigravity CLI.

Route SDK runs to [antigravity-sdk](../antigravity-sdk/GUIDE.md), tunnels to [remote-control](../remote-control.md), and JSON-schema reviews to [headless-review](../headless-review/GUIDE.md).

## Workflow

### 1. Check live references

- Inspect `agy --help`, `agy changelog`, and the [settings schema](https://antigravity.google/schemas/v1/settings.json) (which may trail `showThinking`, `orchestrator`, or `voice`).
- Follow [features.md](references/features.md) for model and feature policy.

### 2. Inspect active setup first

- Check managed settings, `/skills`, and installed plugins before modifying config.
- Use [project-setup](../project-setup.md) for discovery and [mcp-setup](../mcp-setup.md) for MCP servers.

```bash
agy plugin list --json
```

### 3. Prefer ephemeral flags over persistent prefs

- Pass `--model`, `--effort`, `--mode`, `--add-dir`, `-i`, or `--settings '<json>'|<file>` on one-off runs instead of changing stored settings.
- Verify results through generated artifacts or live status output.

## Settings, Hooks & Permissions

Never hand-edit `antigravity_state.pbtxt`.

### Config and shell

- **Config files**: Manage `~/.gemini/antigravity-cli/settings.json` (sparse, ignores `hooks` and `enableTelemetry`, wires custom `statusLine` to `~/.gemini/antigravity-cli/statusline.py`), `keybindings.json`, and `~/.gemini/config/config.json` (`userSettings`, Remote Control).
- **Theme and quota CLI**: Version `1.5.23+` adds `colorScheme: "adaptive"` and `/theme`, and `agy usage --json` (`1.5.22+`) checks quota standalone.
- **Shell environment**: Wrap startup because `agy` runs `bash -c` without init, prepending mise shims, stripping `mise/installs/*`, `__MISE_*`, `GOOGLE_WORKSPACE_CLI_CONFIG_DIR`, and `BRAIN_GWS_READONLY`, and disabling CLI prompts.
- **Shared CLI server**: Managed `sharedServer: "auto-start"` (`1.6.0+`) attaches interactive tabs to `antigravity-cli-daemon` (or starts `agy server`) for instant exit and `/detach`, inspected via `agy server status`, restarted via `agy server restart --wait`, and bypassed per run with `--no-server`.
- **Agent View & local Web UI**: `agy agentview` (`--needs-you`, `--remote-agent`, layout `Alt+[`/`Alt+]`, persistent `agentViewOnStart`, available offline in `1.6.1+`) lists active and waiting conversations across the shared server; top-level `agy --hub [--hub-port 4400]` opens the local Web UI, and top-level `--no-server` bypasses the shared server.
- **File reading & plugins (`1.6.1+`)**: `read_file` omits `<line>:` prefixes by default and enables multimodal Office/PDF/audio/video slicing (`DocumentOptions`, `SpreadsheetOptions`, `VideoOptions`, `AudioOptions`, `ImageOptions`); Agent Plugins `1.1.0` portable `hooks.json` files load in local sessions.
- **Conversation maintenance**: Inspect, shrink, or prune idle histories via `agy conversations list`, `agy conversations compact --dry-run`, and `agy conversations clean --older-than <dur>` ([remote-control](../remote-control.md#project-registry--conversation-maintenance)).
- **Stalled auto-updates**: Set `AGY_CLI_DISABLE_AUTO_UPDATE=true` or remove `~/.gemini/antigravity-cli/updater/update.lock` if updates stall.

### Permissions and hooks

- **Host rule precedence**: Host `ask` and `deny` rules override Always Proceed, and `unsandboxed(...)` is business/enterprise-only.
- **Local deny policy**: `fmind/dot` leaves `permissions` unmanaged for autonomous local workflows, relying on built-in guards (`1.5.24+` `.env`/`.git`/`~/.gemini` guards, `1.5.29+`–`1.6.1+` shell env-hijack exact matching across Git/Python/Mercurial/Perforce/Java vars, `1.6.0+` unconditional OAuth/RC token blocks) or `--sandbox` on untrusted repos.
- **Hooks**: Custom hooks live in `~/.gemini/config/hooks.json` and `.agents/hooks.json` (`/hooks`), block until exit, and fail open on crash ([notifications](../notifications.md)).

### Auth and plugins

- **Subscription sign-in**: Keep subscription sign-in via `agy login --status` and `agy logout` per [auth](https://antigravity.google/docs/install/).
- **Billing and plugin validation**: Avoid `"modelProvider": "gemini"` with `GEMINI_API_KEY` or `AGY_ADC_AUTH=true` (bills GCP), and validate plugins via `agy plugin validate [--strict] [--json]`.

## Custom agents

### Discovery

- **Global roles**: Store global roles in `~/.gemini/config/agents/` per [subagent](../../../subagent/SKILL.md).
- **Project roles**: `agy agent` lists global roles only, so check `.agents/agents/` via `/agents` or `agy --agent <role>`.

### Built-ins and limits

- **Built-in roles**: Use built-ins `self`, `research`, `image-generator`, `/browser`, and user-only `/swarm` (`@<name> <msg>`).
- **Custom role constraints**: Custom roles need explicit tool allowlists (`send_message` and `manage_task` are auto-added), resolve relative paths from the agent dir, and omit headless `init.tools` ([cross-harness-agents](../cross-harness-agents.md)).

## Documentation

- [CLI reference](https://antigravity.google/docs/cli/reference/)
- [Features](references/features.md)
- [Changelog](https://antigravity.google/docs/changelog/)
- [Settings](https://antigravity.google/docs/settings/?tab=cli)
- [Permissions](https://antigravity.google/docs/permissions/?tab=cli)
- [Subagents](https://antigravity.google/docs/subagents/)
