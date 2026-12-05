# AGENTS.md

`fmind/dot` manages chezmoi and mise dotfiles for AI-CLI and Python development on Linux and macOS. It provides reproducible, user-space developer environments and shared agent workflows from one declarative source tree.

## Principles

- **Edit sources, never `$HOME`**: `chezmoi apply --force` overwrites deployed targets ([chezmoi](.agents/skills/chezmoi/SKILL.md)).
- **Public repo, zero secrets or PII**: Exclude local config (`~/.config/dot.yaml`, `~/.config/git/config.*`) and private IDs; never commit secrets or `*.age` files and scope runtime keys via `with-secret`.
- **User-space and parallel probes**: Never use `sudo` (use `mise`); run independent checks in parallel (`run_parallel`).
- **Minimal global tools**: Keep cross-project CLIs, harnesses, and core tools in `dot_config/mise/config.toml`; comment project tools kept global and non-obvious picks, and never replace project pins.
- **Regenerate locks, never hand-edit**: Never hand-edit or format `mise.lock`, `dot_config/mise/mise.lock`, `dot_config/mise/locks/`, `dot/uv.lock`, or `dot_local/bin/decision.lock`; regenerate via `mise run lock` ([mise](skills/mise/SKILL.md)).
- **Single owner for docs and themes**: Keep [README.md](README.md) user-facing and procedures in skills ([docs](skills/docs/SKILL.md)); [fmind/theme](https://github.com/fmind/theme) owns palettes, themes, and `DESIGN.md` via `.chezmoiexternal.toml.tmpl`.

## Commands

- **Iterate & apply**: Run targeted checks, then `mise run diff` and `mise run apply` (plus `mise run deploy` after `dot/` edits; list all via `mise tasks`).
- **Docs, skills, persona**: `mise run check:format check:skills check:vale` and `dot context --source . --project .` ([dot-skills](.agents/skills/dot-skills/SKILL.md)).
- **Supagents**: `mise run format:supagents check:supagents` and `uv run --locked --project dot pytest -c dot/pyproject.toml -q tests/workstation/test_reviewer_subagents.py` ([subagent](skills/subagent/SKILL.md)).
- **Code & templates**: Targeted `pytest` and affected `check:*` ([dot-development](.agents/skills/dot-development/SKILL.md)).
- **Tools & releases**: Alphabetize `[tools]` in `dot_config/mise/config.toml`, run `mise run lock`, then `mise run full`; releases follow [dot-release](.agents/skills/dot-release/SKILL.md).

## Layout

- **`dot/` & `tests/`**: `fmind_dot` CLI, `with-secret`, `dot_tasks/`, plus repository, Fish, starter, and contract tests.
- **`dot_agents/`**: Global `AGENTS.md`, `supagents/` (compiled to host targets via root [supagents.yaml](supagents.yaml)), `skills/` links, and `typst/` (`@local/fmind:0.1.0`; `fmind.typ` is upstream-pinned).
- **`skills/` & `.agents/skills/`**: Global reusable skills and repo-local workflow skills (`chezmoi`, `dot-development`, `dot-skills`, `dot-release`).
- **`dot_config/`**: Tool configs and `vale` prose rules.
- **Docs**: [README.md](README.md) owns user setup, auth, and common tasks.
