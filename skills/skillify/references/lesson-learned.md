---
name: lesson-learned
description: "Turn session corrections and decisions into minimal edits to checks, skills, AGENTS.md, or decision logs."
---

# Lesson Learned

Route durable session lessons to one canonical owner without rule bloat ([manifesto](https://gist.github.com/dexhorthy/4cc96f01be5b1208519e75dad250a948)).

Pair with [trim](trim.md) for token cuts and [AGENTS.md guidance](../../docs/references/repository.md#agentsmd-guidance) for instruction structure.

## Workflow

### 1. Collect and filter candidates

- **Surface selectively**: Propose lessons under `Suggestions` (or on request) after corrections, repeated traps, or durable decisions, never after routine work.
- **Prove before promoting**: Wait for a second real failure or clear ongoing pain in one repo before adding a custom check, rule, or cross-repo convention.
- **Strip noise**: Collect recurring `fmind-review-*` `P1` hits (`>= 2`), approved decisions, and stale rules while stripping paths, one-off values, and secrets.
- **Fix placement bugs**: Prefer tightening an ignored rule over duplicating it.
- **Harvest edit diffs**: Compare final deliverables against drafts for clearer wording, deleted noise, FAQ gaps, and edge cases.

```bash
rg -i '<keyword>' AGENTS.md ~/.agents/AGENTS.md ~/.agents/skills/*/ .agents/skills/
```

### 2. Select one owner, strongest first

- **Hard mechanical gate**: Prefer standard linters, tests, or code defaults for binary invariants, using custom `ast-grep` rules only when no standard check fits.
- **Advisory vs hard check**: Use exit-`0` warnings for proxies (LOC, token targets), keeping hard CI failures for portable binary gates like `ast-grep`, `ty`, and `typos`.
- **Owning skill or reviewer**: Route judgment to the owning skill via [skillify](../SKILL.md) or the relevant `fmind-review-*` rubric.
- **Instructions or log**: Put repo invariants in project `AGENTS.md`, persona defaults in your global `AGENTS.md` source, and dated decisions in [bf](../../bf/SKILL.md).

### 3. Propose, apply, and verify

- **Replace before adding**: Prune obsoleted lines before adding new rules.
- **Wait for approval**: List owner path and change under `Suggestions` and apply only after approval.
- **Verify after edits**: Confirm context budgets and run the target repository's checks and tests.

## Gotchas

- **Say "no lesson" plainly**: Report nothing to promote when nothing durable changed.
- **Avoid host-only stores**: Skip single-host memory (like Claude `memory/`) and global `agy` `/learn` when dotfiles overwrite global instructions on apply.
- **Scope proposals**: Approve `learning_proposal.md` only at project scope and land global rules in your dotfiles source repository.
