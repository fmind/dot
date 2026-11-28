---
name: polars
description: "Polars lazy tabular pipelines; hand off to Pandera, scikit-learn, DuckDB."
---

# Polars Dataframes

Default for new Python dataframe code; [sql](../../sql/SKILL.md) owns SQL over files/exploration, and pandas stays where existing code or libraries require it (do not migrate working pandas without measured need).

## Workflow

1. **Scan lazily, collect once (`2.2+`)**: chain `pl.scan_parquet` / `pl.scan_csv` / `.lazy()` (`filter`, `select`, `with_columns`, `group_by`, `join`, or `join_asof(..., strategy="backward")` for leakage-free point-in-time feature joins) and `.collect()` at boundaries; check pushdown with `.explain()`. Polars 2.x spills to disk past 80% available RAM (64 GB default disk budget, including out-of-core joins in `2.2+`), so verify disk headroom first. Note two 2.x breaks: `pl.concat(..., how="horizontal")` raises on mismatched heights (use `how="horizontal_extend"`), and `io.BytesIO` is no longer auto-rewound.
1. **Enforce schemas at the edge**: pass `schema` / `schema_overrides`, cast explicitly, and validate with `pandera.polars` (`UV_MALWARE_CHECK=1 uv add --preview-features malware-check 'pandera[polars]>=0.36.0'`, using `pandera.typing.polars.Series` for `ty`, `Series[Annotated[pl.Datetime, "us", "UTC"]]` for UTC timestamps, and explicit `is_finite()` checks because `nullable=False` rejects `NaN` but admits `+/-inf`). Watch two Pandera traps: `Schema.validate(lf)` on a `pl.LazyFrame` defaults to `SCHEMA_ONLY` and silently skips value checks unless `PANDERA_VALIDATION_DEPTH=SCHEMA_AND_DATA` is set (or `.collect()` first), and `class Config:` on `pa.DataFrameModel` fails strict `ty` (`incompatible-attribute-override`). On hot paths or strict-`ty` repos where `+10` deps matter, a ~30-LOC pure-Polars schema + `.select(...)` assertion helper runs ~5x faster with ~7x lower RSS delta and zero `ty` friction. Prefer `bin_intervals` / `bin_quantiles` (left-closed unless `right_closed=True`) over deprecated `cut` / `qcut`.
1. **Pass frames zero-copy**: scikit-learn accepts Polars (`set_output(transform="polars")` preserves Polars outputs; pass `sparse_output=False` to `OneHotEncoder`, since Polars output rejects sparse matrices). Encode `pl.Categorical` columns before `lightgbm` (`4.7.0` aborts with `SIGABRT` on Arrow dictionary columns). DuckDB queries in-scope frames directly (`duckdb.sql("select ... from df").pl()`, needs `pyarrow`). Call `to_pandas()` only when required.
1. **Test deterministically**: assert small literal frames via `polars.testing.assert_frame_equal`. Polars 2.0's default streaming engine does not preserve row order on `group_by`, joins, or `unpivot`, so sort explicitly or set `maintain_order` (`maintain_order="left"` on joins).
1. **Stream cloud artifacts via `obstore`**: prefer `obstore>=0.12.1` over `fsspec` for zero-copy Arrow and Parquet I/O across GCS, S3, and R2 ([object storage](../../python/references/database-and-jobs.md#object-storage-io)). Note its single-maintainer concentration (fall back to cloud SDKs or `fsspec` when strict multi-maintainer governance is required).

## Documentation

- [Polars user guide](https://docs.pola.rs/user-guide/) · [lazy API](https://docs.pola.rs/user-guide/lazy/) · [Pandera Polars](https://pandera.readthedocs.io/en/stable/polars.html)
- Releases: [Polars](https://github.com/pola-rs/polars/releases) · [2.0.0 notes](https://github.com/pola-rs/polars/releases/tag/py-2.0.0) · [Polars 2 upgrade](https://docs.pola.rs/releases/upgrade/2/)
