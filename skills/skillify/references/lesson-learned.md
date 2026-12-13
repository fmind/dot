---
name: lesson-learned
description: "Turn session corrections and decisions into minimal edits to checks, skills, AGENTS.md, or decision logs."
---

# Lesson Learned

Route durable session lessons to one canonical owner without rule bloat. Surface proposals under out-of-scope `Suggestions` (or when asked) after corrections, repeated instructions, non-obvious traps, or durable approved decisions, never after routine implementations. [Skillify](../SKILL.md) owns skill and guide authoring, [trim](trim.md) owns shortening, and [AGENTS.md guidance](../../docs/references/repository/references/agents.md) owns layer boundaries.

## Workflow

### 1. Collect and filter candidates

- Gather corrections, recurring `fmind-review-*` `P1` findings (`>= 2` occurrences across diffs or sessions), approved decisions with reasons, repeated prompts, workarounds, and stale or ignored rules, stripping session paths, one-off values, and secrets.
- After publishing high-stakes docs or announcements, diff human-edited final copies, comments, and thread replies against draft templates, grouping sanitized findings into four buckets (**clearer formulations**, **deleted noise**, **recurring reader questions/FAQ**, and **technical edge cases**) to generalize back into templates, skills, and reviewer personas.
- Keep only recurring pitfalls not already covered, treating ignored existing rules as wording or placement bugs rather than missing rules.

```bash
rg -i '<keyword>' AGENTS.md ~/.agents/AGENTS.md ~/.agents/skills/*/ .agents/skills/
```

### 2. Select one owner, strongest first (invariant-only ratchet)

- **Hard mechanical gate** (objective binary invariants: security, privacy, syntax, schemas, broken wiring or links, duplicate names, unambiguous slop): `ast-grep` rule (`sgconfig.yml` + `.ast-grep/rules/*.yml` + `ast-grep test`), `import-linter`, Ruff or ty config, regression test, or code default.
- **Advisory smell sensor** (exit `0` warnings for continuous proxies like file LOC, `AGENTS.md` or skill tokens, long bullets, boilerplate, or CI sprawl): Vale warnings or `dot context` warnings, never hard-failing CI on length or taste.
- **Owning skill or reviewer**: Route to the owning skill (via [skillify](../SKILL.md)) or `fmind-review-*` rubric for context-dependent judgment.
- **Instructions or decision log**: Project `AGENTS.md` for repo invariants not expressible statically, global persona (`dot_agents/AGENTS.md` in `fmind/dot`), or a decision log via [bf](../../bf/SKILL.md) for dated choices and "do not re-raise" calls.

### 3. Sharpen, propose, and apply after approval

- Tighten or replace existing lines and prune obsoleted text before adding anything new, confirming budgets pass (`dot context --project .`, plus `--source .` in `fmind/dot`).
- Surface brief proposals under out-of-scope `Suggestions` naming owner path and change (or exact diffs when asked), then apply only after explicit user approval and run the owner's checks (`pytest`, `mise run check:skills`, formatters).

## Gotchas

- **Say "no lesson" plainly**: Report nothing to promote when nothing durable changed.
- **Avoid host-only memory**: Keep durable rules out of single-host stores like Claude `memory/`, touching memory only on request and never deleting memory cited by a decision log.
- **Route global `agy` `/learn` edits to `fmind/dot`**: Global `/learn` writes `~/.gemini/GEMINI.md` (overwritten by `chezmoi apply --force`), unmanaged `~/.gemini/config/rules/`, or `~/.gemini/config/skills/` (symlinked to `~/.agents/skills/`). Approve `learning_proposal.md` only at project scope and land global lessons in `fmind/dot`.
