---
name: chezmoi
description: "Manage chezmoi sources, templates, diffs, and apply in fmind/dot."
---

# Chezmoi Source Standard

Edit chezmoi sources here per [AGENTS.md](../../../AGENTS.md), never deployed targets such as `~/.config` or `~/.gemini`.

## Workflow

### 1. Choose source shape or import

- Pick the target type first, then attributes in [source-state](https://www.chezmoi.io/reference/source-state-attributes/) order (`private_` before `dot_`).
- Put host-shared JSON/JSONC specs and managed shell blocks (`shell.yaml`) in [configs/](../../../configs/) for `dot sync`.
- Global skills under `skills/<name>/SKILL.md` are linked into `~/.agents/skills/` automatically by `dot sync` ([dot-skills](../dot-skills/SKILL.md)).
- Import existing files with `chezmoi add`, keeping `[add] secrets = "error"` so secrets are rejected.

```bash
chezmoi add <target>
```

### 2. Preview and validate rendering

- Preview pending diffs and dry-run rendering against an isolated destination.
- Exercise changed Linux and macOS branches separately and report any unexercised branch.

```bash
mise run diff
# narrow to one target:
mise run diff -- <target>
mise run check:chezmoi
```

### 3. Test modifiers and hooks

- Verify existing-target and second-pass behavior in `tests/workstation/test_shell_modifiers.py`, `tests/workstation/test_harness_config.py`, and `dot/tests/test_sync.py`.

### 4. Apply and fold manual edits

- Apply sources via `mise run apply`, which also runs `run_after_dot-sync.sh` (`dot sync` plus `dot trust all`).
- Fold manual target updates like `~/.config/nvim/lazy-lock.json` back with `chezmoi re-add`.
- Never `re-add` `mise.lock`, which `mise run lock` owns.

```bash
mise run apply
# fold manual target edits back to source:
chezmoi re-add --source "$(pwd -P)" <target>
```

### 5. Diagnose drift

- Check workstation health and managed state, and use [dot-skills](../dot-skills/SKILL.md#gotchas) when installed skill links drift.

```bash
mise run doctor
chezmoi managed
chezmoi unmanaged
```

## Gotchas

### Sources and templates

- **Keep secrets out of the repo**: Never commit secrets or `*.age` files, and store local keys via `with-secret` ([README](../../../README.md#secret-management)).
- **Escape foreign `{{ ... }}` delimiters**: Write ``{{`{{ .Destination }}`}}`` and verify with `chezmoi execute-template < file`.
- **`.chezmoiignore` negation**: Leading `!` overrides ignore patterns regardless of order.
- **Retire targets via `.chezmoiremove`**: Deleting a source file leaves its target behind, so remove targets explicitly in `.chezmoiremove`.
- **Pruned retired skill symlinks**: `dot sync` automatically unlinks broken `~/.agents/skills/<name>` symlinks owned by this checkout while leaving foreign links untouched ([dot-skills](../dot-skills/SKILL.md)).

### Hooks and runtime

- **Hooks (`run_*`)**: Plain scripts run every apply, while `once_` and `onchange_` rerun only on content hash changes.
- **Systemd daemon safety**: Never restart `antigravity-cli-daemon.service` on apply because active Remote Control sessions may run inside it.
- **External SHA pins**: `fmind/theme` and font archives fail apply on checksum mismatch; `mise run upgrade` advances `fmind/theme` via `theme_pin.py`, while font archives are updated manually.
- **Headless-safe defaults**: `dot_local/bin/executable_nvim-tty` exits `1` without a TTY, and `dot_config/zellij/config.kdl` forces `TERM "xterm-256color"` ([notifications](../../../skills/agent-harnesses/references/notifications.md)).

## Documentation

- [source-state attributes](https://www.chezmoi.io/reference/source-state-attributes/)
- [templating](https://www.chezmoi.io/user-guide/templating/)
- Companion skills: [dot-skills](../dot-skills/SKILL.md), [dot-cli](../../../skills/dot-cli/SKILL.md), [mise](../../../skills/mise/SKILL.md).
