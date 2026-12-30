---
name: antigravity
description: "Workstation Antigravity (agy) managed settings, shared server, permissions, and maintenance."
---

# Antigravity (`agy`) Workstation Deltas

Workstation-specific `fmind/dot` config and ops for Antigravity (`agy`).

Use built-in `antigravity-guide` and `agy-customizations` skills for upstream CLI features, models, hooks, and customization mechanics.

Use [headless-review](../../subagent/references/headless-review.md) for structured headless `agy --agent fmind-review-*` runs.

## Managed Config & Launcher

Never hand-edit `antigravity_state.pbtxt`.

- **Managed templates**: `private_dot_gemini/private_antigravity-cli/modify_private_settings.json` enforces `managed` safety and UX invariants and seeds overridable `defaults`.
- `modify_private_keybindings.json` and `private_dot_gemini/private_config/modify_private_config.json` merge directly on `chezmoi apply`.
- **Harness launcher**: `dot harness` wraps `agy`, `copilot`, and `pi` with clean global mise shims and non-interactive defaults.
- **Ephemeral flags**: Prefer `--model`, `--effort`, `--mode`, `--add-dir`, `-i`, or `--settings` on one-off runs over persistent config changes.
- **Auth**: Keep subscription sign-in (`agy login --status`), avoiding `"modelProvider": "gemini"` unless GCP billing is intended.

## Permissions, Hooks & Alerts

- **Secret-path deny floor**: Host `ask` and `deny` override Always Proceed, and `fmind/dot` denies agent access to secret paths so secrets stay human-only.
- Pass `--sandbox` on untrusted repos (`unsandboxed(...)` is business/enterprise only).
- **Hooks**: `~/.gemini/config/hooks.json` (`0600`) and `.agents/hooks.json` block until exit and fail open on crash.
- Keep brain `SessionStart` hooks gated on canonicalized `realpath` under trusted tenant roots.
- **Zellij turn attention**: `dot_config/zellij/config.kdl` handles `OSC 7501` turn attention and Ghostty alert forwarding natively inside Zellij.

## Shared Server, Remote Control & Maintenance

- **Shared server**: `sharedServer: "auto-start"` attaches tabs to `antigravity-cli-daemon` or `agy server`.
- Use `agy agentview` for offline inspection and `agy --hub` for the local Web UI on port `4400`.
- **Remote Control**: Run `agy remote-control status|start|stop` for headless tunnels (subscription/org auth required, exits `2` under `GEMINI_API_KEY`).
- Chezmoi templates under `private_dot_gemini/private_config/projects/` seed registered Remote Control workspaces on apply.
- The Linux `antigravity-cli-daemon-update.timer` restarts stale self-updated binaries only when active turns are zero.
- **Updates**: Set `AGY_CLI_DISABLE_AUTO_UPDATE=true` or remove `~/.gemini/antigravity-cli/updater/update.lock` if updates stall.

```bash
agy server status
agy server restart --wait
agy --no-server
agy conversations list
agy conversations clean --dry-run --older-than 30d --keep-recent 20
```

## Custom Agents

- **Discovery**: Global reviewer roles live in `~/.gemini/config/agents/` ([subagent](../../subagent/SKILL.md)).
- `agy agent` lists global roles only, so check `.agents/agents/` via `/agents` or `agy --agent <role>`.
