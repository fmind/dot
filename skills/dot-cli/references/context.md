---
name: context
description: "Measure instruction, skill, and subagent discovery budgets in source or installed catalogs, or observed skill loads."
---

# Context Budgets

Measure global and local startup discovery costs for `AGENTS.md`, skills, and subagents (`ceil(characters / 4)` tokens).

## Commands & flags

| Flag / option             | Effect                                                                                                                                                                                                                                            |
| ------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--project <root>`        | Measure `<root>/AGENTS.md`, `<root>/.agents/{skills,supagents}` alongside global scope, plus repo-local `.agents/agents/`, `.github/agents/`, and `.pi/agents/` for global-subagent shadowing. Defaults to `.` (pass the repo root from subdirs). |
| `--source <dot-checkout>` | Measure source `dot_agents/{AGENTS.md,supagents}` and `skills/` instead of installed `~/.agents/{AGENTS.md,skills,supagents}`.                                                                                                                    |
| `--details`               | Add per-entry discovery (`DISC_TOK`) and body (`BODY_TOK`) token costs.                                                                                                                                                                           |
| `--json`                  | Emit char counts, `budgets.{global,local}`, `subagent_budgets.{global,local}`, `totals`, `duplicates`, `duplicate_subagents`, `warnings`, `passed`, and `entries`.                                                                                |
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
- **Symlinks**: Symlinked roots resolving to the same file count once.
- **Collisions and errors**: Distinct files sharing a `name` both count and fail `--check`, and broken symlinks, cycles, or invalid metadata fail fast.

### Offline scope

- **Excluded costs**: Estimates exclude host or plugin catalogs, ancestor or nested `AGENTS.md` files, guide loads, and runtime output.

## Skill loads (`dot context loads`)

Count unique sessions that loaded each catalog skill from local agent transcripts (read-only).

| Flag / option    | Effect                                                                          |
| ---------------- | ------------------------------------------------------------------------------- |
| `--days <n>`     | Observation window in days (default `30`, minimum `1`).                         |
| `--skills <dir>` | Catalog directory to measure (default `~/.agents/skills`).                      |
| `--audit <n>`    | Exclude sessions loading `n` or more catalog skills (default `8`, minimum `2`). |
| `-j` / `--json`  | Emit structured JSON using schema `skillify.skill-loads/v2`.                    |

### Scanning and privacy

- **Transcript sources**: Reads local `agy` (rolling up subagents via read-only `conversation_summaries.db`), Copilot CLI, and Pi JSONL logs, skipping unreadable entries.
- **Matched reads**: Counts file-read tool calls touching `SKILL.md`, `references/`, `scripts/`, `assets/`, or `templates/` under `skills/<name>/`.
- **Audit exclusion**: Sessions loading at least `--audit` skills increment `sessions` and `audit_sessions_excluded` without incrementing per-skill `loads`.
- **Privacy**: Prints only skill names, counts, and creation dates, never prompts or transcript paths.
- **JSON fields**: Emits `schema` (`skillify.skill-loads/v2`), `days`, `sessions`, `audit_sessions_excluded`, and `skills[]` with `skill`, `loads`, `created`, and `is_new`.
- **Creation dates**: Resolves `created` (`YYYY-MM-DD` or `null`) from Git history with frontmatter `created:` taking precedence, and sets `is_new` within `--days`.
- **Text output**: Lists loaded skills descending, then unloaded skills (appending `(new:YYYY-MM-DD)` for recent ones).
- **Exit codes**: Exits `0` on report, `1` on an unreadable `--skills` directory, and `2` on usage errors (`--days < 1`, `--audit < 2`, or no skills found).
