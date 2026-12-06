---
name: typst-deck
description: "Create 16:9 Typst decks, PDF/PPTX, and figure cards, then upload via gws."
---

# Write Typst Slide Deck

Build **16:9 (`960pt x 540pt`) Typst slide decks** (plus `figures/*.typ` cards) in the calibrated soft-pastel editorial style (`@local/fmind:0.1.0`) with PDF/PNG/PPTX outputs and speaker notes. Follow [write](../../SKILL.md#moving-from-draft-to-write) when moving from an approved [draft](../../../draft/SKILL.md), and [humanize](../../../humanize/SKILL.md) ([slide examples](../../../humanize/references/examples/slides.md)) for narrative and visual grammar. For native editable Google Slides or client template fills, use [write/slides](../slides/GUIDE.md).

## Templates

1. **16:9 Deck**: adapt [deck.typ](templates/deck.typ) importing `@local/fmind:0.1.0` (`tonal-card`, `step-tile`, `bar-panel`, `callout`, `source:`, `note:` on `#cover-slide`/`#slide`). Pass `palette: "neutral"` or a custom color dict on `fmind-deck(...)` for customer decks so Fmind brand colors never leak.
1. **Companion PNG/SVG card**: adapt [figure-card.typ](templates/figure-card.typ) (`#import "@local/fmind:0.1.0": *` + `#show: brand-card.with(width: 640pt)`) or place figures in `figures/*.typ` for [write/doc](../doc/GUIDE.md) or reports.

## Workflow (`check`, `render`, inspect, upload)

Run [build_typst_deck.py](scripts/build_typst_deck.py) ([pptx_builder.py](scripts/pptx_builder.py)) with `python3 -I` (escaping rules in [charts-and-diagrams.md](references/charts-and-diagrams.md#typst-escaping-rules)):

1. **Validate deck, word cap, and export** (pass `appendix: true` on closing appendix slides so `--max-words` guards main slides only. The `check` command fails closed on `<fmind-draft-mode>` unless `--allow-draft` is passed):

   ```bash
   python3 -I ~/.agents/skills/write/references/typst-deck/scripts/build_typst_deck.py check deck.typ \
     --expected-slides 4 --max-words 75 --pptx --json
   ```

   Pass `--render-figures --figure-format png` for `figures/*.typ` (`--lang fr-FR --theme-name neutral` for French or customer decks), or `render figures/fig.typ --json` standalone. It fails closed on empty `*bold*` stars, missing fonts, leftover draft mode, word overruns, or overflow. Lint narrative prose via [humanize](../../../humanize/SKILL.md#pre-send-gate).

1. **Inspect PNGs and review adversarially**: read every `_preview/<stem>-*.png` frame visually per [verification-and-drive.md](references/verification-and-drive.md), then run `fmind-review-visuals` (plus `fmind-review-human` for deck wording per [subagent](../../../subagent/SKILL.md)).
1. **Upload to Drive or Google Slides (after explicit approval)** via shared [`drive_upload.py`](../../../gws/scripts/drive_upload.py) (`--dry-run` first):

   ```bash
   python3 -I ~/.agents/skills/gws/scripts/drive_upload.py deck.pptx \
     --drive-folder "<FOLDER_ID>" --name "<Title>" \
     --target-mime application/vnd.google-apps.presentation --dry-run --json
   ```

   Rerun without `--dry-run` (or `--file-id "<ID>"` to update in place). Omit `--target-mime` to upload raw `.pdf` or `.pptx`.

## Gotchas

- **Typst footers and draft toggle**: join footer metadata with `"  |  "` (Typst collapses repeated spaces in `.join("   ")`), flip `draft: false` before final `check` runs (or pass `--allow-draft` when checking a `/draft` build), and pair `palette: "neutral"` (or a client palette dict) with `--theme-name neutral` for customer decks.

## Documentation

- [Typst docs](https://typst.app/docs/), [Google Slides API](https://developers.google.com/workspace/slides/api/guides/presentations), [fmind/theme](https://github.com/fmind/theme), [Typst releases](https://github.com/typst/typst/releases)
- Companions: [draft](../../../draft/SKILL.md), [write/slides](../slides/GUIDE.md), [diagrams-as-code](../../../diagrams-as-code/SKILL.md), [humanize](../../../humanize/SKILL.md), [gws](../../../gws/SKILL.md), [write/doc](../doc/GUIDE.md).
