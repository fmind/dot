---
name: write
description: "Produce finished Google Docs, Sheets, Slides, Gmail drafts, and 16:9 Typst PDF/PPTX decks from notes or a /draft."
license: MIT
metadata:
  kind: collection
  author: Médéric HURIER (Fmind)
  source: github.com/fmind/dot/tree/main/skills/write
  created: "2026-11-21"
  updated: "2026-11-28"
---

# Write Finished Deliverables

Turn an approved [draft](../draft/SKILL.md) or direct brief into a finished, visually pleasant deliverable: Google Docs, Google Sheets, Google Slides, Gmail drafts (never send), and 16:9 Typst PDF/PPTX decks. If audience, register, or tone is unclear on a high-stakes message or doc, ask 2 to 4 brief alignment questions first (or offer 2 to 3 lightweight variants via [calibrate](../calibrate/SKILL.md)). Keep this skill focused on channel plumbing ([gws](../gws/SKILL.md), isolated `077` scratch dirs, verified uploads) while delegating voice, simplicity, global gotchas, granular examples, and pre-send gates to [humanize](../humanize/SKILL.md) and visuals to [diagrams-as-code](../diagrams-as-code/SKILL.md).

## Moving from `/draft` to `/write`

For substantial decks or multi-section docs whose narrative is not yet locked, run [draft](../draft/SKILL.md) first and wait for approval. Once approved, move to `/write` without expanding approved copy unless explicitly asked:

1. **Verify claims and primary sources**: confirm every figure, version, date, and URL live, and keep public traceability links in slide speaker notes or bottom source notes.
1. **Capture real visuals**: replace external capture placeholders with real screenshots or terminal demos (use browser/headless capture or VHS first; ask the user to supply a screenshot only as a last resort).
1. **Remove draft markers**: strip `DRAFT` badges and `[DRAFT]` chart stamps once verified, then inspect rendered frames or exports directly.

## Task guides

<!-- guides:start -->

- [doc](references/doc/GUIDE.md): Create or update Google Docs via gws as standard .gdoc or native Markdown .md per user choice.
- [mail](references/mail/GUIDE.md): Draft Gmail emails and replies in recipient's language; never send.
- [sheets](references/sheets/GUIDE.md): Create or update Google Sheets (and optional .xlsx export) via gws sheets and Drive upload.
- [slides](references/slides/GUIDE.md): Create or update native editable Google Slides via gws slides and Drive upload.
- [typst-deck](references/typst-deck/GUIDE.md): Create 16:9 Typst decks, PDF/PPTX, and figure cards; upload via gws.

<!-- guides:end -->

## Documentation

- Companions: [draft](../draft/SKILL.md) (idea-first wireframes for big docs and decks), [humanize](../humanize/SKILL.md) (simplicity rules and golden examples), [gws](../gws/SKILL.md), [proposal](../proposal/SKILL.md), [extract](../extract/SKILL.md), [diagrams-as-code](../diagrams-as-code/SKILL.md), [subagent](../subagent/SKILL.md).
