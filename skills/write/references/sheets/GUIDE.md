---
name: sheets
description: "Create or update Google Sheets (and optional .xlsx export) via gws sheets and Drive upload."
---

# Write Google Sheets

Create and update Google Sheets via [gws](../../../gws/SKILL.md) (`gws sheets`) and [`drive_upload.py`](../../../gws/scripts/drive_upload.py).

Follow [humanize](../../../humanize/SKILL.md), [sheets examples](../../../humanize/references/examples/sheets.md), and customer brand or `~/.agents/DESIGN.md` for workbook hierarchy and visual cues, and see [recipes.md](references/recipes.md) for schema-verified `batchUpdate` payloads and readback checks.

## Authoring Paths

- **Native Sheets API (`spreadsheets.create` + `values.batchUpdate` + `spreadsheets.batchUpdate`)**: Create the sheet (`gws sheets spreadsheets create`), move it to `<FOLDER_ID>` via `gws drive files update`, write `RAW` data plus `USER_ENTERED` formulas, and apply formatting, native Tables (`addTable`), `gradientRule` scales, and explicit column widths ([recipes.md](references/recipes.md)).
- **CSV or `.xlsx` import via Drive**: Upload an existing local workbook via [`drive_upload.py`](../../../gws/scripts/drive_upload.py) (`--dry-run --json` first).
- **Client template copy**: Copy an existing Sheet via `gws drive files copy` with explicit `parents: ["<FOLDER_ID>"]` (overrides source ACLs), then write only input ranges via `values.batchUpdate`.

```bash
# import local .xlsx or .csv to Google Sheets:
python3 -I ~/.agents/skills/gws/scripts/drive_upload.py "$SCRATCH/model.xlsx" \
  --drive-folder "<FOLDER_ID>" --name "<Title>" \
  --target-mime application/vnd.google-apps.spreadsheet --dry-run --json
```

## Workflow

### 1. Isolate scratch and verify auth

- Follow [gws](../../../gws/SKILL.md#workflow) and [write](../../SKILL.md#moving-from-draft-to-write) using a `077` scratch directory, verifying `gws auth status`, folder or `spreadsheetId`, and live `modifiedTime` before editing.

```bash
umask 077 && SCRATCH="$(mktemp -d)"
```

### 2. Write values safely (`RAW` vs `USER_ENTERED`)

- Default to `valueInputOption: RAW` so untrusted text starting with `=`, `+`, `-`, or `@` never executes as a formula.
- Use `USER_ENTERED` only on explicit authored formulas, keep `values` rectangular, and quote spaced tab names (`'Cost Model'!A1:F20`).

### 3. Structure and format (`spreadsheets.batchUpdate`)

- Follow [sheets examples](../../../humanize/references/examples/sheets.md) and [recipes.md](references/recipes.md), keeping `DRAFT` marks until verified.
- For simple operational trackers, keep one lean tab with only owner-agreed columns.

### 4. Read back and verify

- Check formatted ranges with `spreadsheets.values.batchGet`, failing closed on formula error tokens (`#REF!`, `#NAME?`, `#VALUE!`, `#DIV/0!`, `#N/A`, `#NUM!`, `#ERROR!`).
- Inspect exported PDF pages (`drive.files.export` as `application/pdf`) directly for clipped headers or page splits, optionally export `.xlsx`, and reconcile numeric models per [subagent](../../../subagent/SKILL.md).

### 5. Hand off

- Return `[<Title>](https://docs.google.com/spreadsheets/d/<ID>/edit)` and never widen Drive sharing without explicit approval.

## Gotchas

### Formula safety and locale

- **Formula injection**: Never pass external or untrusted text with `valueInputOption: USER_ENTERED`.
- **Locale-dependent formulas**: `USER_ENTERED` parses separators per `locale` (`en_US` uses `,` and `.`), so set `properties.locale` on create.

### Tables and idempotent writes

- **Native Table vs basic filter**: `addTable` includes built-in filtering and sorting, so do not combine `setBasicFilter` on the same range, and keep `fontSize` as an integer.
- **No blind `append` retries**: `values.append` is non-idempotent, so write explicit A1 ranges via `values.batchUpdate`.

## Documentation

- [Google Sheets API](https://developers.google.com/workspace/sheets/api/guides/concepts)
- [Sheets values](https://developers.google.com/workspace/sheets/api/guides/values)
- [Sheets `batchUpdate`](https://developers.google.com/workspace/sheets/api/guides/batchupdate)
- Companion skills: [gws](../../../gws/SKILL.md), [humanize](../../../humanize/SKILL.md), [write/doc](../doc/GUIDE.md), [write/slides](../slides/GUIDE.md).
