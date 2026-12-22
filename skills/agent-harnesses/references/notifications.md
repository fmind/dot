---
name: notifications
description: "Zellij OSC 7501 turn attention, push alerts, brain context hooks."
---

# Turn Attention and Hooks

On `fmind/dot`, Zellij's built-in `attention` mode tracks coding-agent turns via `OSC 7501` and forwards terminal alerts (`OSC 9/777/99`) to Ghostty.

Restart open harnesses after config changes.

## Attention & Notification Routing

### Zellij configuration

- **Canonical source**: [dot_config/zellij/config.kdl](https://github.com/fmind/dot/blob/main/dot_config/zellij/config.kdl) enables `attention` desktop notifications (`needs_you`, `failed`, `done`) with command tracking and startup card.
- **Protocol default**: It leaves `host_notification_protocol` at Zellij's default `"auto"` (omitting any override) so pane OSC alerts forward to Ghostty.
- **PTY colors and bindings**: It forces `TERM "xterm-256color"` and binds attention navigation in `shared` mode so shortcuts work inside Locked mode (`Ctrl g`).

### Inside Zellij (`OSC 7501` and `OSC 9;4`)

| Host        | Turn attention and alert behavior                                                                                                                                                                                                                   |
| ----------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Antigravity | Emits `OSC 7501` natively, stays working while waiting on non-daemon subagents or tasks, sends conversation titles, and enables `OSC 9;4` in `tmux` via `AGY_CLI_OSC94`.                                                                            |
| Pi          | Detects Zellij's `OSC 7501` query, supports `PI_PROGRAM_STATUS=1`, and seeds `terminal.showTerminalProgress: true` under `defaults` (not `managed`) in [configs/pi-settings.json](https://github.com/fmind/dot/blob/main/configs/pi-settings.json). |
| Copilot     | Emits `OSC 7501` natively while [dot-harness](https://github.com/fmind/dot/blob/main/dot_local/bin/executable_dot-harness) sets `COPILOT_DISABLE_DESKTOP_NOTIFICATIONS=1` so Zellij owns alerts without duplicates.                                 |

- **Optional Pi alerts**: If opted into `fmind/pi-extensions`, `notify.ts` skips `OSC 777/99` inside Zellij to avoid duplicate popups.

### Outside Zellij and Remote Control

- **Direct terminal alerts**: Outside Zellij, `agy` (`notifications: true`), `copilot` (`terminalNotifications: true`), and optional Pi `notify.ts` (`fmind/pi-extensions`) emit `OSC 777/99` directly.
- **Remote Control push**: Antigravity Remote Control keeps `enableNotificationsForSpecialEvents: true`.

## Brain Session Context Hooks

- **Hook lifecycle**: A brain setup can install an `agy` `SessionStart` hook in `~/.gemini/config/hooks.json` injecting a persistent `systemMessage`, whereas `PreInvocation` fires on every model call per the [Brain Framework operations guide](https://fmind.github.io/brain-framework/operations/).
- **Permissions**: Keep `~/.gemini/config/hooks.json` at `0600` without touching host or brain hooks.
- **Multi-tenant isolation**: Gate brain hook output on canonicalized `realpath` containment under a trusted tenant root directory (with repo owner only as an extra AND-condition), and keep client skills project-local per [project-setup](project-setup.md).
