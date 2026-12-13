---
name: polars
description: "Polars lazy tabular pipelines with handoffs to Pandera, scikit-learn, and DuckDB."
---

# Polars Dataframes

Default for new Python dataframe code. [sql](../../sql/SKILL.md) owns SQL over files and exploration, and pandas stays where existing code or libraries require it (do not migrate working pandas without measured need).

## Workflow

### 1. Scan lazily and collect once (`2.2+`)

- Chain `pl.scan_parquet`, `pl.scan_csv`, or `.lazy()` (`filter`, `select`, `with_columns`, `group_by`, `join`) and `.collect()` at boundaries, checking pushdown with `.explain()`.
- Use `join_asof(..., strategy="backward")` for leakage-free point-in-time feature joins, and verify disk headroom first because Polars 2.x spills past 80% available RAM (64 GB default disk budget, including out-of-core joins in `2.2+`).
- Watch two 2.x breaks: `pl.concat(..., how="horizontal")` raises on mismatched heights (use `how="horizontal_extend"`), and `io.BytesIO` is no longer auto-rewound.

### 2. Enforce schemas at the edge

- Pass `schema` or `schema_overrides`, cast explicitly, and prefer `bin_intervals` or `bin_quantiles` over deprecated `cut` and `qcut`.
- Validate with `pandera.polars` (`UV_MALWARE_CHECK=1 uv add --preview-features malware-check 'pandera[polars]'`) using `pandera.typing.polars.Series`, `Series[Annotated[pl.Datetime, "us", "UTC"]]`, and explicit `is_finite()` since `nullable=False` admits `+/-inf`.
- Watch Pandera traps: `Schema.validate(lf)` on a `pl.LazyFrame` defaults to `SCHEMA_ONLY` unless `PANDERA_VALIDATION_DEPTH=SCHEMA_AND_DATA` is set (or `.collect()` first), and `class Config:` on `pa.DataFrameModel` fails strict ty (`incompatible-attribute-override`). On hot paths or strict-ty repos where `+10` deps matter, a ~30-LOC pure-Polars schema plus `.select(...)` helper runs ~5x faster with ~7x lower RSS delta and zero ty friction.

### 3. Hand off zero-copy and stream cloud artifacts

- Pass Polars directly to scikit-learn (`set_output(transform="polars")` keeps Polars outputs, and `OneHotEncoder` needs `sparse_output=False`), encode `pl.Categorical` columns before `lightgbm` (`4.7.0` aborts with `SIGABRT` on Arrow dictionary columns), query frames directly from DuckDB (`duckdb.sql("select ... from df").pl()`, needs `pyarrow`), and call `to_pandas()` only when required.
- Prefer `obstore` over `fsspec` for zero-copy Arrow and Parquet I/O across GCS, S3, and R2 ([object storage](../../python/references/database-and-jobs.md#object-storage-io)), falling back to cloud SDKs or `fsspec` when strict multi-maintainer governance is required.

### 4. Test deterministically

- Assert small literal frames via `polars.testing.assert_frame_equal`.
- Because Polars 2.0's default streaming engine does not preserve row order on `group_by`, joins, or `unpivot`, sort explicitly or set `maintain_order` (`maintain_order="left"` on joins).

## Documentation

- [Polars user guide](https://docs.pola.rs/user-guide/)
- [Polars lazy API](https://docs.pola.rs/user-guide/lazy/)
- [Polars releases](https://github.com/pola-rs/polars/releases) ([2.0.0 notes](https://github.com/pola-rs/polars/releases/tag/py-2.0.0), [Polars 2 upgrade](https://docs.pola.rs/releases/upgrade/2/))
- [Pandera Polars](https://pandera.readthedocs.io/en/stable/polars.html)
