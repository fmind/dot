---
name: polars
description: "Polars lazy tabular pipelines with handoffs to Pandera, scikit-learn, and DuckDB."
---

# Polars Dataframes

Default for new Python dataframe code.

[sql](../../sql/SKILL.md) owns SQL over files and exploration, and pandas stays where existing code or libraries require it.

## Workflow

### 1. Scan lazily and collect once

- Chain `pl.scan_parquet`, `pl.scan_csv`, or `.lazy()` operations and `.collect()` at boundaries, checking pushdown with `.explain()`.
- Use `join_asof(..., strategy="backward")` for leakage-free point-in-time joins, checking disk headroom because Polars 2.x spills past 80% RAM (64 GB default budget).
- Watch two 2.x breaks: `pl.concat(..., how="horizontal")` raises on mismatched heights (use `how="horizontal_extend"`), and `io.BytesIO` is no longer auto-rewound.

### 2. Enforce schemas at the edge

- Pass `schema` or `schema_overrides`, cast explicitly, and prefer `bin_intervals` or `bin_quantiles` over deprecated `cut` and `qcut`.
- With `pandera.polars`, use `Series[Annotated[pl.Datetime, "us", "UTC"]]` and explicit `is_finite()` because `nullable=False` admits `+/-inf`.
- Set `PANDERA_VALIDATION_DEPTH=SCHEMA_AND_DATA` (or `.collect()` first) because `Schema.validate(lf)` defaults to `SCHEMA_ONLY` on `pl.LazyFrame`.
- Note `class Config:` on `pa.DataFrameModel` fails strict `ty` (`incompatible-attribute-override`).
- On hot paths or strict-ty repos, a ~30-LOC pure-Polars schema plus `.select(...)` helper runs ~5x faster with ~7x lower RSS delta and zero `ty` friction.

```bash
uv add 'pandera[polars]'
```

### 3. Hand off zero-copy and stream cloud artifacts

- **scikit-learn**: Pass Polars directly, set `set_output(transform="polars")`, and pass `sparse_output=False` on `OneHotEncoder`.
- **LightGBM**: Encode `pl.Categorical` columns before fitting because Arrow dictionary columns can abort with `SIGABRT`.
- **DuckDB and pandas**: Query frames via `duckdb.sql("select ... from df").pl()` (requires `pyarrow`), calling `to_pandas()` only when required.
- **Cloud storage**: Prefer `obstore` over `fsspec` for zero-copy Arrow and Parquet I/O per [object storage](../../python/references/jobs-and-storage.md), noting its single-maintainer bus-factor risk.

### 4. Test deterministically

- Assert small literal frames via `polars.testing.assert_frame_equal`.
- Sort explicitly or pass `maintain_order` (`maintain_order="left"` on joins) because Polars 2.x's streaming engine does not preserve row order on `group_by`, joins, or `unpivot`.

## Documentation

- [Polars user guide](https://docs.pola.rs/user-guide/)
- [Polars lazy API](https://docs.pola.rs/user-guide/lazy/)
- [Polars releases](https://github.com/pola-rs/polars/releases)
- [Polars 2 upgrade guide](https://docs.pola.rs/releases/upgrade/2/)
- [Pandera Polars](https://pandera.readthedocs.io/en/stable/polars.html)
