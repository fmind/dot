---
name: lesson-learned
description: "Turn session corrections and decisions into minimal edits to checks, skills, AGENTS.md, or decision logs."
---

# Lesson Learned

Route durable session lessons to one canonical owner without rule bloat.

## Workflow

### 1. Collect and filter candidates

- **Surface proposals selectively**: Raise candidates under out-of-scope `Suggestions` (or on request) after corrections, repeated prompts, traps, or durable decisions, never after routine work.
- **Gather recurring signals**: Collect corrections, repeated `fmind-review-*` `P1` findings (`>= 2` occurrences), approved decisions with reasons, and stale rules, stripping paths, one-off values, and secrets.
- **Treat ignored rules as placement bugs**: Keep only recurring pitfalls not already covered rather than adding duplicate rules.
- **Harvest post-publish diffs**: Compare edited final docs, comments, and replies against draft templates across **clearer formulations**, **deleted noise**, **recurring reader questions/FAQ**, and **technical edge cases**.

```bash
rg -i '<keyword>' AGENTS.md ~/.agents/AGENTS.md ~/.agents/skills/*/ .agents/skills/
```

### 2. Select one owner, strongest first (invariant-only ratchet)

- **Hard mechanical gate**: Encode binary invariants (security, syntax, schemas, broken links, duplicates, unambiguous slop) in `ast-grep` rules (`sgconfig.yml` and `.ast-grep/rules/*.yml`), `golangci-lint`, `import-linter`, Ruff or `ty` config, tests, or code defaults.
- **Advisory smell sensor**: Use exit-`0` warnings from Vale or `dot context` for continuous proxies like LOC, token counts, or long bullets rather than hard-failing CI on length or taste.
- **Owning skill or reviewer**: Route context-dependent judgment to the owning skill via [skillify](../SKILL.md) or the relevant `fmind-review-*` rubric.
- **Instructions or decision log**: Record non-static repo invariants in project `AGENTS.md`, global persona defaults in `dot_agents/AGENTS.md`, and dated "do not re-raise" choices via [bf](../../bf/SKILL.md).

### 3. Sharpen, propose, and apply after approval

- **Replace before adding**: Tighten existing lines and prune obsoleted text before adding new rules.
- **Propose then wait for approval**: List owner path and change under `Suggestions` (or exact diffs on request) and apply only after explicit user approval.
- **Verify after edits**: Confirm token budgets and run the owner's checks and formatters.

```bash
dot context --project .
# In fmind/dot:
dot context --source . --project .
mise run check:skills
# Run affected suite (for example Go or pytest):
go test -race ./...
pytest
```

## Gotchas

- **Say "no lesson" plainly**: Report nothing to promote when nothing durable changed.
- **Avoid host-only memory**: Keep durable rules out of single-host stores like Claude `memory/`, touching memory only on request and never deleting memory cited by a decision log.
- **Avoid global `agy` `/learn` drift**: Global `/learn` writes `~/.gemini/GEMINI.md` (overwritten by `chezmoi apply --force`), unmanaged `~/.gemini/config/rules/`, or symlinked `~/.gemini/config/skills/`.
- **Route global lessons to `fmind/dot`**: Approve `learning_proposal.md` only at project scope and land global rules in `fmind/dot`.

## Documentation

- [skillify](../SKILL.md)
- [trim](trim.md)
- [AGENTS.md guidance](../../docs/references/repository/references/agents.md)
