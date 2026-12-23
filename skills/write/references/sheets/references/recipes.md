# Google Sheets API Recipes

Schema-verified `gws sheets` payloads for safe value writes, native Tables, gradient scales, filter-safe column widths, and error-token readback.

Run all `gws` calls from a private `.env`-free `$SCRATCH` directory.

## 1. Split `RAW` Data and `USER_ENTERED` Formulas

Write untrusted or text values with `RAW` first, then write authored formulas in a separate `USER_ENTERED` call:

```bash
set -euo pipefail
# Safe literal data (prevents formula injection on =, +, -, @)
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

## 2. Native Table, Gradient Scale, and Column Widths

Apply `addTable`, single-hue `gradientRule` (`#FFFFFF` to `#D2E3FC`), and explicit filter-safe `pixelSize` widths (`+36` to `+44px` beyond header text) via `spreadsheets.batchUpdate`:

```json
{
  "requests": [
    {
      "addTable": {
        "table": {
          "name": "Raw_Spend",
          "range": { "sheetId": 0, "startRowIndex": 0, "endRowIndex": 3, "startColumnIndex": 0, "endColumnIndex": 3 },
          "rowsProperties": {
            "headerColorStyle": { "rgbColor": { "red": 0.09, "green": 0.31, "blue": 0.65 } },
            "firstBandColorStyle": { "rgbColor": { "red": 1, "green": 1, "blue": 1 } },
            "secondBandColorStyle": { "rgbColor": { "red": 0.95, "green": 0.95, "blue": 0.96 } }
          }
        }
      }
    },
    {
      "addConditionalFormatRule": {
        "index": 0,
        "rule": {
          "ranges": [
            { "sheetId": 0, "startRowIndex": 1, "endRowIndex": 3, "startColumnIndex": 2, "endColumnIndex": 3 }
          ],
          "gradientRule": {
            "minpoint": { "type": "MIN", "colorStyle": { "rgbColor": { "red": 1, "green": 1, "blue": 1 } } },
            "maxpoint": { "type": "MAX", "colorStyle": { "rgbColor": { "red": 0.82, "green": 0.89, "blue": 0.99 } } }
          }
        }
      }
    },
    {
      "updateDimensionProperties": {
        "range": { "sheetId": 0, "dimension": "COLUMNS", "startIndex": 1, "endIndex": 2 },
        "properties": { "pixelSize": 156 },
        "fields": "pixelSize"
      }
    }
  ]
}
```

Test serialization first with `--dry-run`, then execute:

```bash
gws sheets spreadsheets batchUpdate \
  --params "$(jq -n --arg id "$SHEET_ID" '{spreadsheetId:$id}')" \
  --json "$(cat "$SCRATCH/format.json")" --dry-run
```

## 3. Fail-Closed Error Token Check

Read back formatted values across all tabs and fail on formula error tokens before sharing:

```bash
set -euo pipefail
resp="$(
  gws sheets spreadsheets values batchGet \
    --params "$(jq -n --arg id "$SHEET_ID" '{spreadsheetId:$id,ranges:["Overview!A1:H40","\u0027Raw line\u0027!A1:H200"],valueRenderOption:"FORMATTED_VALUE"}')" \
    --format json
)"
printf '%s\n' "$resp" \
  | jq -e '[.. | strings | select(test("^#(REF!|NAME\\?|VALUE!|DIV/0!|N/A|NUM!|NULL!|ERROR!)$"))] | length == 0'
```

## Documentation

- [Sheets `spreadsheets.batchUpdate`](https://developers.google.com/workspace/sheets/api/reference/rest/v4/spreadsheets/batchUpdate)
- [Sheets Tables](https://developers.google.com/workspace/sheets/api/guides/tables)
