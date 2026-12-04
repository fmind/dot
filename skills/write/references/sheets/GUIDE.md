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

1. **Isolate scratch & verify auth**: run `umask 077; SCRATCH="$(mktemp -d)"` and execute `gws` from `"$SCRATCH"`. Check `gws auth status` without printing secrets, confirm target folder or `spreadsheetId`, and check live `modifiedTime` (`gws drive files get --params '{"fileId":"<ID>","fields":"id,name,modifiedTime,lastModifyingUser(emailAddress)","supportsAllDrives":true}'`) before writing to an existing spreadsheet.
1. **Write values safely (`RAW` vs `USER_ENTERED`)**: default to `valueInputOption: RAW` so untrusted text starting with `=`, `+`, `-`, or `@` never executes as a formula. Use `USER_ENTERED` only on explicit authored formulas, keep `values` rectangular, and quote spaced tab names (`'Cost Model'!A1:F20`).
1. **Structure and format (`spreadsheets.batchUpdate`)**: follow [sheets examples](../../../humanize/references/examples/sheets.md):
   - **Executive-to-raw tabs & `Sources`**: order tabs `Overview` -> breakdown -> `Raw line` -> `Sources` (human/agent lineage + reconciliation formulas; add a compact Glossary at the bottom of `Sources`, or a standalone tab on large models). For simple operational or outreach trackers, keep one lean tab with only owner-agreed columns (skip extra KPI/Overview tabs) and ask before sharing via `gws drive permissions create`.
   - **1-page `Overview` & breakdowns**: put 3 KPI cards (headline + subtext hint), 1 to 2 focused tables, and 1 native chart on `Overview`; pair breakdown summaries with a reconciled cross-tab matrix (`Match` check) and 1 native chart.
   - **Color scales, symbols, Tables, and `DRAFT` marks**: apply soft single-hue `gradientRule` (white to `#D2E3FC`) on spend ranges, semantic status pills, currency symbols (`$`, `€`) instead of `USD`/`EUR` headers, native `addTable` on raw tabs, and clear `DRAFT` titles/banners until verified in `/write`.
1. **Read back & verify**: fetch ranges with `spreadsheets.values.batchGet` (`valueRenderOption: FORMATTED_VALUE`), fail closed on error tokens (`#REF!`, `#NAME?`, `#VALUE!`, `#DIV/0!`, `#N/A`, `#NUM!`, `#ERROR!`), inspect exported PDF pages (`drive.files.export` as `application/pdf`) directly for clipped headers or page splits, optionally export `.xlsx`, and reconcile numeric models per [subagent](../../../subagent/SKILL.md).
1. **Hand off**: return `[<Title>](https://docs.google.com/spreadsheets/d/<ID>/edit)` and never widen Drive sharing without explicit approval.

## Gotchas

- **Formula injection**: never pass external or untrusted text with `valueInputOption: USER_ENTERED`.
- **Locale-dependent formulas**: `USER_ENTERED` parses separators per `locale` (`en_US` uses `,` and `.`); set `properties.locale` on create.
- **`autoResizeDimensions` clips filter headers**: auto-resize ignores filter/Table dropdowns and clips headers like `Environment`; set explicit column widths padded `+36` to `+44px` and inspect exported PDFs.
- **Native Table vs basic filter**: `addTable` includes built-in filtering/sorting; do not combine `setBasicFilter` on the same range, and keep `fontSize` as an integer.
- **Charts, symbols, and lineage**: prefer native charts over inline `SPARKLINE` widgets, use `$`/`€` cell formats instead of `USD`/`EUR` text, and put provenance in `Sources` instead of a raw `Data Source` column.
- **No blind `append` retries**: `values.append` is non-idempotent; write explicit A1 ranges via `values.batchUpdate`.

## Documentation

- [Google Sheets API](https://developers.google.com/workspace/sheets/api/guides/concepts), [Sheets values](https://developers.google.com/workspace/sheets/api/guides/values), [Sheets `batchUpdate`](https://developers.google.com/workspace/sheets/api/guides/batchupdate)
- Companions: [gws](../../../gws/SKILL.md), [humanize](../../../humanize/SKILL.md), [write/doc](../doc/GUIDE.md), [write/slides](../slides/GUIDE.md).
