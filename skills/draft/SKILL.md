---
name: draft
description: "Build a near-final, DRAFT-stamped deck or document to validate story, pacing, and layout before /write."
license: MIT
metadata:
  kind: task
  author: Médéric HURIER (Fmind)
  source: github.com/fmind/dot/tree/main/skills/draft
  created: "2026-11-27"
  updated: "2026-12-04"
---

# Draft Big Deliverables

Create a fast, shareable, near-final draft for big documents and slide decks (Google Docs, Slides, ADRs, proposals, multi-page briefs; Google Sheets drafts run directly via [write/sheets](../write/references/sheets/GUIDE.md) with a `DRAFT` badge) when narrative or layout is not yet locked. Skip `/draft` for short emails, chat messages, quick notes, or locked briefs: go straight to [write](../write/SKILL.md) or [humanize](../humanize/SKILL.md).

## Core Principles

1. **Align before drafting (Step 0)**: follow [humanize](../humanize/SKILL.md#align-first--offer-variants) when audience, goal, facts, or register are unclear, or test a 3+ variant slice via [calibrate](../calibrate/SKILL.md) first.
1. **Near-final look right in `/draft`**: follow [humanize](../humanize/SKILL.md), [slide examples](../humanize/references/examples/slides.md), and [doc examples](../humanize/references/examples/docs.md) (pass `palette: "neutral"` or a customer color dict on `fmind-deck`/`fmind-brief` for non-Fmind deliverables).
1. **Clean `DRAFT` stamps and zero BS metrics**: set `draft: true` (or pass `--input draft=true` with `draft: auto`) in `@local/fmind:0.1.0` (`fmind-deck` and `fmind-brief`) so every slide/page gets a top-right `DRAFT` pill, plus `[DRAFT]` in filenames and Workspace titles. Never repeat inline `[DRAFT]` tags or invent unprovable numbers; use Today/After contrast cards, qualitative trade-offs, or a bounded pilot plan.
1. **Real simple visuals and traceable notes**: build real simple diagrams and `[DRAFT]`-stamped charts from real preliminary data right in `/draft`; reserve dashed `capture-slot(...)` boxes strictly for external captures (live screenshots, terminal demos). Put italic clickable _Source:_ lines above footers and public context in speaker notes; for spoken talk decks, keep on-slide cases and figures simple enough to present aloud without memorizing jargon.

## Workflow

1. **Align and pick a starter** in a private scratch dir (`umask 077`, importing `@local/fmind:0.1.0` offline via `TYPST_PACKAGE_PATH` with zero theme copying):
   - **Slide deck**: start from [wireframe-slides.typ](templates/wireframe-slides.typ) (`fmind-deck(..., draft: true)` shares the exact `/write` macros), mix layouts per [slide examples](../humanize/references/examples/slides.md), and compile:

     ```bash
     umask 077
     SCRATCH="$(mktemp -d)"
     cp ~/.agents/skills/draft/templates/wireframe-slides.typ "$SCRATCH/draft-deck.typ"
     typst compile "$SCRATCH/draft-deck.typ" "$SCRATCH/draft-deck.pdf"
     ```

   - **Long document or ADR**: start from [wireframe-doc.typ](templates/wireframe-doc.typ) (`fmind-brief(..., draft: true)`) to export a spacious PDF, or mirror the structure in Google Docs/Markdown when requested.
1. **Inspect renders directly**: export PNGs (`typst compile --format png --ppi 144 "$SCRATCH/draft-deck.typ" "$SCRATCH/draft-deck-{p}.png"`) and check every page for balance, readable fonts, _Source:_ spacing above footers, and zero leaks or clutter.
1. **Wait for approval, then `/write`**: once approved, move to [write](../write/SKILL.md#moving-from-draft-to-write) (or flip `draft: false` and recompile directly for standalone `fmind-brief` PDFs per [write/doc](../write/references/doc/GUIDE.md#format-choice)).

## Gotchas

- **Multi-page Typst PNG export requires `{p}`**: export as `draft-deck-{p}.png`.
- **Single local package**: `wireframe-slides.typ` and `wireframe-doc.typ` import `@local/fmind:0.1.0` directly so moving to `/write` never requires copying theme files or rewriting macros.
- **No floating pill kickers or Page 1 disclaimers**: keep slide headers to title + 1-line lead, and place illustrative-scope notes inside bottom **Technical details** or speaker notes.
- **Live Drive `modifiedTime` guard**: when drafting revisions to an existing Google Doc, Sheet, or Slides file, check live `modifiedTime` via `gws drive files get` first rather than relying on cached brain snapshots.

## Documentation

- Companions: [calibrate](../calibrate/SKILL.md), [write](../write/SKILL.md), [humanize](../humanize/SKILL.md), [diagrams-as-code](../diagrams-as-code/SKILL.md), [proposal](../proposal/SKILL.md).
