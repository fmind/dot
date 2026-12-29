---
name: agy-cli
description: "Operate agy CLI sessions, managed settings, auth, hooks, and custom agents."
---

# Antigravity (`agy`)

Operate the Antigravity CLI.

Route SDK runs to [antigravity-sdk](../../../agent-frameworks/references/antigravity-sdk.md), tunnels to [remote-control](../remote-control.md), and reviews to [headless-review](../headless-review.md).

## Workflow

### 1. Inspect live setup and references

- Check `agy --help`, `agy changelog`, and the [settings schema](https://antigravity.google/schemas/v1/settings.json) (may trail `showThinking`, `orchestrator`, `voice`), plus [features.md](features.md).
- Inspect managed settings, `/skills`, and plugins first, then see [project-setup](../project-setup.md) and [mcp-setup](../mcp-setup.md).

```bash
agy plugin list --json
agy usage --json
```

### 2. Prefer ephemeral flags over persistent prefs

- Pass `--model`, `--effort`, `--mode`, `--add-dir`, `-i`, or `--settings` on one-off runs.

## Settings, Hooks & Permissions

Never hand-edit `antigravity_state.pbtxt`.

### Config and shell

- **Managed settings**: [configs/antigravity-settings.json](https://github.com/fmind/dot/blob/main/configs/antigravity-settings.json) owns `editorMode`, `artifactReviewPolicy`, `sharedServer`, `terminalTitle`, `usageIndicators`, and secret-path `permissions.deny`.
- It also seeds `model`, `orchestrator`, `allowNonWorkspaceAccess`, and `toolPermission: "always-proceed"` under `defaults`.
- **Other configs**: [antigravity-keybindings.json](https://github.com/fmind/dot/blob/main/configs/antigravity-keybindings.json) and [antigravity-remote.json](https://github.com/fmind/dot/blob/main/configs/antigravity-remote.json) sync via `dot sync`.
- **Shell wrapper**: [dot-harness](https://github.com/fmind/dot/blob/main/dot_local/bin/executable_dot-harness) prepends mise shims, bypasses shims via `mise which`, runs `mise deactivate` to drop repo env while keeping overrides, strips `mise/installs/*`, and disables prompts and pagers.

### Shared server and maintenance

- **Shared server**: `sharedServer: "auto-start"` attaches tabs to `antigravity-cli-daemon` or `agy server`. Run `agy agentview` for offline sessions and `agy --hub` for the local Web UI on port `4400`.
- **Maintenance and updates**: Prune idle histories per [remote-control](../remote-control.md#project-registry--conversation-maintenance). Set `AGY_CLI_DISABLE_AUTO_UPDATE=true` or remove `~/.gemini/antigravity-cli/updater/update.lock` if updates stall.

```bash
agy server status
agy server restart --wait
agy --no-server
agy conversations list
agy conversations compact --dry-run
agy conversations clean --older-than 14d --dry-run
```

### Permissions, hooks, auth, and plugins

- **Permissions**: Host `ask` and `deny` override Always Proceed, and `fmind/dot` manages secret-path `deny` rules while keeping `sudo` and normal commands allowed.
- Keep secrets human-only and pass `--sandbox` on untrusted repos (`unsandboxed(...)` is business/enterprise only).
- **Hooks**: `~/.gemini/config/hooks.json` and `.agents/hooks.json` block until exit and fail open on crash ([notifications](../notifications.md)).
- **Auth and plugins**: Keep subscription sign-in (`agy login --status`), avoid `"modelProvider": "gemini"` unless GCP billing is intended, and run `agy plugin validate --strict --json`.

## Custom agents

- **Discovery**: Global roles live in `~/.gemini/config/agents/` ([subagent](../../../subagent/SKILL.md)). `agy agent` lists global roles only, so check `.agents/agents/` via `/agents` or `agy --agent <role>`.
- **Built-ins and limits**: `self`, `research`, `image-generator`, `/browser`, and user-only `/swarm`. Tool and `model:` caveats live in [cross-harness-agents](../cross-harness-agents.md#permission-limits).

## Documentation

- [CLI reference](https://antigravity.google/docs/cli/reference/)
- [Features](features.md)
- [Settings](https://antigravity.google/docs/settings/?tab=cli)
- [Permissions](https://antigravity.google/docs/permissions/?tab=cli)
