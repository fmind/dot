# AGENTS.md

`fmind/dot` manages chezmoi and mise dotfiles for AI-CLI and Python development on Linux and macOS. It provides reproducible, user-space developer environments and shared agent workflows from one declarative source tree.

## Principles

- **Edit sources, never `$HOME`**: `chezmoi apply --force` overwrites deployed targets ([chezmoi](.agents/skills/chezmoi/SKILL.md)).
- **Public repo, zero secrets or PII**: Exclude local config (`~/.config/dot.yaml`, `~/.config/git/config.*`) and private IDs. Never commit secrets or `*.age` files, and scope runtime keys via `with-secret`.
- **User-space and parallel probes**: Never use `sudo` (use `mise`), and run independent checks in parallel (`run_parallel`).
- **Minimal global tools**: Keep cross-project CLIs, harnesses, and core tools in `dot_config/mise/config.toml`. Comment project tools kept global and non-obvious picks, and never replace project pins.
- **Regenerate locks, never hand-edit**: Never hand-edit or format `mise.lock`, `dot_config/mise/mise.lock`, `dot_config/mise/locks/`, or `dot/uv.lock`. Regenerate them via `mise run lock` ([mise](skills/mise/SKILL.md)).
- **Single owner for docs and themes**: Keep [README.md](README.md) user-facing and procedures in skills ([docs](skills/docs/SKILL.md)). [fmind/theme](https://github.com/fmind/theme) owns palettes, themes, and `DESIGN.md` via `.chezmoiexternal.toml.tmpl`.

## Commands

- **Iterate & apply**: Run targeted checks, then `mise run diff` and `mise run apply` (plus `mise run deploy` after `dot/` edits). List all tasks via `mise tasks`.
- **Docs, skills, persona**: `mise run check:format ::: check:skills ::: check:vale` and `dot context --source . --project .` ([dot-skills](.agents/skills/dot-skills/SKILL.md)).
- **Supagents**: `mise run check:supagents` (`chezmoi apply` compiles global profiles) and `uv run --locked --project dot pytest -c dot/pyproject.toml -q tests/workstation/test_reviewer_subagents.py` ([subagent](skills/subagent/SKILL.md)).
- **Code & templates**: Targeted `pytest` and affected `check:*` ([dot-development](.agents/skills/dot-development/SKILL.md)).
- **Tools & releases**: Alphabetize `[tools]` in `dot_config/mise/config.toml`, run `mise run lock`, then `mise run full`. Releases follow [dot-release](.agents/skills/dot-release/SKILL.md).

## Layout

- **`configs/`**: Declarative JSON/JSONC specs merged into host-shared config files by `dot sync`.
- **`dot/` & `tests/`**: `fmind_dot` CLI, `with-secret`, `dot_tasks/`, plus repository, Fish, starter, and contract tests.
- **`dot_agents/`**: Global `AGENTS.md`, shared `guard-policy.json`, `supagents/` (compiled via root [supagents.yaml](supagents.yaml)), `skills/` links, and `typst/` (`@local/fmind:0.1.0`, with `fmind.typ` upstream-pinned).
- **`skills/` & `.agents/skills/`**: Global reusable skills and repo-local workflow skills (`chezmoi`, `dot-development`, `dot-skills`, `dot-release`).
- **`dot_config/`**: Tool configs and `vale` prose rules.
