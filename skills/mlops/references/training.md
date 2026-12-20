---
name: training
description: "Pandera schema validation, leakage checks, and scikit-learn pipelines."
---

# Data and Model Training

Tabular defaults: [polars](polars.md) frames, Pandera schemas (or pure-Polars assertions on hot paths and strict-ty repos), and a scikit-learn `Pipeline` baseline ([pipeline.py](../templates/pipeline.py)). Keep any framework the project already chose.

## Standards

- **Use `pandera.pandas` on pandas and enforce finiteness**: Install `'pandera[pandas]'` and `import pandera.pandas as pa` (top-level `pandera` warns under strict filters). See [polars](polars.md) for Polars `is_finite()`, `PANDERA_VALIDATION_DEPTH`, and `OneHotEncoder` or `pl.Categorical` LightGBM traps.
- **Derive splits from the deployment question**: Keep entity groups disjoint across train and evaluation, and use explicit timestamp cutoffs with a time-duration embargo (`timestamp < train_end` vs `timestamp >= train_end + timedelta(...)`) on multi-entity panel series (avoid `TimeSeriesSplit(gap=...)` on panel data because it counts rows, not time, and leaks across entities).
- **Beat a trivial baseline first**: Benchmark every model against a deterministic heuristic or `DummyRegressor`/`DummyClassifier` (`pipeline.py` emits `baseline_rmse`).
- **Keep model serialization safe**: Load artifacts only from trusted registries, preferring weight-only formats (`skops`, `safetensors`, ONNX) over `pickle` or `cloudpickle`.
- **Tabular GBDT and HPO**: Beat the simple scikit-learn baseline first, then layer `lightgbm` or `xgboost` with early stopping on a clean validation fold. Run Optuna (`optuna`) over grouped, stratified, or time-series CV (`study_name=`, `MedianPruner`/`HyperbandPruner`, SQLite or Postgres storage) with zero fold leakage.
- **Reconcile grain and calibration**: Verify primary-key uniqueness, pre/post-join row counts, and `null` vs `NaN` semantics before fitting. Report sliced metrics and worst-group regressions, fit probability calibrators (Platt or isotonic) on a dedicated validation fold (never test), and verify Brier score and ECE.
- **Export deterministic evaluation plots**: Render cohort comparisons and sweeps with `altair` plus `vl-convert-python`, and dense ROC, PR, calibration, and residual plots with `matplotlib` ([diagrams-as-code/charts](../../diagrams-as-code/references/charts.md)).

## Documentation

- [scikit-learn pitfalls](https://scikit-learn.org/stable/common_pitfalls.html) ([releases](https://scikit-learn.org/stable/whats_new.html))
- [LightGBM docs](https://lightgbm.readthedocs.io/)
- [Optuna docs](https://optuna.readthedocs.io/)
- [Pandera models](https://pandera.readthedocs.io/en/stable/dataframe_models.html) ([releases](https://github.com/unionai-oss/pandera/releases))
- [Altair](https://altair-viz.github.io/)
- [Matplotlib](https://matplotlib.org/stable/)
- Companion skills: [mlflow](mlflow.md).
