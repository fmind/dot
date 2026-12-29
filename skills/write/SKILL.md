---
name: write
description: "Draft and build Google Docs, Sheets, Slides (including editable UI mockups), Gmail drafts, and offline HTML prototypes/dashboards."
---

# Write Finished Deliverables

Turn an approved [draft](references/draft.md) or direct brief into a finished deliverable across Docs, Sheets, Slides, Gmail drafts (never send), or offline HTML.

Follow [humanize](../humanize/SKILL.md) for alignment, voice, and pre-send gates, [calibrate](../humanize/references/calibrate.md) when framing is open, and [diagrams-as-code](../diagrams-as-code/SKILL.md) for visuals.

Keep this skill focused on channel plumbing ([gws](../gws/SKILL.md), `077` scratch dirs, verified uploads).

## Moving from draft to write

Run [draft](references/draft.md) first and wait for approval on big decks or multi-section docs with an unlocked narrative.

Finalize without expanding approved copy unless asked.

### 1. Isolate scratch and verify live Drive state

- Create a private `077` scratch directory with an `EXIT` trap for every `gws` call and draft artifact.
- Confirm every figure, version, date, and URL live, keeping traceability links in speaker notes or bottom source notes.
- Check live `modifiedTime` via `gws drive files get` (`supportsAllDrives: true`) before editing any Workspace file so snapshots never overwrite collaborator edits.

```bash
umask 077 && SCRATCH="$(mktemp -d)" && trap 'rm -rf "$SCRATCH"' EXIT
gws drive files get --params "$(jq -n --arg id "$FILE_ID" '{fileId:$id,supportsAllDrives:true,fields:"id,name,mimeType,modifiedTime"}')" --format json
```

### 2. Capture real visuals

- Replace capture placeholders with real screenshots or VHS terminal demos, asking the user for a screenshot only as a last resort.

### 3. Remove draft markers

- Strip `[DRAFT] ` title prefixes and visible `DRAFT` pills or chart stamps once verified, then inspect rendered exports directly.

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

- [humanize](../humanize/SKILL.md): Simplicity rules and golden examples.
- [estimate](../estimate/SKILL.md): Commercial proposals and pricing memos.
- [subagent](../subagent/SKILL.md): Read-only adversarial review gates.
- [gws](../gws/SKILL.md): Google Workspace CLI and Drive uploads.
- [diagrams-as-code](../diagrams-as-code/SKILL.md): Diagrams, charts, and terminal demos.
