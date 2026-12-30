# AGENTS.md

`fmind/dot` manages dotfiles for AI-CLI, Python, and Go development on Linux and macOS.

It keeps one declarative, user-space workstation and shared agent layer, leaving project-specific stacks and client config in their repos.

## Principles

- **Sources only**: `chezmoi apply --force` overwrites deployed targets ([chezmoi](.agents/skills/chezmoi/SKILL.md)).
- **Stay in user space**: Never use `sudo`, and install tools with `mise` instead.
- **Public repo, zero secrets**: Never commit secrets, `*.age` files, private IDs, or local config (`~/.config/dot.yaml`, `~/.config/git/config.*`), and scope runtime keys via `fnox`.
- **Prefer clean breaks**: This is a personal repo, so make clean breaking changes instead of keeping legacy shims or technical debt.
- **Standard tools first, thin `dot` glue**: Adopt maintained standard tools (`mise`, `chezmoi`, `fnox`, **OpenTofu**, standard linters) before writing custom code, keeping `dot/` to thin workstation glue with no simple standard equivalent.
- **Keep automation flat**: Prefer direct, shell-light commands in `mise.toml` and `lefthook.yml`, read-only Go tests in `dot/tests/` (`-tags=online`), and repo mutators in `dot/cmd/dot-ops/` over repo wrapper scripts or Python outside portable `skills/*/scripts/` helpers.
- **Keep checks proportional**: Enforce security, correctness, and contract invariants via standard linters and `dot/tests/`, leaving style or heuristic checks advisory or omitted and avoiding rigid custom AST or diff police.
- **Keep skills durable**: Keep `skills/` to compact deltas and structure-only starters that guide agents without rigid templates, never mirroring `--help`, rule lists, task catalogs, or personal repos, and framing `dot_agents/supagents/` as personas rather than checklists.
- **Build for real demand**: Keep `dot/` and `skills/` to a small, powerful core backed by a real consumer, validating new checks, templates, or conventions on one repository before spreading them.
- **Preserve Linux and macOS parity**: Keep shell snippets Bash-safe, resolve symlinks in path code and tests (`/var` to `/private/var`), and keep lockfiles multi-platform.
- **One owner for docs**: Keep [README.md](README.md) user-facing, `mise.toml` for tasks and pins, and procedures in skills ([docs](skills/docs/SKILL.md)).
- **Regenerate locks only**: Never hand-edit or format lockfiles. Run `mise run lock` or `mise run upgrade` ([mise](skills/mise/SKILL.md)).
- **Checkout vs installed CLI**: Test uncommitted CLI edits via `go -C dot run ./cmd/dot <cmd>` (pass `..` for repo root) before `mise run deploy` ([dot-development](.agents/skills/dot-development/SKILL.md)).

## Commands

- **Full CI gate**: `mise run all` (runs `check`, `test`, `build`). List tasks via `mise tasks`.
- **Format sources**: `mise run format` (formats code, configs, docs, and skill guide indexes).
- **Focused checks & tests**: `mise run check:<area>` or `go -C dot test ./internal/<pkg>` (`./tests/workstation`, `./tests/skills`).
- **Context budget**: `dot context --source . --project .` ([dot-skills](.agents/skills/dot-skills/SKILL.md)).
- **Preview & apply**: `mise run diff`, then `mise run apply`.
- **Release**: Qualify and publish releases via [dot-release](.agents/skills/dot-release/SKILL.md).

## Layout

- **`dot_agents/`**: Global `AGENTS.md` and `supagents/` (compiled on apply), distinct from repo-only `.agents/`.
- **`skills/` & `.agents/skills/`**: Global reusable skills linked into `~/.agents/skills/` and repo-local workflow skills.
- **`dot_config/` & `modify_*`**: Plain chezmoi-managed tool configs, `.chezmoitemplates/` merge helpers, and host-shared `modify_` templates.
- **`dot/`**: Go `dot` CLI (`cmd/dot/`), repo mutators (`cmd/dot-ops/`), packages (`internal/`), and read-only contract tests (`tests/`).
