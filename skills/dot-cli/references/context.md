---
name: context
description: "Measure instruction, skill, and subagent discovery budgets in source or installed catalogs."
---

# Context Budgets

Measure global and local startup discovery costs for `AGENTS.md`, skills, and subagents (`ceil(characters / 4)` tokens).

## Commands & flags

| Flag / option             | Effect                                                                                                                                                                                                                                            |
| ------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--project <root>`        | Measure `<root>/AGENTS.md`, `<root>/.agents/{skills,supagents}` alongside global scope, plus repo-local `.agents/agents/`, `.github/agents/`, and `.pi/agents/` for global-subagent shadowing. Defaults to `.` (pass the repo root from subdirs). |
| `--source <dot-checkout>` | Measure source `dot_agents/{AGENTS.md,supagents}` and `skills/` instead of installed `~/.agents/{AGENTS.md,skills,supagents}`.                                                                                                                    |
| `--details`               | Add per-file discovery (`DISC_TOK`), body (`BODY_TOK`), and `entries` in text and `--json` output.                                                                                                                                                |
| `--json`                  | Emit char counts, `budgets.{global,local}`, `subagent_budgets.{global,local}`, `totals`, `duplicates`, `duplicate_subagents`, `warnings`, and `passed` (adds `entries` only with `--details`).                                                    |
| `--check`                 | Print one-line `PASS` (or failing table) and exit `1` if any scope budget fails or `duplicates`/`duplicate_subagents` is non-empty.                                                                                                               |
| `-q` / `--quiet`          | Print only `PASS` or errors (`--quiet --details` exits `2`).                                                                                                                                                                                      |

## Budget limits & rules

### Per-scope ceilings

- **Hard limits (strictly exclusive)**: `AGENTS.md` plus skill discovery must stay `< 5,000` tokens (`5000` fails).
- **Subagent discovery**: Subagent index entries (`- <name>: <description>`) must stay `< 2,000` tokens (`2000` fails).
- **Advisory warnings**: Global `AGENTS.md` above `2,200` tokens and local `AGENTS.md` above `1,200` tokens emit non-blocking `warnings` without failing `--check`.
- **Combined totals**: Combined cross-scope totals are informational only.

### Scanning and collisions

- **Recursive discovery**: Scans `SKILL.md` and non-`_` `supagents/*.md` files while skipping host-synced dirs like `synced/` and `_*.md` partials.
- **First-party layout**: First-party packages forbid nested `SKILL.md` and place supporting guides under `references/`.
- **Shadowing detection**: Inspects repo-local `.agents/agents/`, `.github/agents/`, and `.pi/agents/` for names shadowing global subagents.
- **Strict JSON config**: Invalid `.agents/agents.json` fails closed instead of being skipped.
- **Symlinks**: Symlinked roots resolving to the same file count once.
- **Collisions and errors**: Distinct files sharing a `name` both count and fail `--check`, and broken symlinks, cycles, or invalid metadata fail fast.

### Offline scope

- **Excluded costs**: Estimates exclude host or plugin catalogs, ancestor or nested `AGENTS.md` files, guide loads, and runtime output.
