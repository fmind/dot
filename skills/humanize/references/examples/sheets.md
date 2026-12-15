# Google Sheets Examples (`write/sheets`)

Calibrated presentation grammar for multi-tab executive and operational workbooks: executive-to-raw tab order, a 1-page scannable `Overview`, soft single-hue visual cues, clean currency symbols (`$`, `€`), native charts, and a dedicated `Sources` tab for human and agent provenance. For Sheets API mechanics (`addTable`, filter-safe widths, `RAW` vs `USER_ENTERED`, locale, and error checks), see [write/sheets](../../../write/references/sheets/GUIDE.md).

## 1. Four-Tab Executive-to-Raw Layout

| Tab            | Role                         | Key elements                                                                                                                                                                                                             |
| :------------- | :--------------------------- | :----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1. `Overview`  | 1-page executive snapshot    | Title + `DRAFT` badge while unverified, **3 KPI cards** (big headline metric + short subtext hint such as `"Credits applied: $..."`), **1 to 2 focused tables** (Monthly Summary + Spend by Service), **1 native chart** |
| 2. `Breakdown` | Project / category deep dive | Short summary table with single-hue color scale + semantic MoM pills (soft green, amber, red from `~/.agents/DESIGN.md`), cross-tab reconciliation check, and **1 native chart**                                         |
| 3. `Raw line`  | Actionable source rows       | Native Google Sheets Table (typed columns, built-in filters/sorting, alternating bands), live row-level net formulas, generous header widths so dropdowns never clip text, zero repeated `Data Source` column            |
| 4. `Sources`   | Human & agent lineage        | **Data Lineage & Proofs** table (scope, source type, exact command or URL, period, verification status, reconciled row/total checks) + compact **Glossary** below (promote Glossary to its own tab only on huge models)  |

## 2. Presentation Guardrails

- **Single-hue color scales**: apply a soft single-hue gradient (canvas to selection tint from `~/.agents/DESIGN.md`) across numeric spend columns so magnitudes scan at a glance without rainbow clutter.
- **Currency symbols over ISO headers**: format numeric cells (`$#,##0.00` or `€#,##0.00`) and chart axes with currency symbols. Write `Gross Cost` and `Net Cost` instead of `Gross Cost (USD)`.
- **Real charts over inline sparklines**: summarize key tables with one crisp native Column or Bar Chart per tab instead of cramped `SPARKLINE` cells.
- **Auditable provenance**: keep source lineage and reconciliation in the `Sources` tab rather than repeating a `Data Source` column on every raw line.
- **Lean 2 to 3 tab Sheets for feedback and trackers**: prefer a lean 2 to 3 tab Sheet (`Summary`, optional `Stats`, `Sources`) over a long Doc for multi-person feedback reviews, scorecards, and small operational trackers.
- **Clean dates and scannable tabs**: format date columns as `YYYY-MM-DD` (never raw ISO timestamps or serials), drop internal scoring or diagnostic columns (such as `Score Breakdown` or `Exclusion Reason`) from teammate-facing tabs, and never put merged prose "Key takeaways" blobs inside a sheet.

## 3. Sheet Anti-Patterns

| Reject                                          | Use instead                                                    | Why                                   |
| :---------------------------------------------- | :------------------------------------------------------------- | :------------------------------------ |
| Dense flat gray tables with zero color cues     | Primary bold headers + soft single-hue scale on numeric ranges | Makes magnitudes immediately readable |
| `SPARKLINE` trend column inside a crowded table | One clean native Column or Bar Chart below the table           | Real charts scan cleanly on 1 page    |
| `Data Source` repeated on every raw row         | Dedicated `Sources` tab with lineage and reconciliation checks | Keeps raw data clean and auditable    |
| `Monthly Spend (USD)` in headers                | `Monthly Spend` formatted as `$#,##0.00`                       | Removes visual clutter                |
| Clipped headers under filter dropdowns          | Generous column padding verified visually on the exported PDF  | Keeps every table header legible      |
