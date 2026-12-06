---
name: draft
description: "Build a near-final, DRAFT-stamped deck or document to validate story, pacing, and layout before /write."
license: MIT
metadata:
  kind: task
  author: Médéric HURIER (Fmind)
  source: github.com/fmind/dot/tree/main/skills/draft
  created: "2026-11-27"
  updated: "2026-12-06"
---

# Draft Big Deliverables

Build a fast, shareable, near-final draft for big documents and slide decks when narrative or layout is not yet locked, then wait for approval before moving to [write](../write/SKILL.md). Skip `/draft` for short emails, chat messages, quick notes, or locked briefs: go straight to [write](../write/SKILL.md) or [humanize](../humanize/SKILL.md).

## Core Principles

1. **Align first (Step 0)**: follow [humanize](../humanize/SKILL.md#align-first--offer-variants) when audience, goal, facts, or register are unclear, or test a 3+ variant slice via [calibrate](../calibrate/SKILL.md).
1. **Draft in the final medium**: use `@local/fmind:0.1.0` starters (`fmind-deck`, `fmind-brief`) for Typst decks and standalone PDF briefs so `/write` requires zero rewrite. For native Google Docs, native Google Slides, or Google Sheets, draft directly via [write/doc](../write/references/doc/GUIDE.md), [write/slides](../write/references/slides/GUIDE.md), or [write/sheets](../write/references/sheets/GUIDE.md) with a `[DRAFT] ` title prefix and `DRAFT` badge to avoid double authoring.
1. **Clean `DRAFT` stamps and honest proof**: set `draft: true` (or `--input draft=true` with `draft: auto`) on `fmind-deck` / `fmind-brief` (plus `palette: "neutral"` or a customer color dict for non-Fmind work) and `[DRAFT]` in filenames and Workspace titles. Use `[DATE - TBC]`, `[$ TBC]`, or `[TARGET]` only for missing inputs; never invent ROI or benchmark figures (use contrast cards, qualitative trade-offs, or a bounded pilot per [slide examples](../humanize/references/examples/slides.md) and [doc examples](../humanize/references/examples/docs.md)).
1. **Real simple visuals, placeholders only for captures**: build real simple diagrams and `[DRAFT]`-stamped charts from real preliminary data right in `/draft`. Reserve dashed `capture-slot(...)` boxes strictly for external captures (live screenshots, terminal demos).

## Workflow

1. **Create a private scratch dir** (`umask 077; SCRATCH="$(mktemp -d)"`; `@local/fmind:0.1.0` resolves offline via `TYPST_PACKAGE_PATH`):
   - **Typst slide deck**: copy [wireframe-slides.typ](templates/wireframe-slides.typ) (`fmind-deck(..., draft: true)`), follow [slide examples](../humanize/references/examples/slides.md), and run [build_typst_deck.py](../write/references/typst-deck/scripts/build_typst_deck.py) with `--allow-draft` to enforce font, bold-star, word-cap, and slide-count gates early:

     ```bash
     cp ~/.agents/skills/draft/templates/wireframe-slides.typ "$SCRATCH/draft-deck.typ"
     python3 -I ~/.agents/skills/write/references/typst-deck/scripts/build_typst_deck.py check \
       "$SCRATCH/draft-deck.typ" --allow-draft --expected-slides 3 --max-words 75 --json
     ```

   - **Typst PDF brief or ADR**: copy [wireframe-doc.typ](templates/wireframe-doc.typ) (`fmind-brief(..., draft: true)`), follow [doc examples](../humanize/references/examples/docs.md), and export PDF + multi-page PNGs:

     ```bash
     cp ~/.agents/skills/draft/templates/wireframe-doc.typ "$SCRATCH/draft-doc.typ"
     typst compile "$SCRATCH/draft-doc.typ" "$SCRATCH/draft-doc.pdf"
     typst compile --format png --ppi 144 "$SCRATCH/draft-doc.typ" "$SCRATCH/draft-doc-{p}.png"
     ```

   - **Native Workspace draft (`.gdoc`, Slides, Sheets)**: use the matching `write` guide with `[DRAFT] ` in the title and verify live `modifiedTime` before revising an existing file.
1. **Inspect every rendered page directly**: view `_preview/*.png`, `draft-doc-*.png`, or exported Drive PDFs for balance, readable fonts, _Source:_ spacing, and zero leaks.
1. **Wait for approval**: once approved, finalize via [write](../write/SKILL.md#moving-from-draft-to-write) (or flip `draft: false` and recompile standalone `fmind-brief` PDFs per [write/doc](../write/references/doc/GUIDE.md#format-choice)).

## Gotchas

- **Multi-page PNGs need `{p}`**: export `fmind-brief` previews as `draft-doc-{p}.png`.
- **`--allow-draft` is draft-only**: `build_typst_deck.py check` fails closed on `<fmind-draft-mode>` by default so drafts never ship by accident.
- **Zero theme copying**: both starters import `@local/fmind:0.1.0`, so moving to `/write` needs no macro rewrites.

## Documentation

- Companions: [calibrate](../calibrate/SKILL.md), [write](../write/SKILL.md), [humanize](../humanize/SKILL.md), [diagrams-as-code](../diagrams-as-code/SKILL.md), [proposal](../proposal/SKILL.md).
