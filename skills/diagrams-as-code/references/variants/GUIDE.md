---
name: variants
description: "Generate numbered logo, cover, or illustration variants with light/dark contact sheets."
---

# Visual Variants

Use variant rounds when the look is open or the user rejects a draft. [diagrams-as-code](../../SKILL.md) owns the brand that every variant applies.

## Workflow

1. **Generate distinct options**: produce the requested count (default 6) that differ in one named axis each, such as layout, weight, mark, or palette role, because near-duplicates waste a round. Name files `vNN-<axis>.<ext>` in a scratch folder outside the repository, continuing the numbers across rounds so "I prefer v14" stays unambiguous.
1. **Show a numbered sheet**: run [gallery.py](scripts/gallery.py) to build a self-contained `gallery.html` with each variant on light and dark surfaces. Pass `--png` to also screenshot it through Chrome or Chromium (`CHROME` overrides). A screenshot must be fresh and nonempty before replacing an existing PNG. Inspect the PNG yourself before presenting, then share the sheet with one line per variant naming its axis:

   ```bash
   python3 -I ~/.agents/skills/diagrams-as-code/references/variants/scripts/gallery.py "$variants" --title "Logo round 2" --png
   ```

1. **Converge**: once the user picks by number, derive the next round from the pick and the stated reason rather than starting from scratch. After the final choice, copy the winner into the repository under its real name and delete the scratch folder, which is task-owned.
