---
name: agy-cli
description: "Operate agy CLI sessions, managed settings, auth, hooks, and custom agents."
---

# Antigravity (`agy`)

Operate the CLI. Route SDK runs to [antigravity-sdk](../antigravity-sdk/GUIDE.md), tunnels to [remote-control](../remote-control.md), JSON-schema reviews to [headless-review](../headless-review/GUIDE.md), and prompt chrome to [statusline](../statusline.md).

## Workflow

1. **Check live refs**: `agy --help`, `agy changelog`, [settings schema](https://antigravity.google/schemas/v1/settings.json) (may trail `showThinking`/`orchestrator`/`voice`). [features.md](references/features.md) owns model/feature policy.
1. **Inspect first**: check settings, `/skills`, and `agy plugin list --json`. [project-setup](../project-setup.md) owns discovery, and [mcp-setup](../mcp-setup.md) owns MCP.
1. **Ephemeral flags**: use `--model`, `--effort`, `--mode`, `--add-dir`, `-i`, `--settings '<json>'|<file>` over prefs. Verify via artifacts or status.

## Settings, Hooks & Permissions

Never hand-edit `antigravity_state.pbtxt`.

- **Config files**: `~/.gemini/antigravity-cli/settings.json` (sparse, ignores `hooks`/`enableTelemetry`), `keybindings.json`, and `~/.gemini/config/config.json` (`userSettings`, Remote Control). `1.5.23+` adds `colorScheme: "adaptive"` and `/theme`. `agy usage --json` (`1.5.22+`) checks quota standalone.
- **Permissions & deny limits**: host `ask`/`deny` rules override Always Proceed, and `unsandboxed(...)` is business/enterprise-only. `read_file(<abs>|<root-rel>)` denies match exact paths/dirs and workspace-root filenames (`1.5.18+` resolves `file:///` URIs before matching), support no wildcards (see [cross-harness-agents](../cross-harness-agents.md#permission-limits)), and block `write_file` too. `1.5.24+` enforces built-in `.env`/`.git`/`~/.gemini` protections and `Ask` rules in non-strict modes.
- **Shell env**: `agy` runs `bash -c` without init. Wrap startup to prepend mise shims, strip `mise/installs/*` and `__MISE_*`, and disable git/gh/gcloud prompts. Restart after env edits. Set `AGY_CLI_DISABLE_AUTO_UPDATE=true` or remove `~/.gemini/antigravity-cli/updater/update.lock` if updates stall. `1.5.17+` supports `NotificationTimeoutSeconds` on `run_command`.
- **Hooks**: custom hooks live in `~/.gemini/config/hooks.json` and `.agents/hooks.json` (`/hooks`), block until exit, and fail open on hook crash ([notifications](../notifications.md)). Guard hooks enforce `~/.agents/guard-policy.json` for `PreToolUse` path/search/shell gating (`zellij prompt confirm` inside Zellij, `force_ask` outside) and `PostToolUse` `overwriteResult` redaction.
- **Auth & plugins**: keep subscription sign-in ([auth](https://antigravity.google/docs/install/)). Avoid `"modelProvider": "gemini"` + `GEMINI_API_KEY` (`GOOGLE_GEMINI_BASE_URL` overrides) and `AGY_ADC_AUTH=true` (bills GCP). Run `agy plugin validate [--strict] [--json]`. MCP `variables` need `/plugin` setup, and plugin hooks run in `<plugin-root>`.

## Custom agents

- **Discovery**: global roles live in `~/.gemini/config/agents/` ([subagent](../../../subagent/SKILL.md)). `agy agent` lists **global roles only**; check `.agents/agents/` via `/agents` or `agy --agent <role>`.
- **Built-ins & limits**: `self`, `research`, `image-generator`, `/browser`, user-only `/swarm` (`@<name> <msg>`). Custom roles need explicit tool allowlists (`send_message`/`manage_task` auto-added), resolve relative paths from agent dir, and omit headless `init.tools` ([cross-harness-agents](../cross-harness-agents.md)).

## Top Links

- [CLI reference](https://antigravity.google/docs/cli/reference/) · [Features](references/features.md) · [Changelog](https://antigravity.google/docs/changelog) · [Settings](https://antigravity.google/docs/settings?tab=cli) · [Permissions](https://antigravity.google/docs/permissions?tab=cli) · [Subagents](https://antigravity.google/docs/subagents/)
