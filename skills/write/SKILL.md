---
name: write
description: "Draft and build Google Docs, Sheets, Slides, and Gmail drafts via gws."
---

# Write Workspace Deliverables

Create and update Google Docs, Sheets, Slides, and Gmail drafts (never send) via [gws](../gws/SKILL.md).

Follow [humanize](../humanize/SKILL.md) for voice, alignment, and pre-send gates, [calibrate](../humanize/references/calibrate.md) when framing is open, and [diagrams-as-code](../diagrams-as-code/SKILL.md) for visuals.

## Drafting & Finalizing

Build a fast `DRAFT`-stamped version first and wait for approval on multi-section docs or decks before finalizing without expanding approved copy.

### 1. Isolate scratch and verify live Drive state

- Create a private `077` scratch directory with an `EXIT` trap for every `gws` call and draft artifact.
- Confirm every figure, version, date, and URL live, keeping traceability links in speaker notes or bottom source notes.
- Check live `modifiedTime` via `gws drive files get` (`supportsAllDrives: true`) before editing any Workspace file so snapshots never overwrite collaborator edits.

```bash
umask 077 && SCRATCH="$(mktemp -d)" && trap 'rm -rf "$SCRATCH"' EXIT
gws drive files get --params "$(jq -n --arg id "$FILE_ID" '{fileId:$id,supportsAllDrives:true,fields:"id,name,mimeType,modifiedTime"}')" --format json
```

### 2. Draft stamps, palettes, and honest proof

- **Mark drafts unmistakably**: Pair a `[DRAFT] ` title prefix (and filename prefix) with one visible `DRAFT` marker (cover header or `DRAFT` pill).
- **Isolate customer palettes**: Use client brand tokens (or neutral defaults) for non-Fmind work so Fmind colors never leak.
- **Keep proof honest**: Use `[DATE - TBC]`, `[$ TBC]`, or `[TARGET]` only for missing inputs, never inventing ROI or benchmarks.
- **Finalize cleanly**: Strip `[DRAFT] ` prefixes and `DRAFT` markers once approved.
- Replace any capture slots with real screenshots, and inspect rendered exports directly.

## Task guides

<!-- guides:start -->

- [doc](references/doc/GUIDE.md): Create or update Google Docs (.gdoc or native .md) via gws.
- [mail](references/mail.md): Draft Gmail emails and replies in the recipient's language without sending.
- [sheets](references/sheets.md): Create or update Google Sheets (and optional .xlsx export) via gws sheets and Drive upload.
- [slides](references/slides.md): Create or update native editable Google Slides via gws slides and Drive upload.

<!-- guides:end -->

## Documentation

- [humanize](../humanize/SKILL.md): Simplicity rules and channel examples.
- [estimate](../estimate/SKILL.md): Commercial proposals and pricing memos.
- [subagent](../subagent/SKILL.md): Read-only adversarial review gates.
- [gws](../gws/SKILL.md): Google Workspace CLI and Drive uploads.
- [diagrams-as-code](../diagrams-as-code/SKILL.md): Diagrams and charts.
