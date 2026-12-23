---
name: context-loads
description: "Count sessions that loaded each catalog skill from local agy, Copilot CLI, and Pi transcripts."
---

# Observed Skill Loads (`dot context loads`)

Count unique sessions that loaded each catalog skill from local agent transcripts (read-only).

Startup discovery budgets live in [context](context.md).

## Commands & flags

| Flag / option    | Effect                                                                          |
| ---------------- | ------------------------------------------------------------------------------- |
| `--days <n>`     | Observation window in days (default `30`, minimum `1`).                         |
| `--skills <dir>` | Catalog directory to measure (default `~/.agents/skills`).                      |
| `--audit <n>`    | Exclude sessions loading `n` or more catalog skills (default `8`, minimum `2`). |
| `-j` / `--json`  | Emit structured JSON using schema `skillify.skill-loads/v2`.                    |

```bash
dot context loads
dot context loads --days 30 --json
dot context loads --skills ./skills
```

## Scanning and privacy

- **Transcript sources**: Reads local `agy` (rolling up subagents via read-only `conversation_summaries.db`), Copilot CLI, and Pi JSONL logs, skipping unreadable entries.
- **Matched reads**: Counts file-read tool calls touching `SKILL.md`, `references/`, `scripts/`, `assets/`, or `templates/` under `skills/<name>/`.
- **Audit exclusion**: Sessions loading at least `--audit` skills increment `sessions` and `audit_sessions_excluded` without incrementing per-skill `loads`.
- **Privacy**: Prints only skill names, counts, and creation dates, never prompts or transcript paths.

## Output and exit codes

- **JSON fields**: Emits `schema` (`skillify.skill-loads/v2`), `days`, `sessions`, `audit_sessions_excluded`, and `skills[]` with `skill`, `loads`, `created`, and `is_new`.
- **Creation dates**: Resolves `created` (`YYYY-MM-DD` or `null`) from Git history with frontmatter `created:` taking precedence, and sets `is_new` within `--days`.
- **Text output**: Lists loaded skills descending, then unloaded skills (appending `(new:YYYY-MM-DD)` for recent ones).
- **Exit codes**: Exits `0` on report, `1` on an unreadable `--skills` directory, and `2` on usage errors (`--days < 1`, `--audit < 2`, or no skills found).
