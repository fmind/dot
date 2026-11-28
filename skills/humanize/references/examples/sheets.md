# Google Sheets Examples (`write/sheets`)

Calibrated targets for multi-tab executive and operational workbooks: executive-to-raw tab order, 1-page scannable `Overview`, soft single-hue color-scale distributions, currency symbols (`$`, `€`), native Google Sheets Tables with filter-safe column widths, and a dedicated `Sources` tab for human and agent provenance.

## 1. Four-Tab Executive-to-Raw Layout

| Tab            | Role                         | Key elements                                                                                                                                                                                                                                               |
| :------------- | :--------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1. `Overview`  | 1-page executive snapshot    | Title + `DRAFT` badge (while unverified), **3 KPI cards** (big headline formula + short subtext hint such as `"Credits applied: $..."`), **1 to 2 focused tables** (e.g., Monthly Summary + Spend by Service), **1 native chart**                          |
| 2. `Breakdown` | Project / category deep dive | Short summary table with color scale + semantic MoM pills (`#CEEAD6`/`#0D652D`, `#FEEFC3`/`#934900`, `#FAD2CF`/`#A50E0E`), **reconciled cross-tab matrix** (`=IF(ABS(G14-F5)<0.01,"Match","Diff")`), **1 native chart**                                    |
| 3. `Raw line`  | Actionable source rows       | Native **Google Sheets Table** (`addTable`: typed columns, built-in filters/sorting, alternating bands), live row-level net formulas, generous filter-safe column widths, zero `Data Source` column                                                        |
| 4. `Sources`   | Human & agent lineage        | **Data Lineage & Proofs** table (scope, source type, exact CLI command or URL, period, verification status, live row/total reconciliation formulas) + compact **Glossary** table below (promote Glossary to its own tab only on large multi-domain models) |

## 2. Visual and Formula Guardrails

- **Color-scale distributions (`gradientRule`)**: apply a soft single-hue gradient (white `#FFFFFF` -> selection tint `#D2E3FC`) across numeric spend columns so high/low values scan at a glance without visual noise.
- **Currency symbols over ISO text**: format numeric cells (`$#,##0.00` or `€#,##0.00`) and chart axes with symbols; write headers like `Gross Cost` and `Net Cost` instead of `Gross Cost (USD)`.
- **Filter-safe column widths**: `autoResizeDimensions` ignores Table/filter dropdown icons and clips headers such as `Environment`. Set explicit `updateDimensionProperties` pixel widths padded by `+36` to `+44px` beyond header text, then verify visually on the exported PDF.
- **Real charts over inline sparklines**: summarize key tables with one crisp native Google Sheets Column or Bar Chart per tab instead of cramped `SPARKLINE` cells.
- **Safe writes & reconciliation**: write raw strings with `valueInputOption: RAW` (prevents formula injection), write authored formulas with `USER_ENTERED`, set explicit spreadsheet `locale`, and fail closed on `#REF!`, `#NAME?`, `#VALUE!`, `#DIV/0!`, `#N/A`, `#NUM!`, or `#ERROR!`.

## 3. Sheet Anti-Patterns

| Reject                                          | Use instead                                                       | Why                                      |
| :---------------------------------------------- | :---------------------------------------------------------------- | :--------------------------------------- |
| Dense flat gray tables with zero color cues     | `#174EA6` bold headers + soft blue `gradientRule` on spend ranges | Makes magnitudes immediately readable    |
| `SPARKLINE` trend column inside a crowded table | One clean native Column or Bar Chart below the table              | Real charts scan cleanly on 1 page       |
| `Data Source` repeated on every raw row         | Dedicated `Sources` tab with lineage + reconciliation formulas    | Keeps raw data clean and auditable       |
| Bare `autoResizeDimensions` on filtered tables  | Explicit widths with `+36` to `+44px` dropdown padding            | Prevents clipped headers (`Environment`) |
| `addTable` + `setBasicFilter` on same range     | `addTable` alone (built-in filter/sort)                           | Avoids Sheets API conflicts              |
| `Monthly Spend (USD)` in headers                | `Monthly Spend` formatted as `$#,##0.00`                          | Removes visual clutter                   |
