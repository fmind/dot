---
name: draft
description: "Build a near-final, DRAFT-stamped deck or document to validate story, pacing, and layout before /write."
license: MIT
metadata:
  kind: task
  author: Médéric HURIER (Fmind)
  source: github.com/fmind/dot/tree/main/skills/draft
  created: "2026-11-27"
  updated: "2026-11-28"
---

# Draft Big Deliverables

Create a fast, shareable, near-final draft for big documents and slide decks (Google Docs, Slides, Sheets, ADRs, proposals, multi-page briefs) so the reader validates story, visuals, and length before final verification. Always validate `/draft` before `/write`. Skip `/draft` for short emails, chat messages, or quick notes: go straight to [write](../write/SKILL.md) or [humanize](../humanize/SKILL.md).

## Core Principles

1. **Align before drafting (Step 0 pushback)**: ask 2 to 4 brief questions upfront: what the audience already knows (or needs explained first), the exact decision sought, which facts are provable vs need a pilot to measure, and language/length. If framing or tone is uncertain, propose a 2 to 3 variant vertical slice via [calibrate](../calibrate/SKILL.md) before drafting every page.
1. **Near-final look right in `/draft`**: apply `~/.agents/DESIGN.md` colors, spacious typography, soft pastel cards with large titles (`>= 20pt`) and balanced heights (zero empty bottom voids), tonal tables, and bold/colored scan terms instead of bare wireframes. Put a bold subsection label (`In practice:`, `Steps:`, `Why it matters:`) above bullets under diagrams.
1. **Clean `DRAFT` stamps and zero BS metrics**: place one top-right `DRAFT` pill on every slide and page (including covers), plus `[DRAFT]` in filenames and Workspace titles. Never repeat inline `[DRAFT]` tags on metrics, and **never invent unprovable numbers** (hours saved, vendor quotes, baselines) even in `/draft`: use Today/After contrast cards, qualitative trade-off tables, honest maturity limits, or a bounded pilot plan instead.
1. **Match pacing to format**:
   - **Story/pitch decks** ([slide examples](../humanize/references/examples/slides.md)): build tension ("Why now"), introduce unfamiliar concepts before architecture or mechanics, show fit and controls, compare options qualitatively, and close with a bounded ask + prominent risk callout. Skip a premature Executive Summary that spoils the story.
   - **Multi-page exec briefs and ADRs** ([doc examples](../humanize/references/examples/docs.md)): open with an explicitly titled 2-paragraph `Executive summary` / `Summary` card, show business impact ("so what") before defenses ("how"), use cards with sentence breaks (`<= 4` items) or tables (`5+`), and end with **Technical details** + live external sources.
1. **Real simple visuals and traceable notes**: build real simple diagrams and `[DRAFT]`-stamped charts from real preliminary data right in `/draft`; reserve dashed placeholders strictly for external captures (live screenshots, terminal demos). Keep clean footers (`Deck title | Month Year`, `3 / 10`), place italic clickable _Source:_ lines above footers, and keep safe public source context in speaker notes.

## Workflow

1. **Align and pick a starter** in a private scratch dir (`umask 077`):
   - **Slide deck**: copy `~/.agents/themes/typst/fmind.typ` beside [wireframe-slides.typ](templates/wireframe-slides.typ), mix layouts (pastel cards, contrast cards, 1-sentence bullets, tonal tables, diagrams, `[DRAFT]` charts, step tiles, risk callout), and compile:

     ```bash
     umask 077
     SCRATCH="$(mktemp -d)"
     cp ~/.agents/themes/typst/fmind.typ "$SCRATCH/fmind.typ"
     cp ~/.agents/skills/draft/templates/wireframe-slides.typ "$SCRATCH/draft-deck.typ"
     typst compile "$SCRATCH/draft-deck.typ" "$SCRATCH/draft-deck.pdf"
     ```

   - **Long document or ADR**: copy `~/.agents/themes/typst/fmind.typ` beside [wireframe-doc.typ](templates/wireframe-doc.typ) to export a spacious PDF, or mirror the structure in Google Docs/Markdown when requested.
1. **Inspect renders directly**: export PNGs (`typst compile --format png --ppi 144 "$SCRATCH/draft-deck.typ" "$SCRATCH/draft-deck-{p}.png"`) and check every page for balance, readable fonts, _Source:_ spacing above footers, and zero em dashes, emojis, middots, prose backticks, or meta-labels.
1. **Wait for approval, then `/write`**: once approved, [write](../write/SKILL.md) verifies claims/sources, captures real visuals (browser/headless/VHS first; user only as last resort), and removes `DRAFT` markers without expanding approved copy.

## Gotchas

- **Multi-page Typst PNG export requires `{p}`**: export as `draft-deck-{p}.png`.
- **Small card titles and empty voids**: keep slide card titles `>= 20pt` bold and match card height to content.
- **Unanchored diagram bullets**: always put a bold subsection lead (`In practice:`, `Steps:`) between a diagram and bullets below it.
- **Cramped doc cards and Page 1 disclaimers**: never use `<= 9pt` multi-column prose boxes or standalone Page 1 scope disclaimers; put sentence breaks in cards (`<= 4` items) or use a table (`5+`), and keep scope caveats inside **Technical details**.
- **Prompt leaks and emojis**: keep zero emojis, zero floating pill kickers, and zero variant/meta labels (`Draft B2`, `Confirm options`, `(Mermaid)`) in headers or footers.

## Documentation

- Companions: [calibrate](../calibrate/SKILL.md), [write](../write/SKILL.md), [humanize](../humanize/SKILL.md), [diagrams-as-code](../diagrams-as-code/SKILL.md), [proposal](../proposal/SKILL.md).
