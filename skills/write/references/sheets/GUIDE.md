---
name: sheets
description: "Create or update Google Sheets (and optional .xlsx export) via gws sheets and Drive upload."
---

# Write Google Sheets

Create and update Google Sheets via [gws](../../../gws/SKILL.md) (`gws sheets`) and `dot tool gws drive-upload`.

Follow [humanize](../../../humanize/SKILL.md) and customer brand or `~/.agents/DESIGN.md`, and use [recipes.md](recipes.md) for verified payloads and readback checks.

## Authoring Paths

- **Native Sheets API**: Create via `spreadsheets create`, move to `<FOLDER_ID>`, and write `RAW` data plus `USER_ENTERED` formulas.
- Apply native Tables and widths per [recipes.md](recipes.md).
- **CSV or `.xlsx` import**: Upload via `dot tool gws drive-upload` with `--target-mime application/vnd.google-apps.spreadsheet` (`--dry-run --json` first).
- **Template copy**: Copy via `gws drive files copy` with `parents: ["<FOLDER_ID>"]` (overrides source ACLs), then update ranges via `values.batchUpdate`.

## Workflow

### 1. Isolate scratch and verify auth

- Use `$SCRATCH` and the `modifiedTime` check from [write](../../SKILL.md#1-isolate-scratch-and-verify-live-drive-state).
- Verify `gws auth status` and target folder or `spreadsheetId`.

### 2. Write values safely

- Default to `valueInputOption: RAW` so untrusted text starting with `=`, `+`, `-`, or `@` never executes as a formula.
- Use `USER_ENTERED` only on explicit authored formulas, keep `values` rectangular, and quote spaced tab names (`'Cost Model'!A1:F20`).

### 3. Structure and format

- Apply `spreadsheets.batchUpdate` per [recipes.md](recipes.md), keeping a `[DRAFT] ` title prefix and visible `DRAFT` badge until verified.
- For simple operational trackers, keep 2 to 3 tabs (`Summary`, optional `Stats`, `Sources`) or one lean tab with owner-agreed columns.

### 4. Read back and verify

- Check formatted ranges with `spreadsheets.values.batchGet`, failing closed on formula error tokens ([recipes.md](recipes.md#3-fail-closed-error-token-check)).
- Inspect exported PDF pages for clipped headers or page splits, optionally export `.xlsx`, and reconcile models per [subagent](../../../subagent/SKILL.md).

### 5. Hand off

- Return `[<Title>](https://docs.google.com/spreadsheets/d/<ID>/edit)` and never widen Drive sharing without explicit approval.

## Executive-to-Raw Layout

| Tab            | Role                      | Key elements                                                                                                    |
| :------------- | :------------------------ | :-------------------------------------------------------------------------------------------------------------- |
| 1. `Overview`  | 1-page executive snapshot | Title + `DRAFT` badge while unverified, **3 KPI cards**, **1 to 2 tables**, **1 native chart**                  |
| 2. `Breakdown` | Category deep dive        | Single-hue color scale + semantic MoM pills (`~/.agents/DESIGN.md`), reconciliation check, **1 native chart**   |
| 3. `Raw line`  | Actionable source rows    | Native Table (filters/sorting, alternating bands), row-level net formulas, padded headers, no `Data Source` col |
| 4. `Sources`   | Human & agent lineage     | **Data Lineage & Proofs** table (scope, source, command/URL, period, status, reconciled totals) + **Glossary**  |

## Presentation Guardrails

- **Single-hue color scales**: Gradient numeric spend columns (`~/.agents/DESIGN.md` canvas to selection tint) without rainbow clutter.
- **Currency and dates**: Format cells and axes (`$#,##0.00`, `€#,##0.00`) over ISO headers (`Gross Cost`), and format dates as `YYYY-MM-DD`.
- **Real charts, clean tabs**: Use one native Column or Bar Chart per tab instead of `SPARKLINE` cells.
- Drop diagnostic noise (`Score Breakdown`, `Exclusion Reason`) and merged prose takeaway blocks.
- **Filter-safe headers**: Pad column widths beyond header text so dropdown arrows never clip labels.

## Gotchas

- **Formula injection**: Never pass external or untrusted text with `valueInputOption: USER_ENTERED`.
- **Locale-dependent formulas**: `USER_ENTERED` parses separators per `locale` (`en_US` uses `,` and `.`), so set `properties.locale` on create.
- **Native Table vs basic filter**: `addTable` includes built-in filtering and sorting, so skip `setBasicFilter` on the same range and keep `fontSize` as an integer.
- **No blind `append` retries**: `values.append` is non-idempotent, so write explicit A1 ranges via `values.batchUpdate`.
