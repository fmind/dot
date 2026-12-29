---
name: training
description: "Package typed ML jobs, validate Pandera schemas, prevent leakage, and train scikit-learn pipelines."
---

# Data and Model Training

Package typed ML jobs from [python/foundation](../../../python/references/foundation/GUIDE.md) using [settings.py](templates/settings.py), [pipeline.py](templates/pipeline.py), and [test_pipeline.py.template](templates/test_pipeline.py.template).

Default tabular jobs to [polars](../polars.md) and a scikit-learn `Pipeline` baseline.

## Workflow

### 1. Validate config before side effects

- Deep-merge YAML layers via `YamlConfigSettingsSource` in [Pydantic Settings](../../../python/references/pydantic.md), applying CLI `key=value` overrides last.
- Enforce `extra="forbid"` and `allow_inf_nan=False` before allocating compute, starting tracking, or writing outputs.

```bash
uv add polars 'pandera[polars]' scikit-learn 'pydantic-settings[yaml]' skops
```

### 2. Separate tasks and validate data contracts

- Keep training, tuning, eval, inference, and promotion distinct, preserve warnings and non-zero exits, and never log `locals()`.
- Use `import pandera.pandas as pa` on pandas (`pandera[pandas]`), and see [polars](../polars.md) for finiteness and LightGBM traps.
- Verify primary-key uniqueness, pre/post-join row counts, and `null` vs `NaN` semantics before fitting.

### 3. Prevent leakage and beat a trivial baseline

- Use explicit timestamp cutoffs plus a time-duration embargo on panel series because `TimeSeriesSplit(gap=...)` counts rows, not time.
- Keep entity groups disjoint across splits and fitted transforms inside a scikit-learn `Pipeline`, evaluating on holdout slices against `baseline_rmse`.

### 4. Tune, serialize, and plot

- Report sliced metrics and worst-group regressions, calibrating on a dedicated validation fold (verify Brier score and ECE) and tuning without fold leakage.
- Prefer weight-only formats (`skops`, `safetensors`, ONNX) over `pickle` or `cloudpickle`, and plot via [charts](../../../diagrams-as-code/references/charts.md).
