---
name: agy-cli
description: "Operate agy CLI sessions, managed settings, auth, hooks, and custom agents."
---

# Antigravity (`agy`)

Operate the Antigravity CLI. Route SDK runs to [antigravity-sdk](../antigravity-sdk/GUIDE.md), tunnels to [remote-control](../remote-control.md), JSON-schema reviews to [headless-review](../headless-review/GUIDE.md), and prompt chrome to [statusline](../statusline.md).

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

- **Config files**: `~/.gemini/antigravity-cli/settings.json` (sparse, ignores `hooks` and `enableTelemetry`), `keybindings.json`, and `~/.gemini/config/config.json` (`userSettings`, Remote Control). Version `1.5.23+` adds `colorScheme: "adaptive"` and `/theme`, and `agy usage --json` (`1.5.22+`) checks quota standalone.
- **Permissions and deny limits**: Host `ask` and `deny` rules override Always Proceed, and `unsandboxed(...)` is business/enterprise-only. `fmind/dot` keeps managed host `deny: []` for autonomous local workflows, relying on built-in guards (`1.5.24+` `.env`/`.git`/`~/.gemini` guards, `1.5.29+` shell env-hijack exact matching) or `--sandbox` on untrusted repos.
- **Shell environment**: `agy` runs `bash -c` without init, so wrap startup to prepend mise shims, strip `mise/installs/*` and `__MISE_*`, and disable CLI prompts. Set `AGY_CLI_DISABLE_AUTO_UPDATE=true` or remove `~/.gemini/antigravity-cli/updater/update.lock` if updates stall.
- **Hooks**: Custom hooks live in `~/.gemini/config/hooks.json` and `.agents/hooks.json` (`/hooks`), block until exit, and fail open on crash ([notifications](../notifications.md)).
- **Auth and plugins**: Keep subscription sign-in (`agy login --status` and `agy logout`, per [auth](https://antigravity.google/docs/install/)). Avoid `"modelProvider": "gemini"` with `GEMINI_API_KEY` or `AGY_ADC_AUTH=true` (bills GCP), and validate plugins via `agy plugin validate [--strict] [--json]`.

## Custom agents

- **Discovery**: Global roles live in `~/.gemini/config/agents/` ([subagent](../../../subagent/SKILL.md)). `agy agent` lists global roles only, so check `.agents/agents/` via `/agents` or `agy --agent <role>`.
- **Built-ins and limits**: Built-ins are `self`, `research`, `image-generator`, `/browser`, and user-only `/swarm` (`@<name> <msg>`). Custom roles need explicit tool allowlists (`send_message` and `manage_task` are auto-added), resolve relative paths from the agent dir, and omit headless `init.tools` ([cross-harness-agents](../cross-harness-agents.md)).

## Documentation

- [CLI reference](https://antigravity.google/docs/cli/reference/)
- [Features](references/features.md)
- [Changelog](https://antigravity.google/docs/changelog/)
- [Settings](https://antigravity.google/docs/settings/?tab=cli)
- [Permissions](https://antigravity.google/docs/permissions/?tab=cli)
- [Subagents](https://antigravity.google/docs/subagents/)
