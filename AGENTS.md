# AGENTS.md

`fmind/dot` manages chezmoi and mise dotfiles for AI-CLI, Python, and Go development on Linux and macOS.

It provides reproducible, user-space developer environments and shared agent workflows from one declarative source tree.

## Principles

### Sources and privacy

- **Edit sources, never `$HOME`**: `chezmoi apply --force` overwrites deployed targets ([chezmoi](.agents/skills/chezmoi/SKILL.md)).
- **Exclude local config**: Keep `~/.config/dot.yaml`, `~/.config/git/config.*`, and private IDs out of this public repo.
- **Zero secrets in Git**: Never commit secrets or `*.age` files, and scope runtime keys via `dot secret`.

### Tools and locks

- **Stay in user space**: Never use `sudo`, and install tools with `mise` instead.
- **Keep global tools minimal**: Put only cross-project CLIs, harnesses, and core tools in `dot_config/mise/config.toml`, and comment project tools kept global or non-obvious picks.
- **Regenerate locks only**: Never hand-edit or format lockfiles. Regenerate them via `mise run lock` or `mise run upgrade` ([mise](skills/mise/SKILL.md)).

### Ownership

- **One owner for docs**: Keep [README.md](README.md) user-facing, `mise.toml` for tasks and pins, and procedures in skills ([docs](skills/docs/SKILL.md)).
- **Upstream themes**: [fmind/theme](https://github.com/fmind/theme) owns palettes, themes, and `DESIGN.md` via `.chezmoiexternal.toml.tmpl`.
- **Checkout vs installed CLI**: `dot` on `PATH` and `mise run doctor` invoke `~/.local/bin/dot`. Test uncommitted CLI edits with `go -C dot run ./cmd/dot <cmd>` before `mise run deploy` ([dot-development](.agents/skills/dot-development/SKILL.md)).

## Commands

### Verify and format

- **Full CI gate**: `mise run all` (runs `check`, `test`, and `build`). List every task via `mise tasks`.
- **Format sources**: `mise run format` (formats code, configs, docs, and skill guide indexes).
- **Focused checks**: `mise run check:<area>` (combine with `:::` or list tasks via `mise tasks`).
- **Focused tests**: `go -C dot test ./tests/workstation`, `go -C dot test ./tests/skills`, or `go -C dot test ./internal/<pkg>` (`mise run test` runs the full suite with coverage).
- **Context budget**: `dot context --source . --project .` ([dot-skills](.agents/skills/dot-skills/SKILL.md)).

### Apply and maintain

- **Preview and apply**: `mise run diff` (chezmoi) and `dot sync --source . --diff` (configs and skills), then `mise run apply` (runs `dot sync` and `run_onchange_after_*` hooks).
- **Deploy CLI**: `mise run deploy` after edits under `dot/`.
- **Refresh locks**: `mise run lock` for all lockfiles, `go -C dot run ./cmd/dot-tasks mise-refresh --tool <name>` for one global tool, or `mise run full` to sync the workstation.
- **Qualify and release**: Follow [dot-release](.agents/skills/dot-release/SKILL.md) (and [subagent](skills/subagent/SKILL.md) for reviewer calibration).

## Layout

### Runtime and configs

- **`configs/`**: Declarative JSON/JSONC specs and `shell.yaml` blocks synced into host-shared files by `dot sync`, which also manages `~/.agents/skills/` links.
- **`dot/`**: Go `dot` CLI, repo-only `dot-tasks`, shared packages, and black-box contract tests (`dot/cmd/`, `dot/cmd/dot-tasks/internal/tasks/`, `dot/internal/`, `dot/tests/`).
- **`dot_config/`**: Tool configs and `vale` prose rules.

### Agent layer

- **`dot_agents/`**: Global `AGENTS.md` and `supagents/` (compiled on apply).
- **`skills/` & `.agents/skills/`**: Global reusable skills and repo-local workflow skills.
