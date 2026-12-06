---
name: sheets
description: "Create or update Google Sheets (and optional .xlsx export) via gws sheets and Drive upload."
---

# Write Google Sheets

Google Sheets plumbing via [gws](../../../gws/SKILL.md) (`gws sheets`) and [`drive_upload.py`](../../../gws/scripts/drive_upload.py). Follow [humanize](../../../humanize/SKILL.md), [sheets examples](../../../humanize/references/examples/sheets.md), and customer brand or `~/.agents/DESIGN.md` for workbook hierarchy and visual cues.

## Authoring Paths

1. **Native Sheets API (`spreadsheets.create` + `values.batchUpdate` + `spreadsheets.batchUpdate`)**: adapt [draft_sheets.py](templates/draft_sheets.py) for frozen `#174EA6` headers, explicit `RAW` data vs `USER_ENTERED` formulas, native Tables (`table: true`), soft blue `gradientRule` color scales, filter-safe column widths, and a `Sources` tab.
1. **CSV / `.xlsx` import via Drive**: upload an existing local file via [`drive_upload.py`](../../../gws/scripts/drive_upload.py):

   ```bash
   python3 -I ~/.agents/skills/gws/scripts/drive_upload.py "$SCRATCH/model.xlsx" \
     --drive-folder "<FOLDER_ID>" --name "<Title>" \
     --target-mime application/vnd.google-apps.spreadsheet --dry-run --json
   ```

1. **Client template copy**: copy an existing Sheet via `gws drive files copy` with explicit `parents: ["<FOLDER_ID>"]` (overrides source ACLs), then write only input ranges via `values.batchUpdate`.

## Workflow

1. **Isolate scratch & verify auth**: follow [gws](../../../gws/SKILL.md#workflow) and [write](../../SKILL.md#moving-from-draft-to-write) (`umask 077; SCRATCH="$(mktemp -d)"`, `gws auth status`, folder/`spreadsheetId`, and live `modifiedTime` before editing).
1. **Write values safely (`RAW` vs `USER_ENTERED`)**: default to `valueInputOption: RAW` so untrusted text starting with `=`, `+`, `-`, or `@` never executes as a formula. Use `USER_ENTERED` only on explicit authored formulas, keep `values` rectangular, and quote spaced tab names (`'Cost Model'!A1:F20`).
1. **Structure and format (`spreadsheets.batchUpdate`)**: apply [sheets examples](../../../humanize/references/examples/sheets.md) (`Overview` -> breakdown -> `Raw line` -> `Sources`, 3 KPI cards, native charts, single-hue `gradientRule`, `$`/`€` formats, native `addTable`, filter-safe `+36` to `+44px` column widths, and `DRAFT` marks until verified). For simple operational or outreach trackers, keep one lean tab with only owner-agreed columns and ask before sharing via `gws drive permissions create`.
1. **Read back & verify**: fetch ranges with `spreadsheets.values.batchGet` (`valueRenderOption: FORMATTED_VALUE`), fail closed on error tokens (`#REF!`, `#NAME?`, `#VALUE!`, `#DIV/0!`, `#N/A`, `#NUM!`, `#ERROR!`), inspect exported PDF pages (`drive.files.export` as `application/pdf`) directly for clipped headers or page splits, optionally export `.xlsx`, and reconcile numeric models per [subagent](../../../subagent/SKILL.md).
1. **Hand off**: return `[<Title>](https://docs.google.com/spreadsheets/d/<ID>/edit)` and never widen Drive sharing without explicit approval.

## Gotchas

- **Formula injection**: never pass external or untrusted text with `valueInputOption: USER_ENTERED`.
- **Locale-dependent formulas**: `USER_ENTERED` parses separators per `locale` (`en_US` uses `,` and `.`); set `properties.locale` on create.
- **Native Table vs basic filter**: `addTable` includes built-in filtering/sorting; do not combine `setBasicFilter` on the same range, and keep `fontSize` as an integer.
- **No blind `append` retries**: `values.append` is non-idempotent; write explicit A1 ranges via `values.batchUpdate`.

## Documentation

- [Google Sheets API](https://developers.google.com/workspace/sheets/api/guides/concepts), [Sheets values](https://developers.google.com/workspace/sheets/api/guides/values), [Sheets `batchUpdate`](https://developers.google.com/workspace/sheets/api/guides/batchupdate)
- Companions: [gws](../../../gws/SKILL.md), [humanize](../../../humanize/SKILL.md), [write/doc](../doc/GUIDE.md), [write/slides](../slides/GUIDE.md).
