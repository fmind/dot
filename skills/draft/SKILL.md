---
name: draft
description: "Build a near-final, DRAFT-stamped deck or document to validate story, pacing, and layout before /write."
---

# Draft Big Deliverables

Build a fast, shareable, near-final draft for big documents, slide decks, or multi-tab workbooks when narrative or layout is not yet locked, then wait for approval before moving to [write](../write/SKILL.md).

Skip `/draft` for short emails, chat messages, quick notes, offline HTML prototypes ([write/html](../write/references/html/GUIDE.md)), or locked briefs, and follow [spec](../spec/SKILL.md) for feature specs bound for executable `tests/claims/`.

## Core Principles

### Alignment and medium

- **Align first (Step 0)**: Follow [humanize](../humanize/SKILL.md#align-first--offer-variants) when audience, goal, facts, or register are unclear, or test a 3+ variant slice via [calibrate](../calibrate/SKILL.md).
- **Draft Typst in the final starter**: Use `@local/fmind:0.1.0` starters (`fmind-deck`, `fmind-brief`) for Typst decks and standalone PDF briefs so `/write` needs zero rewrite.
- **Draft Workspace files natively**: Draft Google Docs, Slides, or Sheets directly via [write/doc](../write/references/doc/GUIDE.md), [write/slides](../write/references/slides/GUIDE.md), or [write/sheets](../write/references/sheets/GUIDE.md) with a `[DRAFT] ` title prefix and `DRAFT` badge.

### Stamps, proof, and visuals

- **Apply clean `DRAFT` stamps**: Set `draft: true` (or `draft: auto` with `--input draft=true`) on `fmind-deck` and `fmind-brief` (plus `palette: "neutral"` or client tokens for non-Fmind work) and `[DRAFT]` in filenames and Workspace titles.
- **Keep proof honest**: Use `[DATE - TBC]`, `[$ TBC]`, or `[TARGET]` only for missing inputs, and never invent ROI or benchmark figures ([slide examples](../humanize/references/examples/slides.md), [doc examples](../humanize/references/examples/docs.md)).
- **Build real simple visuals**: Render real diagrams and `[DRAFT]`-stamped charts from preliminary data right in `/draft`.
- **Reserve placeholders for captures**: Use dashed `capture-slot(...)` boxes strictly for external captures like live screenshots or terminal demos.

## Workflow

### 1. Create a private scratch directory

- Isolate draft files under a `077` temp directory (`@local/fmind:0.1.0` resolves offline via `TYPST_PACKAGE_PATH`).

```bash
umask 077 && SCRATCH="$(mktemp -d)"
```

### 2. Draft in the target medium

- **Typst slide deck**: Copy [wireframe-slides.typ](templates/wireframe-slides.typ) (`fmind-deck(..., draft: true)`), follow [slide examples](../humanize/references/examples/slides.md), and gate early with [build_typst_deck.py](../write/references/typst-deck/scripts/build_typst_deck.py) `--allow-draft`.
- **Typst PDF brief or ADR**: Copy [wireframe-doc.typ](templates/wireframe-doc.typ) (`fmind-brief(..., draft: true)`), follow [doc examples](../humanize/references/examples/docs.md), and export PDF plus multi-page PNGs.
- **Native Workspace draft (`.gdoc`, Slides, Sheets)**: Use the matching `write` guide with `[DRAFT] ` in the title, and verify live `modifiedTime` before revising an existing file.

```bash
# Typst slide deck draft:
cp ~/.agents/skills/draft/templates/wireframe-slides.typ "$SCRATCH/draft-deck.typ"
python3 -I ~/.agents/skills/write/references/typst-deck/scripts/build_typst_deck.py check \
  "$SCRATCH/draft-deck.typ" --allow-draft --expected-slides 3 --max-words 75 --json

# Typst PDF brief draft:
cp ~/.agents/skills/draft/templates/wireframe-doc.typ "$SCRATCH/draft-doc.typ"
typst compile "$SCRATCH/draft-doc.typ" "$SCRATCH/draft-doc.pdf"
typst compile --format png --ppi 144 "$SCRATCH/draft-doc.typ" "$SCRATCH/draft-doc-{p}.png"
```

### 3. Inspect every rendered page directly

- View `_preview/*.png`, `draft-doc-*.png`, or exported Drive PDFs for balance, readable fonts, _Source:_ spacing, and zero leaks.

### 4. Wait for approval

- Stop after presenting the draft and wait for sign-off before finalizing via [write](../write/SKILL.md#moving-from-draft-to-write) (or flip `draft: false` and recompile standalone `fmind-brief` PDFs per [write/doc](../write/references/doc/GUIDE.md#format-choice)).

## Gotchas

- **Multi-page PNGs need `{p}`**: Export `fmind-brief` previews as `draft-doc-{p}.png`.
- **`--allow-draft` is draft-only**: `build_typst_deck.py check` fails closed on `<fmind-draft-mode>` by default so drafts never ship by accident.
- **Zero theme copying**: Both starters import `@local/fmind:0.1.0`, so moving to `/write` needs no macro rewrites.

## Documentation

- Companion skills: [calibrate](../calibrate/SKILL.md), [spec](../spec/SKILL.md), [write](../write/SKILL.md), [humanize](../humanize/SKILL.md), [diagrams-as-code](../diagrams-as-code/SKILL.md), [proposal](../proposal/SKILL.md).
