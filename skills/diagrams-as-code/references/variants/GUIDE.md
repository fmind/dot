---
name: variants
description: "Generate numbered logo, cover, or illustration variants with light/dark contact sheets."
---

# Visual Variants

Use variant rounds when the visual direction is open or the user rejects a draft.

[diagrams-as-code](../../SKILL.md) owns the brand that every variant applies.

## Workflow

### 1. Generate distinct options

- Produce the requested count (default 6) varying one named axis each (layout, weight, mark, or palette role) so near-duplicates do not waste a round.
- Name files `vNN-<axis>.<ext>` in a scratch folder outside the repository, continuing numbers across rounds so picks like "I prefer v14" stay unambiguous.

### 2. Build and inspect a numbered contact sheet

- Run [gallery.py](scripts/gallery.py) to build a self-contained `gallery.html` showing each variant on light and dark surfaces, passing `--png` to screenshot it through Chrome or Chromium (`CHROME` overrides).
- Require a fresh, nonempty screenshot before replacing an existing PNG, inspect the PNG yourself first, then share the sheet with one line per variant naming its axis.

```bash
python3 -I ~/.agents/skills/diagrams-as-code/references/variants/scripts/gallery.py "$variants" --title "Logo round 2" --png
```

### 3. Converge and clean up

- Once the user picks by number, derive the next round from the chosen variant and stated reason rather than starting from scratch.
- After the final choice, copy the winner into the repository under its real name and delete the task-owned scratch folder.
