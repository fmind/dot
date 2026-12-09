# Chezmoi Target Lifecycle and Machine Conventions

Operational details for hooks, modifiers, externals, systemd units, workstation targets, and managed AI harness configs in `fmind/dot` ([parent skill](../SKILL.md)).

## Hooks and repeatability

- **Repeatable modifiers**: verify existing-target and second-pass behavior in `tests/workstation/`.
  - Shell and profile modifiers (`managed-block.tmpl`): `test_shell_modifiers.py`.
  - Host-shared JSON/JSONC configs (`configs/*.json` via `dot sync`): `dot/tests/test_sync.py` and `test_harness_config.py`.
- **`run_*` scripts**: plain hooks execute on every apply, while `once_` and `onchange_` rerun only when template or content hashes change.

### Linux user services and macOS LaunchAgents

- **Linux (`systemd --user`)**: link services in `dot_config/systemd/user/default.target.wants` and timers in `timers.target.wants`. `run_after_systemd-user-reload.sh` fingerprints deployed unit files plus the `agentsview` binary into `${XDG_CACHE_HOME:-~/.cache}/fmind-dot/systemd-user.stamp`, runs `systemctl --user daemon-reload`, restarts `agentsview.service` and starts `agentsview-audit.timer` when `agentsview` is installed, and starts `antigravity-cli-daemon-update.timer` without poisoning state on bare applies or headless runs. Never restart `antigravity-cli-daemon.service` during apply because active Remote Control sessions may run inside it; print a manual restart hint instead.
- **macOS (`launchd`)**: `private_Library/private_LaunchAgents/` deploys `dev.fmind.agentsview.plist` and `dev.fmind.agentsview-audit.plist` (`Umask 63`, ignored off macOS via `.chezmoiignore`). `run_after_launchd-agents-reload.sh` fingerprints both plists and the `agentsview` version into `${XDG_CACHE_HOME:-~/.cache}/fmind-dot/launchd-agents.stamp`, runs `bootout` -> `~/.local/libexec/agentsview-audit --cap-logs --create` (`dir_fd`/`O_NOFOLLOW` `0600` log capping) -> `bootstrap` (with one retry) only when a GUI domain is active.

## Managed workstation targets

- **External pins**: `fmind/theme` commit and font archives use SHA-256 externals, so checksum mismatches fail `chezmoi apply`. `mise run upgrade` bumps the theme pin only when every `COPIED` block and `RAW_COPIES` file in `dot/dot_tasks/theme_pin.py` matches.
- **Headless-safe `EDITOR`**: `dot_local/bin/executable_nvim-tty` opens `nvim` only when stdin and stdout are TTYs and exits `1` cleanly in headless agent shells.
- **Neovim lockfile (`dot_config/nvim/`)**: fold plugin bumps back from `~/.config/nvim/lazy-lock.json` via `chezmoi re-add --source "$(pwd -P)"` (symlinked targets require a resolved repo path). Never `re-add` `mise.lock`. Regenerate it with `mise run lock`.
- **Zellij (`dot_config/zellij/config.kdl`)**: sets `env { TERM "xterm-256color" }` so panes launched from `TERM=dumb` agent shells keep 256-color PTYs. See [notifications](../../../../skills/agent-harnesses/references/notifications.md) for `host_notification_protocol` and desktop attention alerts.

## Managed AI harness configs (`fmind/dot`)

Edit repo sources (`configs/*.json` for host-shared JSON/JSONC files, plain source files for static configs) and run `mise run apply`. Host model, account, and trust choices survive apply. `run_after_dot-sync.sh` runs `dot sync` to merge `configs/*.json` before `run_after_dot-trust.sh`.

### Shared guard policy

- `dot_agents/guard-policy.json` deploys to `~/.agents/guard-policy.json` as the single fail-closed policy loaded by `guard.py` (used by Antigravity and Copilot hooks directly, and by Pi via `fmind/pi-extensions` `guard.ts`).

### Antigravity

- **Settings & remote config**: `configs/antigravity-settings.json` and `configs/antigravity-remote.json` merge managed CLI and Remote Control defaults while preserving host choices.
- **Keybindings**: `configs/antigravity-keybindings.json` merges Zellij-safe `Alt` bindings while preserving agy's generated defaults.
- **Hooks**: `configs/antigravity-hooks.json` merges `fmind-dot-guard` (`~/.gemini/antigravity-cli/guard.py`, `0600`) without dropping Brain Framework `SessionStart` or host hooks.
- **Shell wrapper**: `dot_config/fish/functions/agy.fish` isolates mise shims and disables interactive prompts.

### Copilot

- **Settings & LSPs**: `configs/copilot-settings.json` merges managed defaults (JSONC) and `private_dot_copilot/lsp-config.json` configures the shared `ty` server.
- **Hooks**: `configs/copilot-hooks.json` deploys `~/.copilot/hooks/fmind-dot-guard.json` (`0600`), running `guard.py copilot` on `preToolUse`.
- **Folder trust**: `dot trust` manages `~/.copilot/config.json` `"trustedFolders"`.
- **Shell wrapper**: `dot_config/fish/functions/copilot.fish` sets `COPILOT_DISABLE_LOGIN_SHELL_ENV=1` and disables Copilot desktop notifications inside Zellij.

### Pi

- **Settings & keybindings**: `configs/pi-settings.json` and `configs/pi-voice.json` merge defaults, pinned packages, and deferred voice file exposure. `private_dot_pi/private_agent/private_keybindings.json` sets Zellij-safe `Alt` bindings.
- **Extensions & wrapper**: custom extensions ship via the commit-pinned `fmind/pi-extensions` package in `configs/pi-settings.json`, and `dot_config/fish/functions/pi.fish` isolates mise shims.
