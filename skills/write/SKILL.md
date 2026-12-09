---
name: write
description: "Build final Google Docs, Sheets, Slides, Gmail drafts, and Typst PDF briefs or 16:9 PDF/PPTX decks from notes or /draft."
license: MIT
metadata:
  kind: collection
  author: Médéric HURIER (Fmind)
  source: github.com/fmind/dot/tree/main/skills/write
  created: "2026-11-21"
  updated: "2026-12-09"
---

# Write Finished Deliverables

Turn an approved [draft](../draft/SKILL.md) or direct brief into a finished, visually pleasant deliverable: Google Docs (`.gdoc`/`.md`), standalone Typst PDF briefs (`fmind-brief`), Google Sheets, Google Slides, Gmail drafts (never send), and 16:9 Typst PDF/PPTX decks. Follow [humanize](../humanize/SKILL.md) for Step 0 alignment, voice, simplicity, and pre-send gates, [calibrate](../calibrate/SKILL.md) when framing is uncertain, and [diagrams-as-code](../diagrams-as-code/SKILL.md) for visuals. Keep this skill focused on channel plumbing ([gws](../gws/SKILL.md), isolated `077` scratch dirs, verified uploads).

## Moving from `/draft` to `/write`

For substantial decks or multi-section docs whose narrative is not yet locked, run [draft](../draft/SKILL.md) first and wait for approval. Once approved, move to `/write` without expanding approved copy unless explicitly asked:

1. **Verify claims, live Drive state, and primary sources**: confirm every figure, version, date, and URL live, check `modifiedTime` via `gws drive files get` before editing any existing Workspace file (never overwrite unseen collaborator edits from a cached snapshot), and keep public traceability links in slide speaker notes or bottom source notes.
1. **Capture real visuals**: replace external capture placeholders with real screenshots or terminal demos. Use browser/headless capture or VHS first, and ask the user to supply a screenshot only as a last resort.
1. **Remove draft markers**: strip `DRAFT` badges and `[DRAFT]` chart stamps once verified, then inspect rendered frames or exports directly.

## Task guides

<!-- guides:start -->

- [doc](references/doc/GUIDE.md): Create or update Google Docs (.gdoc or native .md) via gws, or standalone Typst PDF briefs (fmind-brief).
- [mail](references/mail/GUIDE.md): Draft Gmail emails and replies in the recipient's language. Never send.
- [sheets](references/sheets/GUIDE.md): Create or update Google Sheets (and optional .xlsx export) via gws sheets and Drive upload.
- [slides](references/slides/GUIDE.md): Create or update native editable Google Slides via gws slides and Drive upload.
- [typst-deck](references/typst-deck/GUIDE.md): Create 16:9 Typst decks, PDF/PPTX, and figure cards, then upload via gws.

<!-- guides:end -->

## Documentation

- Companions: [draft](../draft/SKILL.md) (idea-first wireframes for big docs and decks), [humanize](../humanize/SKILL.md) (simplicity rules and golden examples), [gws](../gws/SKILL.md), [proposal](../proposal/SKILL.md), [extract](../extract/SKILL.md), [diagrams-as-code](../diagrams-as-code/SKILL.md), [subagent](../subagent/SKILL.md).
