# AGENTS.md

`fmind/dot` manages dotfiles for AI-CLI, Python, and Go development on Linux and macOS.

## Principles

- **Sources only**: `chezmoi apply --force` overwrites deployed targets ([chezmoi](.agents/skills/chezmoi/SKILL.md)).
- **Exclude local config**: Keep `~/.config/dot.yaml`, `~/.config/git/config.*`, and private IDs out of this public repo.
- **Zero secrets in Git**: Never commit secrets or `*.age` files, and scope runtime keys via `dot secret`.
- **Stay in user space**: Never use `sudo`, and install tools with `mise` instead.
- **Regenerate locks only**: Never hand-edit or format lockfiles. Run `mise run lock` or `mise run upgrade` ([mise](skills/mise/SKILL.md)).
- **One owner for docs**: Keep [README.md](README.md) user-facing, `mise.toml` for tasks and pins, and procedures in skills ([docs](skills/docs/SKILL.md)).
- **Checkout vs installed CLI**: Test uncommitted CLI edits via `go -C dot run ./cmd/dot <cmd>` before `mise run deploy` ([dot-development](.agents/skills/dot-development/SKILL.md)).

## Commands

- **Full CI gate**: `mise run all` (runs `check`, `test`, `build`). List tasks via `mise tasks`.
- **Format sources**: `mise run format` (formats code, configs, docs, and skill guide indexes).
- **Focused checks & tests**: `mise run check:<area>` or `go -C dot test ./internal/<pkg>` (`./tests/workstation`, `./tests/skills`).
- **Context budget**: `dot context --source . --project .` ([dot-skills](.agents/skills/dot-skills/SKILL.md)).
- **Preview & apply**: `mise run diff` and `dot sync --source . --diff`, then `mise run apply`.
- **Workflow skills**: Use `.agents/skills/` for `chezmoi`, `dot-development`, `dot-skills`, and `dot-release`.
