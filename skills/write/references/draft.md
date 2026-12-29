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

- **Align first**: Follow [humanize](../../humanize/SKILL.md#align--pre-send-gate) when audience, goal, facts, or register are unclear, or test variants via [calibrate](../../humanize/references/calibrate.md).
- **Draft natively**: Use [write/doc](doc/GUIDE.md), [write/slides](slides/GUIDE.md), or [write/sheets](sheets/GUIDE.md) for Workspace drafts, or Markdown for repo specs.

### Stamps, proof, and visuals

- **Mark drafts consistently**: Pair a `[DRAFT] ` title prefix (and filename prefix) with one visible `DRAFT` marker (cover header or `DRAFT` pill).
- **Isolate customer palettes**: Use client brand tokens (or neutral defaults) for non-Fmind work so Fmind colors never leak.
- **Keep proof honest**: Use `[DATE - TBC]`, `[$ TBC]`, or `[TARGET]` only for missing inputs, never inventing ROI or benchmarks ([doc examples](../../humanize/references/examples/docs.md)).
- **Build real simple visuals**: Render real diagrams and `[DRAFT]`-stamped charts from preliminary data during drafting.
- **Reserve capture slots**: Use dashed placeholder boxes strictly for external captures like live screenshots or terminal demos.

## Workflow

### 1. Set up scratch and check Drive state

- Use the `umask 077` scratch setup and `modifiedTime` check from [write](../SKILL.md#1-isolate-scratch-and-verify-live-drive-state).

### 2. Draft in the target medium

- **Workspace draft**: Use [write/doc](doc/GUIDE.md), [write/slides](slides/GUIDE.md), or [write/sheets](sheets/GUIDE.md) with a `[DRAFT] ` prefix.
- **Markdown draft**: Use [doc examples](../../humanize/references/examples/docs.md) with inline Mermaid (or Typst PNGs per [diagrams-as-code](../../diagrams-as-code/SKILL.md) when branded).
- **Executable spec draft**: Route informal feature feedback bound for `tests/claims/` or `claim_*_test.go` to [spec](../../docs/references/spec/GUIDE.md).

### 3. Inspect every rendered page directly

- Export Drive PDFs or slide thumbnails and inspect every page for balance, readable fonts, _Source:_ spacing, and zero leaks.

### 4. Wait for approval

- Stop after presenting the draft and wait for sign-off before finalizing via [write](../SKILL.md#moving-from-draft-to-write).

## Gotchas

- **Preserve comments on edits**: Patch existing `.gdoc` files with `documents.batchUpdate` rather than overwriting.
- **Keep drafts unmistakable**: Pair `[DRAFT] ` on the title/filename with one visible `DRAFT` marker so unfinished work never ships by accident.
