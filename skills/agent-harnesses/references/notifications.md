---
name: notifications
description: "Zellij OSC 7501 turn attention, push alerts, brain context hooks."
---

# Turn Attention and Hooks

On `fmind/dot`, Zellij 0.46's built-in `attention` mode tracks coding-agent turns via OSC 7501 and forwards native terminal notifications (`OSC 9/777/99`) to Ghostty for OS popups. Restart open harnesses after config changes.

## Attention & Notification Routing

- **Zellij attention and PTY colors (`dot_config/zellij/config.kdl`)**: Sets `env { TERM "xterm-256color" }` (keeps panes 256-color even from agent `TERM=dumb` shells) and `host_notification_protocol "auto"` (forwards pane OSC alerts to Ghostty). Enables `attention.startup_card "attention"`, `attention.idle_rule "watched"`, `attention.track_commands true`, and `attention.desktop_notifications` (`needs_you`, `failed`, `done`) all `true`. Binds `Alt i` (`GoToNextAttention`) and `Alt Shift i` (`ToggleSessionCard`) in `shared` so both work in Locked mode (`Ctrl g`), and unbinds `Alt o` in `shared_except "locked"`.
- **Inside Zellij (OSC 7501 & OSC 9;4)**: `agy`, `copilot`, and `pi` emit OSC 7501 attention states natively inside Zellij 0.46 (`agy` `1.5.10+` stays working while waiting on non-daemon subagents and tasks, `1.6.1+` sends the conversation title in the `title` field on every state and enables OSC 9;4 inside `tmux` by default via `AGY_CLI_OSC94`, and `pi` detects Zellij's OSC 7501 query automatically, supports `PI_PROGRAM_STATUS=1`, and manages `terminal.showTerminalProgress: true` for OSC 9;4 progress). Pi's `notify.ts` skips OSC 777/99 inside Zellij and `copilot.fish` sets `COPILOT_DISABLE_DESKTOP_NOTIFICATIONS=1` (Copilot falls back to the OS backend inside Zellij) so Zellij owns desktop alerts without duplicate popups.
- **Outside Zellij (OSC 777/99)**: `agy` (`notifications: true`), `copilot` (`terminalNotifications: true`), and Pi's `notify.ts` emit terminal notifications directly.
- **Preserved mobile and Remote Control push**: Antigravity Remote Control keeps `enableNotificationsForSpecialEvents: true`.

## Brain Session Context Hooks

- **Hook lifecycle**: A brain setup can install an `agy` `SessionStart` hook in `~/.gemini/config/hooks.json` injecting a persistent `systemMessage`, whereas `PreInvocation` fires on every model call (see the Brain Framework [operations guide](https://fmind.github.io/brain-framework/operations/)).
- **Permissions**: Keep `~/.gemini/config/hooks.json` at `0600` without touching host or brain hooks.
- **Multi-tenant isolation**: On multi-tenant workstations, gate brain hook output on canonicalized (`realpath`) containment under a trusted tenant root directory (with repo owner only as an extra AND-condition), and keep client skills project-local per [project-setup](project-setup.md).
