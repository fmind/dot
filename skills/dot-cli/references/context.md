---
name: context
description: "Measure instruction, skill, and subagent discovery budgets in source or installed catalogs."
---

# Context Budgets

Measure startup discovery costs for `AGENTS.md`, skills, and subagents (`ceil(characters / 4)` tokens). Run `dot context --help` for flags.

## Budget limits & rules

- **Hard limits (strictly exclusive)**: `AGENTS.md` plus skill discovery must stay `< 5,000` tokens (`5000` fails).
- **Subagent index limit**: Subagent index entries must stay `< 2,000` tokens (`2000` fails).
- **Advisory warnings**: Global `AGENTS.md` above `2,200` tokens and local `AGENTS.md` above `1,200` tokens or `50` lines warn without failing `--check`.
- **Project shadowing**: `--project <root>` defaults to `.` and checks `.agents/agents/`, `.github/agents/`, and `.pi/agents/` for shadowing.
- **Source scope**: `--source <dot-checkout>` inspects source `dot_agents/` and `skills/`.
- **Flag trap**: `--quiet --details` exits `2`. Use `--details` without `-q` to inspect per-entry `DISC_TOK` and `BODY_TOK`.
- **Layout exclusions**: Forbids nested `SKILL.md` and skips `_*.md` partials and `synced/`.
- **Fail-closed checks**: Fails closed on invalid `.agents/agents.json` or broken symlinks, and fails `--check` on duplicate `name` entries.
- **Offline scope**: Excludes host or plugin catalogs, ancestor or nested `AGENTS.md` files, guide loads, and runtime output.
