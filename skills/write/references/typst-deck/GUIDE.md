---
name: typst-deck
description: "Create 16:9 Typst decks, PDF/PPTX, and figure cards; upload via gws."
---

# Write Typst Slide Deck

Build **16:9 (`960pt x 540pt`) Typst slide decks** (plus `figures/*.typ` cards) in the calibrated soft-pastel editorial style (`fmind-slides.typ`) with PDF/PNG/PPTX outputs and speaker notes. For big decks whose story is not yet agreed, align on a near-final branded draft with [draft](../../../draft/SKILL.md) first, then move here to verify claims/sources, capture real screenshots/demos, and remove `DRAFT` stamps without expanding approved copy. For native editable Google Slides or client template fills, use [write/slides](../slides/GUIDE.md). Delegate prose, narrative, and visual tokens to [humanize](../../../humanize/SKILL.md) ([slide examples](../../../humanize/references/examples/slides.md)) and customer brand or `~/.agents/DESIGN.md`.

## Templates

1. **16:9 Deck**: adapt [fmind.typ](templates/fmind.typ), [fmind-slides.typ](templates/fmind-slides.typ), and [deck.typ](templates/deck.typ) (`tonal-card`, `step-tile`, `bar-panel`, `callout(role: "warning")` for risk & safeguard boxes below decision asks, `source:` for italic clickable sources cleanly above footers, `draft: true` when drafting, and `#speaker-note("...")` for public source traceability). Keep titles short (1 to 3 words or crisp headline plus 1-line lead; skip cluttered floating pill kickers) and mix slide layouts (pastel cards, 1-sentence bullet slides, tonal tables, diagrams, full-width charts, step tiles).
1. **Companion PNG/SVG card**: adapt [figure-card.typ](templates/figure-card.typ) (`#import "/fmind-slides.typ": *` + `#show: brand-card.with(width: 640pt)`) or place figures in `figures/*.typ` (root-relative import works in both `check --render-figures` and standalone `render figures/fig.typ`) for [write/doc](../doc/GUIDE.md) or reports.

## Workflow (`check`, `render`, inspect, upload)

Run [build_typst_deck.py](scripts/build_typst_deck.py) ([pptx_builder.py](scripts/pptx_builder.py)) with `python3 -I` (escaping rules in [charts-and-diagrams.md](references/charts-and-diagrams.md#typst-escaping-rules)):

1. **Validate deck, word cap, and export** (zero prose paragraphs; `~35` to `75` visible words on live slides, `~50` to `95` async; keep verification notes at the bottom via `footer-note`, and pass `appendix: true` on closing appendix slides so `--max-words` still guards main slides):

   ```bash
   python3 -I ~/.agents/skills/write/references/typst-deck/scripts/build_typst_deck.py check deck.typ \
     --expected-slides 4 --max-words 75 --pptx --json
   ```

   Pass `--render-figures --figure-format png` for `figures/*.typ` (`--lang fr-FR --theme-name neutral` for French or customer decks), or `render figures/fig.typ --json` standalone. Fails closed on empty `*bold*` stars, missing fonts, word overruns, or overflow; lint narrative prose via [humanize](../../../humanize/SKILL.md#pre-send-gate).

1. **Inspect PNGs and review adversarially**: read every `_preview/<stem>-*.png` frame visually per [verification-and-drive.md](references/verification-and-drive.md), then run `fmind-review-visuals` (plus `fmind-review-human` for deck wording per [subagent](../../../subagent/SKILL.md)).
1. **Upload to Drive or Google Slides (after explicit approval)** via shared [`drive_upload.py`](../../../gws/scripts/drive_upload.py) (`--dry-run` first):

   ```bash
   python3 -I ~/.agents/skills/gws/scripts/drive_upload.py deck.pptx \
     --drive-folder "<FOLDER_ID>" --name "<Title>" \
     --target-mime application/vnd.google-apps.presentation --dry-run --json
   ```

   Rerun without `--dry-run` (or `--file-id "<ID>"` to update in place); omit `--target-mime` to upload raw `.pdf` or `.pptx`.

## Gotchas

- **Concept-first pacing and zero BS metrics**: introduce unfamiliar concepts before architecture and avoid spoiling a story deck with a premature Executive Summary; when real numbers are unavailable, use Today/After contrast cards, qualitative tables, or a 30-day pilot plan instead of fabricated estimates.
- **Card typography and diagram bullets**: keep card titles `>= 20pt` bold with balanced card heights (zero empty bottom voids), add a bold subsection lead (`In practice:`, `Steps:`) above bullets placed under diagrams, and keep zero emojis or floating pill kickers on slides.
- **Clean footers and source placement**: join footer metadata with `"  |  "` (Typst collapses repeated spaces in `.join("   ")`), keep variant labels (`Draft B2`) out of footers, place italic clickable `source:` links cleanly above the footer, and trace public context in `#speaker-note(...)`.

## Documentation

- [Typst docs](https://typst.app/docs/), [Google Slides API](https://developers.google.com/workspace/slides/api/guides/presentations), [fmind/theme](https://github.com/fmind/theme), [Typst releases](https://github.com/typst/typst/releases)
- Companions: [draft](../../../draft/SKILL.md), [write/slides](../slides/GUIDE.md), [diagrams-as-code](../../../diagrams-as-code/SKILL.md), [humanize](../../../humanize/SKILL.md), [gws](../../../gws/SKILL.md), [write/doc](../doc/GUIDE.md).
