---
name: context
description: "Measure instruction, skill, and subagent discovery budgets in source or installed catalogs."
---

# Context Budgets

Measure startup discovery costs for `AGENTS.md`, skills, and subagents (`ceil(characters / 4)` tokens).

Run `dot context --help` for full flags (`--project`, `--source`, `--details`, `--json`, `--check`, `-q`).

## Key flag traps

- **`--project <root>`**: Defaults to `.` (pass repo root from subdirs) and checks `.agents/agents/`, `.github/agents/`, and `.pi/agents/` for shadowing.
- **`--source <dot-checkout>`**: Reads `dot_agents/{AGENTS.md,supagents}` and `skills/` instead of installed `~/.agents/`.
- **`--quiet --details`**: Exits `2`. Use `--details` only without `-q` to inspect `DISC_TOK`, `BODY_TOK`, and `entries`.

## Budget limits & rules

- **Hard limits (strictly exclusive)**: `AGENTS.md` plus skill discovery must stay `< 5,000` tokens (`5000` fails).
- **Subagent limit**: Subagent index entries must stay `< 2,000` tokens (`2000` fails).
- **Advisory warnings**: Global `AGENTS.md` above `2,200` tokens and local `AGENTS.md` above `1,200` tokens warn without failing `--check`.
- **Cross-scope totals**: Combined totals are informational only.
- **Recursive discovery**: Scans `SKILL.md` and non-`_` `supagents/*.md` while skipping host-synced dirs like `synced/` and `_*.md` partials.
- **First-party layout**: Forbids nested `SKILL.md` and places supporting guides under `references/`.
- **Strict config and symlinks**: Invalid `.agents/agents.json` fails closed, and broken symlinks or cycles fail fast.
- **Symlink dedupe**: Symlinked roots resolving to the same file count once.
- **Collisions**: Distinct files sharing a `name` both count and fail `--check`.
- **Offline scope**: Excludes host or plugin catalogs, ancestor or nested `AGENTS.md` files, guide loads, and runtime output.
