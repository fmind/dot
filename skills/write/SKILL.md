---
name: write
description: "Draft and build Google Docs, Sheets, Slides, and Gmail drafts via gws."
---

# Write Workspace Deliverables

Create and update Google Docs, Sheets, Slides, and Gmail drafts (never send) via [gws](../gws/SKILL.md).

Follow [humanize](../humanize/SKILL.md) for voice, alignment, and pre-send gates, [calibrate](../humanize/references/calibrate.md) for explicit style-calibration rounds, and [diagrams-as-code](../diagrams-as-code/SKILL.md) for visuals.

## Drafting & finalizing

Build a fast `DRAFT`-stamped version first and wait for approval on multi-section docs or decks before finalizing without expanding approved copy.

### 1. Isolate scratch and verify live Drive state

- Create a private `077` scratch directory with an empty `.env` sentinel and an `EXIT` trap, preserving any repo-scoped `mise` `GOOGLE_WORKSPACE_CLI_CONFIG_DIR` before entering `$SCRATCH`.
- Confirm every figure, version, date, and URL live, keeping traceability links in speaker notes or bottom source notes.
- Check live `modifiedTime` via `gws drive files get` (`supportsAllDrives: true`) before editing any Workspace file so snapshots never overwrite collaborator edits.

```bash
umask 077 && SCRATCH="$(mktemp -d)" && trap 'rm -rf "$SCRATCH"' EXIT && : > "$SCRATCH/.env"
gws_cfg="${GOOGLE_WORKSPACE_CLI_CONFIG_DIR:-$(mise env --json 2>/dev/null | jq -r '.GOOGLE_WORKSPACE_CLI_CONFIG_DIR // empty')}"
[ -n "$gws_cfg" ] && export GOOGLE_WORKSPACE_CLI_CONFIG_DIR="$gws_cfg"
gws drive files get --params "$(jq -n --arg id "$FILE_ID" '{fileId:$id,supportsAllDrives:true,fields:"id,name,mimeType,modifiedTime"}')" --format json
```

### 2. Draft stamps, palettes, and honest proof

- **Mark drafts unmistakably**: Pair a `[DRAFT] ` title prefix (and filename prefix) with one visible `DRAFT` marker (cover header or `DRAFT` pill).
- **Isolate customer palettes**: Use client brand tokens (or neutral defaults) for non-Fmind work so Fmind colors never leak.
- **Finalize cleanly**: Strip `[DRAFT] ` prefixes and `DRAFT` markers once approved, replace capture slots with real screenshots, inspect rendered exports directly, and check inherited ACLs on `drive.files.copy` into shared folders (never widening sharing without approval per [gws](../gws/SKILL.md)).

## Task guides

<!-- guides:start -->

- [doc](references/doc.md): Create or update Google Docs (.gdoc or native .md) via gws.
- [mail](references/mail.md): Draft Gmail emails and replies in the recipient's language without sending.
- [sheets](references/sheets.md): Create or update Google Sheets (and optional .xlsx export) via gws sheets and Drive upload.
- [slides](references/slides.md): Create or update native editable Google Slides via gws slides and Drive upload.

<!-- guides:end -->

## Documentation

- [humanize](../humanize/SKILL.md)
- [estimate](../estimate/SKILL.md)
- [subagent](../subagent/SKILL.md)
- [gws](../gws/SKILL.md)
- [diagrams-as-code](../diagrams-as-code/SKILL.md)
