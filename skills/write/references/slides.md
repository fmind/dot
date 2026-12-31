---
name: slides
description: "Create or update native editable Google Slides via gws slides and Drive upload."
---

# Write Google Slides

Build native editable 16:9 Google Slides via [gws](../../gws/SKILL.md) (`gws slides`) and [drive_upload.py](../../gws/scripts/drive_upload.py).

Follow [write](../SKILL.md#drafting--finalizing) and [humanize](../../humanize/SKILL.md) for voice and customer brand tokens (or `~/.agents/DESIGN.md`).

## Authoring paths

- **Template copy + `replaceAllText`**: Copy via `gws drive files copy` with `parents: ["<FOLDER_ID>"]` (overrides source ACLs), then fetch `revisionId` and patch with `writeControl.requiredRevisionId`.
- **Native Slides API**: Create via `presentations.create`, move to `<FOLDER_ID>`, delete the default slide, and apply `batchUpdate` (`--dry-run` first).
- **Private local images (`.pptx` -> Slides)**: Build an editable `10 x 5.625 in` `.pptx` with `python-pptx`, import privately via `drive_upload.py`, and never expose Drive images on public URLs for `createImage`.

```python
from pptx import Presentation
from pptx.oxml.ns import qn
from pptx.util import Inches


def make_flat(shape) -> None:
    """Clear PowerPoint's default drop shadow before importing to Slides."""
    shape.shadow.inherit = False
    style = shape._element.find(qn("p:style"))
    if style is not None and (eff := style.find(qn("a:effectRef"))) is not None:
        eff.set("idx", "0")


prs = Presentation()
prs.slide_width, prs.slide_height = Inches(10), Inches(5.625)
```

```bash
# Dry-run upload, then remove --dry-run once verified:
uv run --script ~/.agents/skills/gws/scripts/drive_upload.py "$SCRATCH/deck.pptx" \
  --drive-folder "<FOLDER_ID>" --name "<Title>" \
  --target-mime application/vnd.google-apps.presentation --dry-run --json
```

## Story deck arc & slide grammar

Honor client template masters, palettes, and footers when provided.

On greenfield decks, pair 2 to 5 word bold titles with a 1-line lead, soft-pastel variety, zero prose walls or emojis, clickable italic _Source:_, and speaker-note traceability (adapting stages for talks or reviews):

| Stage | Role                          | Layout variety                                           |
| :---- | :---------------------------- | :------------------------------------------------------- |
| 1     | **Cover** (`DRAFT` if draft)  | Left accent bar + quiet metadata                         |
| 2     | **Why Now** (no fake metrics) | 2 contrast cards (`Today` vs. `Target`)                  |
| 3     | **Core Concept & Fit**        | 3 to 5 box diagram + bullets, or 2x2 pastel quadrant     |
| 4     | **Verified Proof**            | `[Screenshot: ...]`, structure diagram, or 4-step flow   |
| 5     | **Safeguards & Limits**       | 2-column table (highlighted winner) + honest limits note |
| 6     | **Bounded Pilot & Ask**       | Step tiles + `Decision needed:` + `Risk & safeguard:`    |

- **Headers and footers**: Use one top-right `DRAFT` pill + `[DRAFT] ` title prefix while drafting.
- Default footers on unbranded decks to `Deck Title  |  <Month YYYY>` and `3 / 10` when no template master defines them.

## Verify visually & hand off

- Use `$SCRATCH` and the `modifiedTime` check from [write](../SKILL.md#1-isolate-scratch-and-verify-live-drive-state), confirm `isSkipped` slides before PDF export, render 2x PNGs, and inspect every frame.
- Run `fmind-review-visuals` on final external/client decks or explicit review asks per [subagent](../../subagent/SKILL.md), then return `[<Title>](https://docs.google.com/presentation/d/<ID>/edit)`.

```bash
# Check skipped slides (drive.files.export includes them in PDFs):
gws slides presentations get \
  --params "$(jq -n --arg id "$PRES_ID" '{presentationId:$id,fields:"slides(objectId,slideProperties/isSkipped)"}')" \
  --format json | jq '[.slides | to_entries[] | select(.value.slideProperties.isSkipped == true) | .key + 1]'

# Export PDF and render 2x PNGs for direct inspection:
(cd "$SCRATCH" && gws drive files export --params '{"fileId":"<FILE_ID>","mimeType":"application/pdf"}' --output slides.pdf)
UV_MALWARE_CHECK=1 uv run --no-project --with pypdfium2 --with pillow \
  pypdfium2 render "$SCRATCH/slides.pdf" -o "$SCRATCH" --scale 2 --format png
```

## Gotchas

- **Use `10 x 5.625 in`**: Google Slides scales `13.333 x 7.5 in` `.pptx` imports down by `0.75x`, shrinking typography.
- **Reference units**: Use `1 pt = 12700 EMU`, where the 16:9 canvas is `9144000 x 5143500 EMU`.
- **Deterministic object IDs**: Use `5` to `50` char IDs starting with `[a-zA-Z0-9_]` so `batchUpdate` targets exact elements.
- **PPTX import sizing**: Keep arrow boxes (`→`/`↓`) at least `0.35 in` wide, and inset top accent bars on rounded rectangles.
- **Co-edited decks**: Patch surgically via `batchUpdate` after teammates co-edit in Slides.
- **Template ACLs**: `drive.files.copy` inherits destination `parents` ACLs, so verify with `gws drive permissions list`.
