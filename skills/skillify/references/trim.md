---
name: trim
description: "Trim docs, prompts, skills, or configs to cut tokens, keeping behavior."
---

# Trim

Cut words, lines, and settings that carry nothing while keeping every fact, behavior, and the author's voice.

## Workflow

### 1. Measure baseline and inventory survivors

- Record line, word, and token counts plus `dot context` output before editing (add `--source .` in `fmind/dot`).
- List every claim, rule, number, command, flag, link, warning, and authority boundary that must survive, and snapshot effective config state first.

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

- **Cut order**: Drop **duplication** first by linking the canonical owner, then **restated defaults**, **dead entries** (`rg`/`fd`), and **filler**.
- **Preserve invariants**: Keep numbers, dates, flags, links, frontmatter, anchors, index markers, docs-URL comments, verification gates, gotchas, and security bounds.

### 3. Prove equivalence and report

- Diff recaptured effective config (must match), walk the survival list, and run formatters, link checks, and affected tests.
- Report before and after lines, words, and `ceil(chars/4)` tokens (`%`), cut categories, and candidates held back for approval.

## Gotchas

- **Delete, do not compress**: Never trade readable lines for clever one-liners or dense regexes.
- **Search shared strings first**: Run `rg` before rewording triggers, error strings, or test-matched phrases.
- **Trim code only with tests**: Defer dead code removal until behavior tests pass per [testing](../../engineering/references/testing.md).
