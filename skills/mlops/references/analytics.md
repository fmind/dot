---
name: analytics
description: "Audit KPI analyses and A/B studies: evidence scope, UTC snapshot bounds, row attrition, and reproducible stack."
---

# KPI & A/B Study Hygiene

Classify every study as descriptive, observational, or randomized before picking methods so causal claims match the evidence.

## Study hygiene

- **Snapshot bounds**: Query immutable snapshots with explicit UTC `[start, end)` bounds in [sql](../../sql/SKILL.md) (DuckDB) or [polars](polars.md), pinning timestamps or digests.
- **Row attrition**: Log row counts on every filter, `dropna`, and join to catch survivorship bias and denominator drift.
- **Production checks**: Pair headline KPIs with guardrail metrics and flag small-`n` slices explicitly.
- **Reproducible delivery**: Run analyses in reactive [marimo](marimo.md) notebooks without hidden state, verify tables against live outputs, and plot via [charts](../../diagrams-as-code/references/charts.md).
