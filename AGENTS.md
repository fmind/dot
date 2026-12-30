# AGENTS.md

`fmind/dot` manages dotfiles for AI-CLI, Python, and Go development on Linux and macOS.

It keeps one declarative, user-space workstation and shared agent layer, leaving project-specific stacks and client config in their repos.

## Principles

- **Sources only**: `chezmoi apply --force` overwrites deployed targets ([chezmoi](.agents/skills/chezmoi/SKILL.md)).
- **Stay in user space**: Never use `sudo`, and install tools with `mise` instead.
- **Public repo, zero secrets**: Never commit secrets, `*.age` files, private IDs, or local config (`~/.config/dot.yaml`, `~/.config/git/config.*`), and scope runtime keys via `fnox`.
- **Prefer clean breaks**: This is a personal repo, so make clean breaking changes instead of keeping legacy shims or technical debt.
- **Keep automation flat**: Prefer direct, shell-light commands in `mise.toml` and `lefthook.yml`, read-only Go tests in `dot/tests/` (`-tags=online`), and repo mutators in `dot/cmd/dot-ops/` over wrapper scripts or non-template Python.
- **Keep checks proportional**: Reserve hard errors for security, correctness, and contract breaks, leaving stylistic heuristics as advisory warnings or omitting them.
- **Keep skills durable**: Never mirror `--help`, rule lists, task catalogs, or personal repos in `skills/`, frame `dot_agents/supagents/` as personas and lenses rather than checklists, and keep only high-value starter templates.
- **Preserve Linux and macOS parity**: Keep shell snippets Bash-safe, resolve symlinks in path code and tests (`/var` to `/private/var`), and keep lockfiles multi-platform.
- **One owner for docs**: Keep [README.md](README.md) user-facing, `mise.toml` for tasks and pins, and procedures in skills ([docs](skills/docs/SKILL.md)).
- **Regenerate locks only**: Never hand-edit or format lockfiles. Run `mise run lock` or `mise run upgrade` ([mise](skills/mise/SKILL.md)).
- **Checkout vs installed CLI**: Test uncommitted CLI edits via `go -C dot run ./cmd/dot <cmd>` (pass `..` for repo root) before `mise run deploy` ([dot-development](.agents/skills/dot-development/SKILL.md)).

## Commands

- **Full CI gate**: `mise run all` (runs `check`, `test`, `build`). List tasks via `mise tasks`.
- **Format sources**: `mise run format` (formats code, configs, docs, and skill guide indexes).
- **Focused checks & tests**: `mise run check:<area>` or `go -C dot test ./internal/<pkg>` (`./tests/workstation`, `./tests/skills`).
- **Context budget**: `dot context --source . --project .` ([dot-skills](.agents/skills/dot-skills/SKILL.md)).
- **Preview & apply**: `mise run diff` and `dot sync --source . --diff`, then `mise run apply`.
- **Release**: Qualify and publish releases via [dot-release](.agents/skills/dot-release/SKILL.md).

## Layout

- **`dot_agents/`**: Global `AGENTS.md` and `supagents/` (compiled on apply), distinct from repo-only `.agents/`.
- **`skills/` & `.agents/skills/`**: Global reusable skills linked into `~/.agents/skills/` and repo-local workflow skills.
- **`configs/` & `dot_config/`**: Host-shared specs merged by `dot sync`, and plain chezmoi-managed tool configs.
- **`dot/`**: Go `dot` CLI (`cmd/dot/`), repo mutators (`cmd/dot-ops/`), packages (`internal/`), and read-only contract tests (`tests/`).
