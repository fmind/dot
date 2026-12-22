---
name: analytics
description: "Design and audit KPI analyses and A/B experiments: power, SRM, bias, causality, uncertainty."
---

# Statistical, KPI & A/B Experiment Analytics

Classify every study first as exploratory/descriptive, observational/causal, or randomized experiment so methodology and claims match the evidence.

## Experiment Design, Power & Assignment

### Sizing and unit of randomization

- Fix primary metric, MDE, `alpha`, power (`1-beta`), and horizon via `NormalIndPower` or `TTestIndPower` before launch.
- Randomize at user, account, or cluster grain (never raw event rows) and apply cluster-robust SEs or cluster aggregation.

### Validity and variance reduction

- Run a `scipy.stats.chisquare` Sample Ratio Mismatch check because `p < 0.001` signals a bucketing or logging defect.
- Watch for novelty, carryover, and interference, and forbid unadjusted early peeking in favor of fixed horizons or sequential bounds.
- Control multi-metric error with `scipy.stats.false_discovery_control` (BH-FDR) or Bonferroni FWER.
- Reduce variance with pre-experiment CUPED (`Y_adj = Y - theta * (X - mean(X))`) or post-stratification.

## Causal Rigor, Bias & Uncertainty

### Causal claims and bias guards

- Reserve causal verbs for randomized experiments or explicit identification designs (DiD with parallel trends, IV, RD, or matched controls).
- Stratify for Simpson's paradox and seasonality, and guard against right-censoring and base-rate neglect.
- Log row attrition on every filter, `dropna`, and join to catch survivorship bias and denominator drift.

### Distributions and guardrails

- Pair means with median, IQR, and `p90` or `p99` on skewed metrics.
- Report effect sizes, confidence intervals, and `n`, checking skewed or small-`n` t-tests with bootstrap, Mann-Whitney, or permutation tests.
- Pair headline KPIs with production guardrail metrics and flag small-`n` slices explicitly.

## Reproducible Analytical Stack

### Snapshots and verification

- Query snapshots with explicit UTC `[start, end)` bounds in [sql](../../sql/SKILL.md) (DuckDB) or [polars](polars.md), pinning timestamps or digests.
- Run analyses in reactive [marimo](marimo.md) notebooks with no hidden cross-cell state or magic constants.
- Confirm summary tables match live outputs and export clean visuals via [diagrams-as-code/charts](../../diagrams-as-code/references/charts.md).

## Documentation

- [SciPy stats](https://docs.scipy.org/doc/scipy/reference/stats.html)
- [statsmodels power](https://www.statsmodels.org/stable/stats.html#power-and-sample-size-calculations)
- [marimo](marimo.md)
- [polars](polars.md)
- [sql](../../sql/SKILL.md)
- [subagent](../../subagent/SKILL.md)
