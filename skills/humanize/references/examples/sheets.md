---
name: sheets
description: "Multi-tab executive and operational Google Sheets presentation examples."
---

# Google Sheets Examples (`write/sheets`)

Calibrated presentation grammar for multi-tab executive and operational workbooks, leaving Sheets API mechanics (`addTable`, filter-safe widths, `RAW` vs `USER_ENTERED`, locale, and error checks) to [write/sheets](../../../write/references/sheets/GUIDE.md).

## 1. Four-tab executive-to-raw layout

| Tab            | Role                         | Key elements                                                                                                                                                                                                            |
| :------------- | :--------------------------- | :---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1. `Overview`  | 1-page executive snapshot    | Title + `DRAFT` badge while unverified, **3 KPI cards** (headline metric + short subtext hint), **1 to 2 focused tables** (Monthly Summary + Spend by Service), **1 native chart**                                      |
| 2. `Breakdown` | Project / category deep dive | Short summary table with single-hue color scale + semantic MoM pills (soft green, amber, red from `~/.agents/DESIGN.md`), cross-tab reconciliation check, and **1 native chart**                                        |
| 3. `Raw line`  | Actionable source rows       | Native Google Sheets Table (typed columns, built-in filters/sorting, alternating bands), live row-level net formulas, generous header widths so dropdowns never clip text, zero repeated `Data Source` column           |
| 4. `Sources`   | Human & agent lineage        | **Data Lineage & Proofs** table (scope, source type, exact command or URL, period, verification status, reconciled row/total checks) + compact **Glossary** below (promote Glossary to its own tab only on huge models) |

## 2. Presentation guardrails

### Formatting

- **Single-hue color scales**: apply a soft single-hue gradient (canvas to selection tint from `~/.agents/DESIGN.md`) across numeric spend columns so magnitudes scan cleanly without rainbow clutter.
- **Currency symbols over ISO headers**: format numeric cells (`$#,##0.00` or `€#,##0.00`) and chart axes with currency symbols, writing `Gross Cost` instead of `Gross Cost (USD)`.
- **Clean dates**: format date columns as `YYYY-MM-DD` rather than raw ISO timestamps or serials.

### Structure

- **Real charts over inline sparklines**: summarize key tables with one crisp native Column or Bar Chart per tab instead of cramped `SPARKLINE` cells.
- **Auditable provenance**: keep source lineage and reconciliation in the `Sources` tab rather than repeating a `Data Source` column on every raw line.
- **Lean 2 to 3 tab Sheets**: prefer `Summary`, optional `Stats`, and `Sources` over a long Doc for multi-person feedback reviews, scorecards, and small operational trackers.
- **No internal noise or prose blobs**: drop diagnostic columns (such as `Score Breakdown` or `Exclusion Reason`) from teammate-facing tabs, and never put merged "Key takeaways" prose blocks inside a sheet.

## 3. Sheet anti-patterns

| Reject                                  | Use instead                                                   | Why                              |
| :-------------------------------------- | :------------------------------------------------------------ | :------------------------------- |
| Flat gray numeric tables with zero cues | Primary bold headers + soft single-hue scale                  | Magnitudes scan at a glance      |
| Clipped headers under filter dropdowns  | Generous column padding verified visually on the exported PDF | Keeps every table header legible |
