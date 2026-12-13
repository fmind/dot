# Chezmoi Target Lifecycle and Machine Conventions

Operational details for hooks, modifiers, externals, user services, workstation targets, and managed AI harness configs in `fmind/dot` ([parent skill](../SKILL.md)).

## Hooks and repeatability

- **Repeatable modifiers**: verify existing-target and second-pass behavior in `tests/workstation/`.
  - Shell and profile modifiers (`managed-block.tmpl`): `test_shell_modifiers.py`.
  - Host-shared JSON/JSONC configs (`configs/*.json` via `dot sync`): `dot/tests/test_sync.py` and `test_harness_config.py`.
- **`run_*` scripts**: plain hooks execute on every apply, while `once_` and `onchange_` rerun only when template or content hashes change.

### Linux user services

- **Linux (`systemd --user`)**: link timers in `dot_config/systemd/user/timers.target.wants`.
  - `run_after_systemd-user-reload.sh` fingerprints unit files into `${XDG_CACHE_HOME:-~/.cache}/fmind-dot/systemd-user.stamp`, runs `daemon-reload`, and starts timers safely without poisoning bare or headless applies.
  - Never restart `antigravity-cli-daemon.service` during apply because active Remote Control sessions may run inside it; print a manual restart hint instead.

## Managed workstation targets

- **External pins**: `fmind/theme` commit and font archives use SHA-256 externals, so checksum mismatches fail `chezmoi apply`. `mise run upgrade` advances the pin only when `dot/dot_tasks/theme_pin.py` parity checks pass.
- **Headless-safe `EDITOR`**: `dot_local/bin/executable_nvim-tty` opens `nvim` only when stdin and stdout are TTYs and exits `1` cleanly in headless agent shells.
- **Neovim lockfile (`dot_config/nvim/`)**: fold plugin bumps back via `chezmoi re-add --source "$(pwd -P)" ~/.config/nvim/lazy-lock.json`. Never `re-add` `mise.lock` (`mise run lock` owns it).
- **Zellij (`dot_config/zellij/config.kdl`)**: sets `env { TERM "xterm-256color" }` so panes launched from `TERM=dumb` agent shells keep 256-color PTYs (see [notifications](../../../../skills/agent-harnesses/references/notifications.md)).

## Managed AI harness configs (`fmind/dot`)

Edit repo sources (`configs/*.json` for host-shared JSON/JSONC files, plain source files for static configs) and run `mise run apply`. Host model, account, and trust choices survive apply. `run_after_dot-sync.sh` runs `dot sync` (merging `configs/*.json`, including `configs/docker-config.json`) followed by `dot trust all`.

- **Antigravity**: `configs/antigravity-*.json` merge settings, Remote Control, and Zellij-safe keybindings (`antigravity-hooks.json` unsets retired `fmind-dot-guard` when present without touching host or Brain Framework hooks).
- **Copilot**: `configs/copilot-settings.json` merges lean fallback safety settings, and `dot trust` manages `"trustedFolders"`.
- **Pi**: `configs/pi-settings.json` merges lean fallback privacy and trust settings (`enableAnalytics: false`, `defaultProjectTrust: "ask"`, `theme: "fmind"`).
- **Fish harness wrappers (`dot_config/fish/functions/{agy,copilot,pi}.fish`)**:
  - Delegate to `__dot_run_harness` to keep mise shims ahead of PATH.
  - `copilot.fish` disables desktop notifications inside Zellij, while `COPILOT_DISABLE_LOGIN_SHELL_ENV=1` lives in `dot_config/mise/config.toml` `[env]` (mirrored via `env.fish.tmpl`).
