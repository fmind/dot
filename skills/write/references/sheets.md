---
name: sheets
description: "Create or update Google Sheets (and optional .xlsx export) via gws sheets and Drive upload."
---

# Write Google Sheets

Create and update Google Sheets via [gws](../../gws/SKILL.md) (`gws sheets`) and [drive_upload.py](../../gws/scripts/drive_upload.py).

Follow [humanize](../../humanize/SKILL.md) and customer brand tokens (or `~/.agents/DESIGN.md`).

## Authoring Paths

- **Native Sheets API**: Create via `spreadsheets create`, move to `<FOLDER_ID>`, and write `RAW` data plus `USER_ENTERED` formulas.
- Apply `spreadsheets.batchUpdate` for `addTable`, `addConditionalFormatRule`, and `updateDimensionProperties`.
- **CSV or `.xlsx` import**: Upload via `drive_upload.py` with `--target-mime application/vnd.google-apps.spreadsheet` (`--dry-run --json` first).
- **Template copy**: Copy via `gws drive files copy` with `parents: ["<FOLDER_ID>"]` (overrides source ACLs), then update ranges via `values.batchUpdate`.

## Workflow

### 1. Isolate scratch and write values safely

- Use `$SCRATCH` and the `modifiedTime` check from [write](../SKILL.md#1-isolate-scratch-and-verify-live-drive-state), verifying `gws auth status` and target folder or `spreadsheetId`.
- Default to `valueInputOption: RAW` so untrusted text starting with `=`, `+`, `-`, or `@` never executes as a formula.
- Use `USER_ENTERED` only on explicit authored formulas.

```bash
set -euo pipefail
# Safe literal data (prevents formula injection)
gws sheets spreadsheets values batchUpdate \
  --params "$(jq -n --arg id "$SHEET_ID" '{spreadsheetId:$id}')" \
  --json "$(jq -n '{valueInputOption:"RAW",data:[{range:"\u0027Raw line\u0027!A1:C3",values:[["Service","Environment","Net Cost"],["Cloud Run","prod",520],["BigQuery","prod",180]]}]}')" \
  --format json

# Authored formulas only
gws sheets spreadsheets values batchUpdate \
  --params "$(jq -n --arg id "$SHEET_ID" '{spreadsheetId:$id}')" \
  --json "$(jq -n '{valueInputOption:"USER_ENTERED",data:[{range:"Overview!B2",values:[["=SUM(\u0027Raw line\u0027!C2:C3)"]]}]}')" \
  --format json
```

### 2. Read back and fail closed on formula errors

- Dry-run formatting payloads (`gws sheets spreadsheets batchUpdate --dry-run`), then read back formatted ranges and fail closed on formula error tokens.
- Inspect exported PDF pages for clipped headers or page splits, optionally export `.xlsx`, and return `[<Title>](https://docs.google.com/spreadsheets/d/<ID>/edit)`.

```bash
set -euo pipefail
resp="$(gws sheets spreadsheets values batchGet \
  --params "$(jq -n --arg id "$SHEET_ID" '{spreadsheetId:$id,ranges:["Overview!A1:H40","\u0027Raw line\u0027!A1:H200"],valueRenderOption:"FORMATTED_VALUE"}')" \
  --format json)"
printf '%s\n' "$resp" \
  | jq -e '[.. | strings | select(test("^#(REF!|NAME\\?|VALUE!|DIV/0!|N/A|NUM!|NULL!|ERROR!)$"))] | length == 0'
```

## Executive-to-Raw Layout

| Tab            | Role                      | Key elements                                                                                                    |
| :------------- | :------------------------ | :-------------------------------------------------------------------------------------------------------------- |
| 1. `Overview`  | 1-page executive snapshot | Title + `DRAFT` badge while unverified, **3 KPI cards**, **1 to 2 tables**, **1 native chart**                  |
| 2. `Breakdown` | Category deep dive        | Single-hue color scale + semantic MoM pills (`~/.agents/DESIGN.md`), reconciliation check, **1 native chart**   |
| 3. `Raw line`  | Actionable source rows    | Native Table (filters/sorting, alternating bands), row-level net formulas, padded headers, no `Data Source` col |
| 4. `Sources`   | Human & agent lineage     | **Data Lineage & Proofs** table (scope, source, command/URL, period, status, reconciled totals) + **Glossary**  |

- Keep simple operational trackers to 1 to 3 lean tabs, and format currency (`$#,##0.00`, `€#,##0.00`) and dates (`YYYY-MM-DD`).
- Use native charts over `SPARKLINE`, and pad column widths (`+36` to `+44px`) for filter arrows.

## Gotchas

- **Formula injection**: Never pass external or untrusted text with `valueInputOption: USER_ENTERED`.
- **Locale-dependent formulas**: `USER_ENTERED` parses separators per `locale` (`en_US` uses `,` and `.`), so set `properties.locale` on create.
- **Native Table vs basic filter**: `addTable` includes built-in filtering and sorting, so skip `setBasicFilter` on the same range and keep `fontSize` as an integer.
- **No blind `append` retries**: `values.append` is non-idempotent, so write explicit A1 ranges via `values.batchUpdate`.
- **Sharing boundaries**: Never widen Drive sharing without explicit approval.
