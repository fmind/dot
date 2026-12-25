---
name: variants
description: "Generate numbered logo, cover, or illustration variants and compare them across rounds."
---

# Visual Variants

Use variant rounds when the visual direction is open or the user rejects a draft.

[diagrams-as-code](../SKILL.md) owns the brand that every variant applies.

## Workflow

### 1. Generate distinct options

- Produce the requested count (default 6) varying one named axis each (layout, weight, mark, or palette role) so near-duplicates do not waste a round.
- Name files `vNN-<axis>.<ext>` in a scratch folder outside the repository, continuing numbers across rounds so picks like "I prefer v14" stay unambiguous.

### 2. Inspect and compare variants

- Inspect rendered PNG or SVG variants directly on light `#FFFFFF` and dark `#202124` backgrounds via a browser or [playwright](../../web-frontend/references/playwright.md) when transparent.
- Share a numbered list with one line per variant naming its axis.

### 3. Converge and clean up

- Once the user picks by number, derive the next round from the chosen variant and stated reason rather than starting from scratch.
- After the final choice, copy the winner into the repository under its real name and delete the task-owned scratch folder.
