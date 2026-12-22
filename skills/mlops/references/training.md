---
name: training
description: "Package typed ML jobs, validate Pandera schemas, prevent leakage, and train scikit-learn pipelines."
---

# Data and Model Training

Package typed ML jobs from the [Python foundation](../../python/references/foundation/references/bootstrap.md) using [settings.py](../templates/settings.py), [pipeline.py](../templates/pipeline.py), and [test_pipeline.py.template](../templates/test_pipeline.py.template).

Tabular defaults use [polars](polars.md) frames, Pandera schemas (or pure-Polars assertions on strict-ty repos), and a scikit-learn `Pipeline` baseline.

## Workflow

### 1. Install dependencies and validate config before side effects

- Load and deep-merge YAML layers via `YamlConfigSettingsSource` in [Pydantic Settings](../../python/references/pydantic.md), applying explicit CLI `key=value` overrides last.
- Validate strictly (`extra="forbid"`, `allow_inf_nan=False`, zero code evaluation) before starting tracking, allocating compute, or writing outputs.

```bash
uv add polars 'pandera[polars]' scikit-learn 'pydantic-settings[yaml]' pydantic
```

### 2. Separate tasks and keep data contracts strict

- Keep training, tuning, evaluation, inference, and promotion distinct, preserve warnings and non-zero exits, and never log `locals()`.
- Use `import pandera.pandas as pa` on pandas (`pandera[pandas]`) and see [polars](polars.md) for Polars finiteness and LightGBM categorical traps.
- Verify primary-key uniqueness, pre/post-join row counts, and `null` vs `NaN` semantics before fitting.

### 3. Split safely and beat a trivial baseline

- Keep entity groups disjoint across train and eval, using explicit timestamp cutoffs plus a time-duration embargo on panel series instead of `TimeSeriesSplit(gap=...)`.
- Keep dataset-wide fitted transforms inside a scikit-learn `Pipeline` and evaluate exclusively on holdout splits.
- Beat a deterministic heuristic or `DummyRegressor` and `DummyClassifier` first (`pipeline.py` emits `baseline_rmse`).

### 4. Tune, calibrate, serialize, and plot

- Layer `lightgbm` or `xgboost` with early stopping after the baseline, and tune with Optuna over grouped or time-series CV with zero fold leakage.
- Report sliced metrics and worst-group regressions, fit Platt or isotonic calibrators on a dedicated validation fold, and verify Brier score and ECE.
- Prefer weight-only serialization formats (`skops`, `safetensors`, ONNX) over `pickle` or `cloudpickle`.
- Render cohort sweeps with `altair` plus `vl-convert-python` and dense ROC, PR, calibration, or residual plots with `matplotlib` per [charts](../../diagrams-as-code/references/charts.md).

## Documentation

- [scikit-learn pitfalls](https://scikit-learn.org/stable/common_pitfalls.html)
- [LightGBM docs](https://lightgbm.readthedocs.io/)
- [Optuna docs](https://optuna.readthedocs.io/)
- [Pandera models](https://pandera.readthedocs.io/en/stable/dataframe_models.html)
- [Pydantic Settings YAML](https://docs.pydantic.dev/latest/concepts/pydantic_settings/#other-settings-source)
- [Altair](https://altair-viz.github.io/)
- [Matplotlib](https://matplotlib.org/stable/)
- [mlflow](mlflow.md)
- [testing](../../python/references/testing/GUIDE.md)
- [argparse](../../python/references/argparse/GUIDE.md)
- [mise](../../mise/SKILL.md)
- [mlops-coding-course](https://github.com/fmind/mlops-coding-course) (CC BY 4.0)
- [mlops-coding-skills](https://github.com/fmind/mlops-coding-skills) (MIT)
- [cookiecutter-mlops-package](https://github.com/fmind/cookiecutter-mlops-package) (MIT)
- [mlops-python-package](https://github.com/fmind/mlops-python-package) (MIT)
