---
name: chezmoi
description: "Manage chezmoi sources, templates, diffs, and apply in fmind/dot."
---

# Chezmoi Source Standard

Edit chezmoi sources here per `AGENTS.md`. Direct edits under `~/.config` or `~/.gemini` are overwritten on the next apply, and [mise](../../../skills/mise/SKILL.md) tasks wrap chezmoi commands.

## Naming

- Pick the target type first, then attributes in [source-state reference](https://www.chezmoi.io/reference/source-state-attributes/) order (`private_` before `dot_`, since the wrong order yields a literal filename).
- Register global skill links at `dot_agents/skills/symlink_<name>.tmpl` ([dot-skills](../dot-skills/SKILL.md)).
- Use `# chezmoi:modify-template` for shell profile modifiers, and store host-shared JSON/JSONC configs as plain specs under `configs/` merged by `dot sync`.

## Workflow

### 1. Import an existing file

- Import targets with `chezmoi add`, which infers source attributes automatically.
- Keep `[add] secrets = "error"` so plain `add` rejects files containing secrets.

```bash
chezmoi add <target>
```

### 2. Preview changes

- Run `mise run diff` to preview `chezmoi diff --force --no-pager` plus `dot sync --diff` when no target path is given.
- Pass a target path to narrow the diff.

```bash
mise run diff
# narrow to one target:
mise run diff -- <target>
```

### 3. Validate template rendering

- Dry-run rendering against a temporary config and destination on the host OS.
- Exercise changed Linux and macOS branches separately, and report any unexercised branch.

```bash
mise run check:chezmoi
```

### 4. Check repeatability and hooks

- Verify existing-target and second-pass modifier behavior in `tests/workstation/test_shell_modifiers.py` and `tests/workstation/test_harness_config.py`.
- Verify `run_*` and `systemd/user` hook behavior per [lifecycle](references/lifecycle.md).

### 5. Apply and fold target edits

- Apply sources with `mise run apply`, which runs `chezmoi apply --force` and syncs SHA-pinned theme and font externals per [lifecycle](references/lifecycle.md).
- Fold manual target edits such as `~/.config/nvim/lazy-lock.json` back into the source tree via `chezmoi re-add`.
- Never re-add `mise.lock`, which `mise run lock` owns.

```bash
mise run apply
# fold manual target edits back to source:
chezmoi re-add --source "$(pwd -P)" <target>
```

### 6. Diagnose drift

- Check workstation status and managed or unmanaged targets, and use [installed-link recovery](../dot-skills/references/installed-links.md) or [dot-cli](../../../skills/dot-cli/SKILL.md) when links drift.

```bash
mise run doctor
chezmoi managed
chezmoi unmanaged
```

## Gotchas

- **Modifiers vs JSON specs**: Shell modifiers read `.chezmoi.stdin` via `managed-block.tmpl`. Host-shared JSON/JSONC configs stay plain dprint-formatted files in `configs/` applied by `run_after_dot-sync.sh`.
- **Keep secrets out of the repo**: Never store secrets or `*.age` files in this public source tree. Store local scoped keys in `0600` `~/.config/dot/secrets/` via `with-secret` ([secret setup](../../../README.md#secret-management), [code-security](../../../skills/code-security/references/code-review/GUIDE.md)).
- **Escape foreign `{{ ... }}` delimiters**: Write ``{{`{{ .Destination }}`}}`` (including in `.chezmoi.toml.tmpl`) and verify with `chezmoi execute-template < file`.
- **`.chezmoiignore` uses templated doublestar target patterns**: It skips repo-only paths (`dot/`, `skills/`, `AGENTS.md`) and OS-specific targets (dot-prefixed sources like `.github/` are skipped automatically). Leading `!` negates ignoring and wins regardless of order.
- **Retire targets via `.chezmoiremove`**: Deleting a source file leaves its deployed target behind, so list retired target globs in `.chezmoiremove`.
- **Guard shared-directory removals**: Wrap shared entries like skill links with `lstat` and `readlink` checks pointing to this checkout so third-party packages survive, and prune entries once retired everywhere.
- **Bootstrap config template**: `.chezmoi.toml.tmpl` seeds `~/.config/chezmoi/chezmoi.toml` on `chezmoi init` with `promptStringOnce` host data, `[add] secrets = "error"`, and `[edit] apply = true`.

## Documentation

- [chezmoi reference](https://www.chezmoi.io/reference/)
- [source-state attributes](https://www.chezmoi.io/reference/source-state-attributes/)
- [templating](https://www.chezmoi.io/user-guide/templating/)
- [releases](https://github.com/twpayne/chezmoi/releases)
