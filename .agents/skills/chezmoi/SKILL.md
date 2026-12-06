---
name: chezmoi
description: "Manage chezmoi sources, templates, diffs, and apply in fmind/dot."
license: MIT
metadata:
  kind: task
  author: Médéric HURIER (Fmind)
  source: github.com/fmind/dot/tree/main/.agents/skills/chezmoi
  created: "2026-07-12"
  updated: "2026-12-06"
---

# Chezmoi Source Standard

Edit sources here per `AGENTS.md`. Edits under `~/.config` or `~/.gemini` are overwritten on the next apply. [mise](../../../skills/mise/SKILL.md) tasks wrap chezmoi commands.

## Naming

Pick the target type first, then attributes in [source-state reference](https://www.chezmoi.io/reference/source-state-attributes/) order (`private_` → `dot_`, since the wrong order yields a literal filename). Repo conventions: global skill links use `dot_agents/skills/symlink_<name>.tmpl` ([dot-skills](../dot-skills/SKILL.md)), shell profile modifiers use `# chezmoi:modify-template`, and host-shared JSON/JSONC configs live as plain specs under `configs/` merged by `dot sync`.

## Workflow

1. **Import an existing file**: `chezmoi add <target>` infers attributes. Keep `[add] secrets = "error"` so plain `add` rejects files containing secrets.
1. **Preview**: `mise run diff` (`chezmoi diff --force --no-pager`, or narrow with `mise run diff -- <target>`).
1. **Validate rendering**: `mise run check:chezmoi` dry-runs against a temporary config and destination on the host OS. Exercise changed Linux/macOS branches separately and report unexercised branches.
1. **Check repeatability & hooks**: verify existing-target/second-pass modifier behavior (`tests/workstation/test_shell_modifiers.py`, `tests/workstation/test_harness_config.py`) and `run_*`/`systemd/user` hooks per [lifecycle](references/lifecycle.md).
1. **Apply & fold target edits**: run `mise run apply` (`chezmoi apply --force`, syncing SHA-pinned theme/font externals per [lifecycle](references/lifecycle.md)). Fold manual target edits such as `~/.config/nvim/lazy-lock.json` back via `chezmoi re-add --source "$(pwd -P)"` (never `mise.lock`, which `mise run lock` owns).
1. **Diagnose**: run `mise run doctor`, `chezmoi managed`, or `chezmoi unmanaged`. See [installed-link recovery](../dot-skills/references/installed-links.md) and [dot-cli](../../../skills/dot-cli/SKILL.md).

## Gotchas

- **Use `# chezmoi:modify-template` for shell profiles, `configs/*.json` + `dot sync` for JSON**: shell modifiers read `.chezmoi.stdin` via `managed-block.tmpl`. Host-shared JSON/JSONC configs stay plain `dprint`-formatted files in `configs/` applied by `run_after_dot-sync.sh`.
- **Keep secrets out of the repo**: never store secrets or `*.age` files in this public source tree. Local scoped keys live in `0600` `~/.config/dot/secrets/` via `with-secret` ([secret setup](../../../README.md#secret-management), [code-security](../../../skills/code-security/references/code-review/GUIDE.md)).
- **Escape foreign `{{ ... }}` delimiters**: write ``{{`{{ .Destination }}`}}`` (including in `.chezmoi.toml.tmpl`) and test with `chezmoi execute-template < file`.
- **`.chezmoiignore`** uses templated doublestar patterns on target paths (not gitignore): skips repo-only paths (`dot/`, `skills/`, `AGENTS.md`) and OS-specific targets (dot-prefixed sources like `.github/` are skipped automatically). Leading `!` negates ignoring and wins regardless of order.
- **Retire targets via `.chezmoiremove`**: deleting a source leaves its deployed target behind, so list retired target globs in `.chezmoiremove` so apply deletes them recursively without prompting. Guard shared-directory entries (like skill links) with `lstat`/`readlink` checks to this checkout so third-party same-name packages survive, and prune entries once retired everywhere.
- **`.chezmoi.toml.tmpl`** seeds `~/.config/chezmoi/chezmoi.toml` on `chezmoi init` (`promptStringOnce` host data, `[add] secrets = "error"`, `[edit] apply = true`).

## Documentation

- [chezmoi reference](https://www.chezmoi.io/reference/) · [source-state attributes](https://www.chezmoi.io/reference/source-state-attributes/) · [templating](https://www.chezmoi.io/user-guide/templating/) · [releases](https://github.com/twpayne/chezmoi/releases)
