---
name: typst-deck
description: "Create 16:9 Typst decks, PDF/PPTX, and figure cards, then upload via gws."
---

# Write Typst Slide Deck

Build 16:9 (`960pt x 540pt`) Typst slide decks and `figures/*.typ` cards in the calibrated soft-pastel editorial style (`@local/fmind:0.1.0`) with PDF, PNG, and PPTX outputs plus speaker notes.

Follow [write](../../SKILL.md#moving-from-draft-to-write) when moving from an approved [draft](../../../draft/SKILL.md), [humanize](../../../humanize/SKILL.md) ([slide examples](../../../humanize/references/examples/slides.md)) for narrative and visual grammar, and [write/slides](../slides/GUIDE.md) for native editable Google Slides or client template fills.

## Templates

- **16:9 Deck**: Adapt [deck.typ](templates/deck.typ) importing `@local/fmind:0.1.0` (`tonal-card`, `step-tile`, `bar-panel`, `callout`, `source:`, `note:` on `#cover-slide` and `#slide`).
- **Customer palettes**: Pass `palette: "neutral"` or a custom color dict on `fmind-deck(...)` for customer decks so Fmind brand colors never leak.
- **Companion PNG/SVG card**: Adapt [figure-card.typ](templates/figure-card.typ) (`#import "@local/fmind:0.1.0": *` and `#show: brand-card.with(width: 640pt)`) or place figures in `figures/*.typ` for [write/doc](../doc/GUIDE.md) or reports.

## Workflow

Run [build_typst_deck.py](scripts/build_typst_deck.py) ([pptx_builder.py](scripts/pptx_builder.py)) with `python3 -I`, following escaping rules in [charts-and-diagrams.md](references/charts-and-diagrams.md#typst-escaping-rules).

### 1. Validate deck, word cap, and export

- Mark closing appendix slides with `appendix: true` so `--max-words` guards main slides only.
- Rely on `check` failing closed on empty `*bold*` stars, missing fonts, leftover `<fmind-draft-mode>` (unless `--allow-draft` is passed), word overruns, or overflow.
- Pass `--render-figures --figure-format png` for `figures/*.typ`, `--lang fr-FR --theme-name neutral` for French or customer decks, or `render figures/fig.typ --json` standalone, and lint prose via [humanize](../../../humanize/SKILL.md#pre-send-gate).

```bash
python3 -I ~/.agents/skills/write/references/typst-deck/scripts/build_typst_deck.py check deck.typ \
  --expected-slides 4 --max-words 75 --pptx --json
# standalone figure card render:
python3 -I ~/.agents/skills/write/references/typst-deck/scripts/build_typst_deck.py render figures/fig.typ --json
```

### 2. Inspect PNGs and run adversarial review

- Read every `_preview/<stem>-*.png` frame visually: confirm open whitespace, unclipped labels, one focal visual, caveats at the bottom, and scannable hierarchy.
- Apply the [humanize pre-send gate](../../../humanize/SKILL.md#pre-send-gate) and run `fmind-review-visuals` (plus `fmind-review-human` for deck wording per [subagent](../../../subagent/SKILL.md)).

### 3. Upload to Drive or Google Slides

- Ask for explicit approval before uploading, then dry-run first via shared [`drive_upload.py`](../../../gws/scripts/drive_upload.py) (fresh temp dir, Drive ID/name validation, upsert or `--file-id`, read-back check of `trashed`, `mimeType`, `md5Checksum`, and `size`).
- Use `--target-mime application/vnd.google-apps.presentation` for Retina-image slides with editable speaker notes, [write/slides](../slides/GUIDE.md) for editable native text/shapes, or omit `--target-mime` for raw `.pdf`/`.pptx`; check ACLs via `gws drive permissions list` before widening sharing.

```bash
python3 -I ~/.agents/skills/gws/scripts/drive_upload.py deck.pptx \
  --drive-folder "<FOLDER_ID>" --name "<Title>" \
  --target-mime application/vnd.google-apps.presentation --dry-run --json
```

## Gotchas

- **Typst footers and fonts**: Join footer metadata with `"  |  "` (Typst collapses repeated spaces), and note `check`/`render` discover `Google Sans` and `Google Sans Code` from `assets/fonts/`, `~/.local/share/fonts`, or `~/Library/Fonts` and fail closed on missing fonts unless `--allow-font-warnings` is set.
- **Word caps and draft toggle**: Use `--max-words 60` on sparse cards (`75` live, `95` async, `appendix: true` on closing slides), flip `draft: false` before final `check` runs (or pass `--allow-draft` for `/draft`), and pair `palette: "neutral"` with `--theme-name neutral` for customer decks.

## Documentation

- [Typst docs](https://typst.app/docs/)
- [Typst releases](https://github.com/typst/typst/releases)
- [Google Slides API](https://developers.google.com/workspace/slides/api/guides/presentations)
- [fmind/theme](https://github.com/fmind/theme)
- Companion skills: [draft](../../../draft/SKILL.md), [write/slides](../slides/GUIDE.md), [diagrams-as-code](../../../diagrams-as-code/SKILL.md), [humanize](../../../humanize/SKILL.md), [gws](../../../gws/SKILL.md), [write/doc](../doc/GUIDE.md).
