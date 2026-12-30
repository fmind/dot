---
name: chezmoi
description: "Manage chezmoi sources, templates, diffs, and apply in fmind/dot."
---

# Chezmoi

Edit chezmoi sources here per [AGENTS.md](../../../AGENTS.md), never deployed targets such as `~/.config` or `~/.gemini`.

## Workflow

### 1. Choose source shape or import

- Pick the target type first, then attributes in [source-state](https://www.chezmoi.io/reference/source-state-attributes/) order (`private_` before `dot_`).
- Put host-shared JSON/JSONC configs and managed shell blocks in `modify_*` templates using `.chezmoitemplates/` (`json-merge.tmpl`, `antigravity-deny.tmpl`, `shell-blocks.tmpl`).
- Put global skills in `skills/<name>/SKILL.md` so `run_onchange_after_skill-links.sh.tmpl` links them into `~/.agents/skills/` ([dot-skills](../dot-skills/SKILL.md)).
- Import existing files with `chezmoi add`, keeping `[add] secrets = "error"` so secrets are rejected.

```bash
chezmoi add <target>
```

### 2. Preview, render, and test

- Preview pending diffs and dry-run rendering against an isolated destination.
- Verify existing-target and second-pass behavior in `dot/tests/workstation/`.

```bash
mise run diff
# narrow to one target:
mise run diff -- <target>
go -C dot test ./tests/workstation
```

### 3. Apply and fold manual edits

- Apply sources via `mise run apply`, running `run_after_*`, `run_once_after_*`, and `run_onchange_after_*` setup hooks.
- Fold manual target updates like `~/.config/nvim/lazy-lock.json` back with `chezmoi re-add`.
- Never `re-add` `mise.lock`, which `mise run lock` owns.

```bash
mise run apply
# fold manual target edits back to source:
chezmoi re-add --source "$(pwd -P)" <target>
```

### 4. Diagnose drift

- Check workstation health and managed state, and use [dot-skills](../dot-skills/SKILL.md#gotchas) when installed skill links drift.

```bash
mise run doctor
chezmoi managed
chezmoi unmanaged
```

## Gotchas

### Sources and templates

- **Escape foreign `{{ ... }}` delimiters**: Write ``{{`{{ .Destination }}`}}`` and verify with `chezmoi execute-template < file`.
- **`.chezmoiignore` negation**: Leading `!` overrides ignore patterns regardless of order.
- **Retire targets via `.chezmoiremove`**: Deleting a source file leaves its target behind, so remove targets explicitly in `.chezmoiremove`.

### Hooks and runtime

- **Hooks (`run_*`)**: Plain scripts run every apply, while `once_` and `onchange_` rerun only on content hash changes.
- **Systemd daemon safety**: Never restart `antigravity-cli-daemon.service` on apply because active Remote Control sessions may run inside it.
- **External SHA pins**: Checksum mismatches fail apply, so advance `fmind/theme` via `mise run upgrade` and update font archives manually.
- **Headless-safe defaults**: `dot_local/bin/executable_nvim-tty` exits `1` without a TTY.

## Documentation

- [dot-skills](../dot-skills/SKILL.md)
- [dot-cli](../../../skills/dot-cli/SKILL.md)
- [mise](../../../skills/mise/SKILL.md)
