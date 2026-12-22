---
name: trim
description: "Trim docs, prompts, skills, or configs to cut tokens, keeping behavior."
---

# Trim

Cut words, lines, and settings that carry nothing while keeping every fact, behavior, and the author's voice.

## Workflow

### 1. Measure baseline and inventory survivors

- Record line, word, and token counts plus `dot context` output before editing (add `--source .` in `fmind/dot`).
- List every claim, rule, number, command, flag, link, warning, and authority boundary that must survive.
- Snapshot effective config state first so equivalence is provable.

```bash
wc -lwm <path>
dot context --project . --details
```

| Config                   | Snapshot command                    |
| :----------------------- | :---------------------------------- |
| Mise tasks               | `mise tasks ls --json --hidden`     |
| Mise tools               | `mise ls --current --json`          |
| Mise env                 | `mise env --json`                   |
| Mise settings            | `mise settings`                     |
| dprint                   | `dprint resolved-config`            |
| Ruff                     | `ruff check --show-settings <file>` |
| Docker Compose           | `docker compose config`             |
| chezmoi target           | `chezmoi cat <target>`              |
| YAML (`mikefarah/yq` v4) | `yq -o json <file>`                 |

### 2. Cut in order while preserving invariants

- **Cut order**: Drop **duplication** first by linking the canonical owner, then **restated defaults** matching the installed version.
- **Cut prose bloat**: Remove **filler** (intros, hedges, recaps, narration, history, tutorials), **dead entries** proven absent with `rg` or `fd`, and **wordy phrasing**.
- **Preserve facts and wiring**: Keep numbers, dates, exact commands and flags, links, required frontmatter, anchors, and index markers.
- **Preserve comments and voice**: Keep top-of-config docs URL comments, non-default rationale comments, and the author's voice.
- **Preserve guardrails**: Keep verification gates, edge-case checklists, critical-thinking and visual rules, quality examples, gotchas with reasons, and security or authority boundaries.

### 3. Prove equivalence and report

- Diff recaptured effective config (must match), walk the survival list line by line, and run formatters, link checks, and affected tests.
- Report before and after lines, words, and `ceil(chars/4)` tokens (`%`), cut categories, and ambiguous candidates held back for approval.

## Gotchas

- **Delete, do not compress**: Never trade readable lines for clever one-liners or dense regexes.
- **Search shared strings first**: Run `rg` before rewording triggers, error strings, or test-matched phrases.
- **Trim code only with tests**: Defer dead code or abstraction removal to [full-review](../../full-review/SKILL.md) under behavior tests.

## Documentation

### External references

- [yq](https://mikefarah.gitbook.io/yq)
- [Vale](https://docs.vale.sh/)
- [Agent Skills specification](https://agentskills.io/specification)

### Companion skills

- [humanize](../../humanize/SKILL.md)
- [full-review](../../full-review/SKILL.md)
- [docs/repository](../../docs/references/repository/GUIDE.md)
- [skillify](../SKILL.md)
- [system-prompts](../../agent-frameworks/references/system-prompts.md)
