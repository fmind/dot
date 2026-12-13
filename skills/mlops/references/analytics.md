---
name: analytics
description: "Design and audit KPI analyses and A/B experiments: power, SRM, bias, causality, uncertainty."
---

# Statistical, KPI & A/B Experiment Analytics

Classify every study first as exploratory/descriptive, observational/causal, or randomized experiment so methodology and claims match the evidence.

## Experiment Design, Power & Assignment

- **Size before launch (`scipy` and `statsmodels`)**: Fix primary metric, randomization unit (user, account, or cluster, never raw event rows, using cluster-robust SEs or cluster aggregation), MDE, `alpha`, power (`1-beta`), and horizon via `NormalIndPower` or `TTestIndPower`.
- **SRM and experimental validity**: Run a `scipy.stats.chisquare` Sample Ratio Mismatch check (`p < 0.001` signals a bucketing or logging defect), watch for novelty, carryover, and interference, and forbid unadjusted early peeking (use fixed horizons or sequential bounds).
- **Multi-metric control and variance reduction**: Control multi-metric error via `scipy.stats.false_discovery_control` (BH-FDR) or Bonferroni FWER, and reduce variance with pre-experiment CUPED (`Y_adj = Y - theta * (X - mean(X))`) or post-stratification.

## Causal Rigor, Bias & Uncertainty

- **Causal claims**: Reserve causal verbs for experiments or explicit identification designs (DiD plus parallel trends, IV, RD, matched controls).
- **Bias and attrition guards**: Stratify for Simpson's paradox and seasonality, prevent survivorship and denominator drift by logging row attrition on every filter, `dropna`, and join, and guard against right-censoring and base-rate neglect.
- **Distributions and guardrails**: Pair means with median, IQR, and `p90`/`p99` on skewed metrics, report effect sizes, CIs, and `n` (verify skewed or small-`n` t-tests with bootstrap or Mann-Whitney/permutation), pair headline KPIs with production guardrail metrics, and flag small-`n` slices.

## Reproducible Analytical Stack

- **Deterministic pipeline**: Query snapshots with explicit UTC `[start, end)` bounds in [sql](../../sql/SKILL.md) (DuckDB) or [polars](polars.md), pin snapshot timestamps or digests, and run analyses in reactive [marimo](marimo.md) notebooks without hidden cross-cell state or magic constants.
- **Verify rendered numbers and charts**: Confirm summary tables match live outputs and export clean visuals via [diagrams-as-code/charts](../../diagrams-as-code/references/charts.md).

## Documentation

- [SciPy stats](https://docs.scipy.org/doc/scipy/reference/stats.html)
- [statsmodels power](https://www.statsmodels.org/stable/stats.html#power-and-sample-size-calculations)
- Companion skills: [marimo](marimo.md), [polars](polars.md), [sql](../../sql/SKILL.md), [subagent](../../subagent/SKILL.md).
