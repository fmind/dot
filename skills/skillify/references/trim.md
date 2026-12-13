---
name: trim
description: "Trim docs, prompts, skills, or configs to cut tokens, keeping behavior."
---

# Trim

Cut words, lines, and settings that carry nothing while keeping every fact, behavior, and the author's voice. For rewriting external communication for signal and visual hierarchy, use [humanize](../../humanize/SKILL.md). For dead code or abstractions, use [full-review](../../full-review/SKILL.md) (trim code only with behavior tests).

## Workflow

### 1. Measure baseline and inventory survivors

- Record line, word, and token counts before editing, plus `dot context --project . --details` (add `--source .` in `fmind/dot`) for instructions and skills.
- List every claim, rule, number, command, flag, link, warning, and authority boundary that must survive.
- Snapshot effective config state first so equivalence is provable (`mise tasks ls --json --hidden`, `mise ls --current --json`, `mise env --json`, `mise settings`, `dprint resolved-config`, `ruff check --show-settings <file>`, `docker compose config`, `chezmoi cat <target>`, or `yq -o json` with `mikefarah/yq` v4).

```bash
wc -lwm <path>
dot context --project . --details
```

### 2. Cut in order while preserving invariants

- Cut in priority order: **duplication** (keep once at canonical owner and link elsewhere), **restated defaults** (drop settings matching the installed version's default unless pinned intentionally), **filler** (intros, hedges, recaps, "note that", narration, history, generic tutorials), **dead entries** (absent paths or options proven with `rg` or `fd`), and **wordy phrasing** (collapse lists to clauses and drop redundant examples).
- Preserve evidence-backed facts, numbers and dates, exact commands and flags, links, required frontmatter, anchors, and index markers, top-of-config docs URL comments, non-default rationale comments, author voice, verification gates, edge-case checklists, critical-thinking and visual-inspection rules, concrete quality examples, non-obvious gotchas with reasons, and security or authority boundaries (never trim quality guardrails into shortcut-licensing stubs).

### 3. Prove equivalence and report

- Diff recaptured effective config (must match), walk the survival list line by line, and run formatters, link checks, and affected tests.
- Report before and after lines, words, and `ceil(chars/4)` tokens (`%`), cut categories, and ambiguous candidates held back for approval.

## Gotchas

- **Delete, do not compress**: Never trade readable lines for clever one-liners or dense regexes.
- **Search shared strings first**: Run `rg` before rewording triggers, error strings, or test-matched phrases.

## Documentation

- [yq](https://mikefarah.gitbook.io/yq)
- [Vale](https://docs.vale.sh/)
- [Agent Skills specification](https://agentskills.io/specification)
- Companion skills: [humanize](../../humanize/SKILL.md), [docs/repository](../../docs/references/repository/GUIDE.md), [skillify](../SKILL.md), [system-prompts](../../agent-frameworks/references/system-prompts.md).
