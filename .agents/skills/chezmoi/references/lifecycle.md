# Chezmoi Target Lifecycle and Machine Conventions

Operational details for hooks, modifiers, externals, systemd units, workstation targets, and managed AI harness configs in `fmind/dot` ([parent skill](../SKILL.md)).

## Hooks and repeatability

- **Repeatable modifiers**: verify existing-target and second-pass behavior in `tests/workstation/`.
  - Shell and profile modifiers (`managed-block.tmpl`): `test_shell_modifiers.py`.
  - JSON and JSONC modifiers (`config-merge.tmpl`): `test_harness_config.py`.
- **`run_*` scripts**: plain hooks execute on every apply; `once_` and `onchange_` rerun only when template or content hashes change.

### Linux user services and timers

- **Enablement**: link services in `dot_config/systemd/user/default.target.wants` and timers in `timers.target.wants`.
- **Reload hook**: `run_onchange_after_systemd-user-reload.sh.tmpl` hashes the managed units and drop-ins, runs `systemctl --user daemon-reload`, restarts `agentsview.service` and starts `agentsview-audit.timer` when `agentsview` is installed, and starts `antigravity-cli-daemon-update.timer`.
- **No daemon auto-restart**: never restart `antigravity-cli-daemon.service` during apply because active Remote Control sessions may run inside it; print a manual restart hint instead.

## Managed workstation targets

- **External pins**: `fmind/theme` commit and font archives use SHA-256 externals, so checksum mismatches fail `chezmoi apply`. `mise run upgrade` bumps the theme pin only when every `COPIED` block and `RAW_COPIES` file in `dot/dot_tasks/theme_pin.py` matches.
- **Headless-safe `EDITOR`**: `dot_local/bin/executable_nvim-tty` opens `nvim` only when stdin and stdout are TTYs and exits `1` cleanly in headless agent shells.
- **Neovim lockfile (`dot_config/nvim/`)**: fold plugin bumps back from `~/.config/nvim/lazy-lock.json` via `chezmoi re-add --source "$(pwd -P)"` (symlinked targets require a resolved repo path). Never `re-add` `mise.lock`; regenerate it with `mise run lock`.
- **Zellij (`dot_config/zellij/config.kdl`)**: sets `env { TERM "xterm-256color" }` so panes launched from `TERM=dumb` agent shells keep 256-color PTYs. See [notifications](../../../../skills/agent-harnesses/references/notifications.md) for `host_notification_protocol` and desktop attention alerts.

## Managed AI harness configs (`fmind/dot`)

Edit repo sources and run `chezmoi apply --force`. Host model, account, and trust choices survive apply; check each `modify_*` template for exact defaults and managed keys.

### Shared guard policy

- `dot_agents/guard-policy.json` deploys to `~/.agents/guard-policy.json` as the single fail-closed policy loaded by Antigravity (`guard.py`) and Pi (`guard.ts`).

### Antigravity

- **Settings & remote config**: `private_dot_gemini/private_antigravity-cli/modify_private_settings.json` and `private_dot_gemini/private_config/modify_private_config.json` merge managed CLI and Remote Control defaults while preserving host choices.
- **Keybindings**: `modify_private_keybindings.json` sets Zellij-safe `Alt` bindings.
- **Hooks**: `private_dot_gemini/private_config/modify_private_hooks.json` merges `fmind-dot-guard` (`~/.gemini/antigravity-cli/guard.py`, `0600`) without dropping Brain Framework `SessionStart` or host hooks.
- **Shell wrapper**: `dot_config/fish/functions/agy.fish` isolates mise shims and disables interactive prompts.

### Copilot

- **Settings & LSPs**: `private_dot_copilot/modify_private_settings.json` and `modify_lsp-config.json` merge managed defaults and LSP entries.
- **Folder trust**: `dot trust` manages `~/.copilot/config.json` `"trustedFolders"`.
- **Shell wrapper**: `dot_config/fish/functions/copilot.fish` sets `COPILOT_DISABLE_LOGIN_SHELL_ENV=1` and disables Copilot desktop notifications inside Zellij.

### Pi

- **Settings & keybindings**: `private_dot_pi/private_agent/modify_private_settings.json`, `modify_private_pi-voice.json`, and `modify_private_keybindings.json` merge defaults, pinned packages, deferred voice file exposure, and Zellij-safe `Alt` bindings.
- **Extensions & wrapper**: custom extensions live in `private_dot_pi/private_agent/extensions/`, and `dot_config/fish/functions/pi.fish` isolates mise shims.
