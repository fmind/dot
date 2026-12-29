---
name: draft
description: "Build a near-final, DRAFT-stamped deck or document to validate story, pacing, and layout before finalizing."
---

# Draft Big Deliverables

Build a fast, shareable draft for big documents, slide decks, or multi-tab workbooks before locking narrative, then wait for approval before moving to [write](../SKILL.md).

Skip drafting for short emails, chat messages, quick notes, offline HTML prototypes ([write/html](html/GUIDE.md)), or locked briefs.

Follow [spec](../../docs/references/spec/GUIDE.md) for feature specs bound for executable `tests/claims/` or Go `claim_*_test.go`.

## Core Principles

### Alignment and medium

- **Align first**: Follow [humanize](../../humanize/SKILL.md#align--pre-send-gate) when audience, goal, facts, or register are unclear, or test variants via [calibrate](../../humanize/references/calibrate/GUIDE.md).
- **Draft Workspace files natively**: Use [write/doc](doc/GUIDE.md), [write/slides](slides/GUIDE.md), or [write/sheets](sheets/GUIDE.md) with a `[DRAFT] ` title prefix.

### Stamps, proof, and visuals

- **Stamp drafts clearly**: Include `[DRAFT]` in filenames, Workspace titles, and cover headers.
- **Isolate customer palettes**: Use client brand tokens (or neutral defaults) for non-Fmind work so Fmind colors never leak.
- **Keep proof honest**: Use `[DATE - TBC]`, `[$ TBC]`, or `[TARGET]` only for missing inputs, never inventing ROI or benchmarks ([slide examples](../../humanize/references/examples/slides.md), [doc examples](../../humanize/references/examples/docs.md)).
- **Build real simple visuals**: Render real diagrams and `[DRAFT]`-stamped charts from preliminary data during drafting.
- **Reserve capture slots**: Use dashed placeholder boxes strictly for external captures like live screenshots or terminal demos.

## Workflow

### 1. Create a private scratch directory

- Isolate local draft files in a `077` temp directory.

```bash
umask 077 && SCRATCH="$(mktemp -d)" && trap 'rm -rf "$SCRATCH"' EXIT
```

### 2. Draft in the target medium

- **Native Workspace draft**: Use [write/doc](doc/GUIDE.md), [write/slides](slides/GUIDE.md), or [write/sheets](sheets/GUIDE.md) with a `[DRAFT] ` prefix, checking `modifiedTime` before revising existing files.
- **Markdown draft**: Follow [doc examples](../../humanize/references/examples/docs.md) using inline Mermaid fences (or Typst PNGs per [diagrams-as-code](../../diagrams-as-code/SKILL.md) when branded).

### 3. Inspect every rendered page directly

- Export Drive PDFs or slide thumbnails and inspect every page for balance, readable fonts, _Source:_ spacing, and zero leaks.

### 4. Wait for approval

- Stop after presenting the draft and wait for sign-off before finalizing via [write](../SKILL.md#moving-from-draft-to-write).

## Gotchas

- **Preserve comments on edits**: Check live `modifiedTime` and patch existing `.gdoc` files with `documents.batchUpdate` rather than overwriting.
- **Keep drafts unmistakably marked**: Pair a `[DRAFT] ` title prefix with one visible `DRAFT` marker so unfinished work never ships by accident.

## Documentation

- [calibrate](../../humanize/references/calibrate/GUIDE.md)
- [spec](../../docs/references/spec/GUIDE.md)
- [write](../SKILL.md)
- [estimate](../../estimate/SKILL.md)
