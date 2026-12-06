---
name: analytics
description: "Design and audit KPI analyses and A/B experiments: power, SRM, bias, causality, uncertainty."
---

# Statistical, KPI & A/B Experiment Analytics

Classify every study first as **exploratory/descriptive**, **observational/causal**, or **randomized experiment** so methodology and claims match the evidence.

## Experiment Design, Power & Assignment

- **Size before launch (`scipy`/`statsmodels`)**: fix primary metric, randomization unit (user/account/cluster, never raw event rows; use cluster-robust SEs or cluster aggregation), MDE, `alpha`, power (`1-beta`), and horizon via `NormalIndPower`/`TTestIndPower`.
- **SRM, peeking & variance**: run `scipy.stats.chisquare` Sample Ratio Mismatch check (`p < 0.001` = bucketing/logging defect) and watch for novelty, carryover, and interference. Forbid unadjusted early peeking (use fixed horizons or sequential bounds), control multi-metric error via `scipy.stats.false_discovery_control` (BH-FDR) or Bonferroni FWER, and reduce variance with pre-experiment CUPED (`Y_adj = Y - theta * (X - mean(X))`) or post-stratification.

## Causal Rigor, Bias & Uncertainty

- **Causality & bias**: reserve causal verbs for experiments or explicit identification designs (DiD + parallel trends, IV, RD, matched controls). Stratify for Simpson's paradox/seasonality, avoid survivorship and denominator drift (log row attrition on every filter/`dropna`/join), and guard against right-censoring and base-rate neglect.
- **Distributions & guardrails**: pair means with median, IQR, and `p90`/`p99` on skewed metrics. Report effect sizes, CIs, and `n` (verify skewed/small-`n` t-tests with bootstrap or Mann-Whitney/permutation). Pair headline KPIs with production guardrail metrics and flag small-`n` slices.

## Reproducible Analytical Stack

- **Deterministic pipeline**: query snapshots with explicit UTC `[start, end)` bounds in [sql](../../sql/SKILL.md) (DuckDB) or [polars](polars.md), pin snapshot timestamps/digests, and execute analyses in reactive [marimo](marimo.md) notebooks without hidden cross-cell state or hardcoded magic constants.
- **Verify rendered numbers & charts**: confirm summary tables match live outputs and export clean visuals via [diagrams-as-code/charts](../../diagrams-as-code/references/charts.md).

## Documentation

- [SciPy stats](https://docs.scipy.org/doc/scipy/reference/stats.html) · [statsmodels power](https://www.statsmodels.org/stable/stats.html#power-and-sample-size-calculations) · Companions: [marimo](marimo.md), [polars](polars.md), [sql](../../sql/SKILL.md), [subagent](../../subagent/SKILL.md).
