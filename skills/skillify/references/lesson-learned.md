---
name: lesson-learned
description: "Turn session corrections and decisions into minimal edits to checks, skills, AGENTS.md, or decision logs."
---

# Lesson Learned

Route durable session lessons to one canonical owner without rule bloat.

## Workflow

### 1. Collect and filter candidates

- **Surface selectively**: Propose lessons under `Suggestions` (or on request) after corrections, repeated traps, or durable decisions, never after routine work.
- **Strip noise**: Collect recurring `fmind-review-*` `P1` hits (`>= 2`), approved decisions, and stale rules while stripping paths, one-off values, and secrets.
- **Fix placement bugs**: Prefer tightening an ignored rule over duplicating it.
- **Harvest edit diffs**: Compare final deliverables against drafts for clearer wording, deleted noise, FAQ gaps, and edge cases.

```bash
rg -i '<keyword>' AGENTS.md ~/.agents/AGENTS.md ~/.agents/skills/*/ .agents/skills/
```

### 2. Select one owner, strongest first

- **Hard mechanical gate**: Encode binary invariants in `ast-grep`, linters, tests, or code defaults.
- **Advisory sensor vs hard check**: Use exit-`0` warnings for continuous proxies (LOC, token targets), reserving hard CI failures for binary gates like `dot context --check` and Vale rules.
- **Owning skill or reviewer**: Route judgment to the owning skill via [skillify](../SKILL.md) or the relevant `fmind-review-*` rubric.
- **Instructions or log**: Put repo invariants in project `AGENTS.md`, persona defaults in `dot_agents/AGENTS.md`, and dated decisions in [bf](../../bf/SKILL.md).

### 3. Propose, apply, and verify

- **Replace before adding**: Prune obsoleted lines before adding new rules.
- **Wait for approval**: List owner path and change under `Suggestions` and apply only after approval.
- **Verify after edits**: Confirm budgets and run the owner's checks and tests.

```bash
dot context --source . --project .
mise run check:skills
```

## Gotchas

- **Say "no lesson" plainly**: Report nothing to promote when nothing durable changed.
- **Avoid host-only stores**: Keep durable rules out of single-host memory (like Claude `memory/`) and global `agy` `/learn` (`~/.gemini/GEMINI.md` is overwritten by `chezmoi apply --force`).
- **Scope proposals**: Approve `learning_proposal.md` only at project scope and land global rules in `fmind/dot`.

## Documentation

- [skillify](../SKILL.md)
- [trim](trim.md)
- [AGENTS.md guidance](../../docs/references/repository/references/agents.md)
- [No AI Slop: A Manifesto](https://gist.github.com/dexhorthy/4cc96f01be5b1208519e75dad250a948)
