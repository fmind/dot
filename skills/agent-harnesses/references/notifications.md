---
name: notifications
description: "Zellij OSC 7501 turn attention, push alerts, brain context hooks."
---

# Turn Attention and Hooks

On `fmind/dot`, Zellij 0.46's built-in `attention` mode tracks coding-agent turns via OSC 7501 and forwards native terminal notifications (`OSC 9/777/99`) to Ghostty for OS popups. Restart open harnesses after config changes.

- **Zellij attention & PTY colors (`dot_config/zellij/config.kdl`)**: sets `env { TERM "xterm-256color" }` (keeps panes 256-color even when launched from agent `TERM=dumb` shells), `host_notification_protocol "auto"` (forwards pane OSC alerts to Ghostty for native OS popups), `attention.startup_card "attention"`, `attention.idle_rule "watched"`, `attention.track_commands true`, and `attention.desktop_notifications` (`needs_you`, `failed`, `done`) all `true`. It also binds `Alt i` (`GoToNextAttention`) and `Alt Shift i` (`ToggleSessionCard`) in `shared` so both work in Locked mode (`Ctrl g`), and unbinds `Alt o` in `shared_except "locked"`.
- **Inside Zellij (OSC 7501)**: `agy`, `copilot`, and `pi` emit OSC 7501 attention states natively inside Zellij 0.46 (`agy` `1.5.10+` stays working while waiting on non-daemon subagents/tasks, and `pi` detects Zellij's OSC 7501 query automatically and supports `PI_PROGRAM_STATUS=1`). Pi's `notify.ts` skips OSC 777/99 inside Zellij and `copilot.fish` sets `COPILOT_DISABLE_DESKTOP_NOTIFICATIONS=1` (Copilot falls back to the OS backend inside Zellij) so Zellij owns desktop alerts without duplicate popups.
- **Outside Zellij (OSC 777/99)**: `agy` (`notifications: true`), `copilot` (`terminalNotifications: true`), and Pi's `notify.ts` emit terminal notifications directly.
- **Preserved mobile / Remote Control push**: Antigravity Remote Control keeps `enableNotificationsForSpecialEvents: true`.
- **Brain session context & multi-tenant isolation**: a brain's setup can install a `SessionStart` context hook for agy in `~/.gemini/config/hooks.json` that injects a persistent `systemMessage`, whereas `PreInvocation` fires on every model call (see the Brain Framework [operations guide](https://fmind.github.io/brain-framework/operations/)). `fmind/dot` merges only its own `fmind-dot-guard` entry via `configs/antigravity-hooks.json` and `dot sync` (preserving host/brain hooks at `0600`). On multi-tenant workstations, gate brain hook output on canonicalized (`realpath`) containment under a trusted tenant root directory (with repo owner only as an extra AND-condition), and keep client skills project-local per [project-setup](project-setup.md).
