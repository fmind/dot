---
name: write
description: "Draft and build Google Docs, Sheets, Slides (including editable UI mockups), Gmail drafts, and offline HTML prototypes/dashboards."
---

# Write Finished Deliverables

Turn an approved [draft](references/draft.md) or direct brief into a finished deliverable across Docs, Sheets, Slides, Gmail drafts (never send), or offline HTML.

Follow [humanize](../humanize/SKILL.md) for alignment, voice, and pre-send gates, [calibrate](../humanize/references/calibrate/GUIDE.md) when framing is open, and [diagrams-as-code](../diagrams-as-code/SKILL.md) for visuals.

Keep this skill focused on channel plumbing ([gws](../gws/SKILL.md), `077` scratch dirs, verified uploads).

## Moving from draft to write

Run [draft](references/draft.md) first and wait for approval on big decks or multi-section docs with an unlocked narrative, then finalize without expanding approved copy unless asked.

### 1. Verify claims and live Drive state

- Confirm every figure, version, date, and URL live, and keep public traceability links in slide speaker notes or bottom source notes.
- Check `modifiedTime` via `gws drive files get` before editing any existing Workspace file so cached snapshots never overwrite collaborator edits.

### 2. Capture real visuals

- Replace capture placeholders with real screenshots or VHS terminal demos.
- Ask the user for a screenshot only as a last resort.

### 3. Remove draft markers

- Strip `DRAFT` badges and `[DRAFT]` chart stamps once verified, then inspect rendered exports directly.

## Task guides

<!-- guides:start -->

- [doc](references/doc/GUIDE.md): Create or update Google Docs (.gdoc or native .md) via gws.
- [draft](references/draft.md): Build a near-final, DRAFT-stamped deck or document to validate story, pacing, and layout before finalizing.
- [html](references/html/GUIDE.md): Create self-contained offline HTML dashboards, clickable UI prototypes, and briefs in Python (htpy, daisyUI 5, Altair), then upload via gws.
- [mail](references/mail.md): Draft Gmail emails and replies in the recipient's language without sending.
- [mockups](references/mockups.md): Create 100% native editable 16:9 UI mockups and layout variants in Google Slides instead of Figma for fast team co-editing.
- [sheets](references/sheets/GUIDE.md): Create or update Google Sheets (and optional .xlsx export) via gws sheets and Drive upload.
- [slides](references/slides/GUIDE.md): Create or update native editable Google Slides via gws slides and Drive upload.

<!-- guides:end -->

## Documentation

### Planning and voice

- [humanize](../humanize/SKILL.md): Simplicity rules and golden examples.
- [proposal](../proposal/SKILL.md): Commercial proposals and pricing memos.
- [subagent](../subagent/SKILL.md): Read-only adversarial review gates.

### Channels and inputs

- [gws](../gws/SKILL.md): Google Workspace CLI and Drive uploads.
- [extract](../extract/SKILL.md): Extract source docs, media, and decks.
- [diagrams-as-code](../diagrams-as-code/SKILL.md): Diagrams, charts, and terminal demos.
