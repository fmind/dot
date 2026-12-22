---
name: agy-cli
description: "Operate agy CLI sessions, managed settings, auth, hooks, and custom agents."
---

# Antigravity (`agy`)

Operate the Antigravity CLI.

Route SDK runs to [antigravity-sdk](../antigravity-sdk/GUIDE.md), tunnels to [remote-control](../remote-control.md), and reviews to [headless-review](../headless-review/GUIDE.md).

## Workflow

### 1. Check live references

- Inspect `agy --help`, `agy changelog`, and the [settings schema](https://antigravity.google/schemas/v1/settings.json).
- The schema may trail `showThinking`, `orchestrator`, or `voice`.
- Follow [features.md](references/features.md) for model and feature policy.

### 2. Inspect active setup first

- Check managed settings, `/skills`, and installed plugins before editing config.
- Use [project-setup](../project-setup.md) for discovery and [mcp-setup](../mcp-setup.md) for MCP servers.

```bash
agy plugin list --json
agy usage --json
```

### 3. Prefer ephemeral flags over persistent prefs

- Pass `--model`, `--effort`, `--mode`, `--add-dir`, `-i`, or `--settings` on one-off runs.
- Verify results through generated artifacts or live status output.

## Settings, Hooks & Permissions

Never hand-edit `antigravity_state.pbtxt`.

### Config and shell

- **Managed settings**: [configs/antigravity-settings.json](https://github.com/fmind/dot/blob/main/configs/antigravity-settings.json) manages `~/.gemini/antigravity-cli/settings.json` with native usage indicators, `sharedServer`, and `vim` defaults, and seeds `orchestrator` once.
- **Other configs**: Keep keybindings in `keybindings.json` and `userSettings` or Remote Control state in `~/.gemini/config/config.json`.
- **Shell environment**: [dot-harness](https://github.com/fmind/dot/blob/main/dot_local/bin/executable_dot-harness) (wrapped in [config.fish](https://github.com/fmind/dot/blob/main/dot_config/fish/config.fish)) prepends mise shims, unsets `MISE_SHELL`, `__MISE_*`, and gws overrides, strips `mise/installs/*`, and disables CLI prompts and pagers.
- **Reading and plugins**: `read_file` omits line prefixes, supports multimodal slicing, and local sessions load Agent Plugins `1.1.0` `hooks.json`.

### Shared server and maintenance

- **Shared server**: `sharedServer: "auto-start"` attaches interactive tabs to `antigravity-cli-daemon` or `agy server` for instant exit and `/detach`.
- **Agent View and Web UI**: `agy agentview` lists conversations offline (`--needs-you`, `--remote-agent`, `Alt+[` or `Alt+]`), and `agy --hub` opens the local Web UI on port `4400`.
- **Maintenance**: Compact or prune idle histories per [remote-control](../remote-control.md#project-registry--conversation-maintenance).
- **Updater lock**: Set `AGY_CLI_DISABLE_AUTO_UPDATE=true` or remove `~/.gemini/antigravity-cli/updater/update.lock` if updates stall.

```bash
agy server status
agy server restart --wait
# Bypass shared server for one run:
agy --no-server
# Conversation maintenance:
agy conversations list
agy conversations compact --dry-run
agy conversations clean --older-than 14d --dry-run
```

### Permissions and hooks

- **Precedence**: Host `ask` and `deny` rules override Always Proceed, and `unsandboxed(...)` is business or enterprise only.
- **Local policy**: `fmind/dot` leaves `permissions` unmanaged locally, relying on built-in `.env`, `.git`, `~/.gemini`, env-hijack, and OAuth guards, or `--sandbox` on untrusted repos.
- **Hooks**: `~/.gemini/config/hooks.json` and `.agents/hooks.json` block until exit and fail open on crash per [notifications](../notifications.md).

### Auth and plugins

- **Sign-in**: Keep subscription sign-in via `agy login --status` and `agy logout` per [auth](https://antigravity.google/docs/install/).
- **GCP billing**: Avoid `"modelProvider": "gemini"` with `GEMINI_API_KEY` or `AGY_ADC_AUTH=true` unless GCP billing is intended.
- **Validate plugins**: Check custom plugins before enabling.

```bash
agy plugin validate --strict --json
```

## Custom agents

### Discovery

- **Global roles**: Store global roles in `~/.gemini/config/agents/` per [subagent](../../../subagent/SKILL.md).
- **Project roles**: `agy agent` lists global roles only, so check `.agents/agents/` via `/agents` or `agy --agent <role>`.

### Built-ins and limits

- **Built-ins**: Use `self`, `research`, `image-generator`, `/browser`, and user-only `/swarm`.
- **Limits**: See [cross-harness-agents](../cross-harness-agents.md#permission-limits) for tool allowlists, `model:` resolution, path rules, and `excludeDefaultComponents` caveats.

## Documentation

- [CLI reference](https://antigravity.google/docs/cli/reference/)
- [Features](references/features.md)
- [Changelog](https://antigravity.google/docs/changelog/)
- [Settings](https://antigravity.google/docs/settings/?tab=cli)
- [Permissions](https://antigravity.google/docs/permissions/?tab=cli)
- [Subagents](https://antigravity.google/docs/subagents/)
