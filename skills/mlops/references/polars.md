---
name: polars
description: "Polars lazy tabular pipelines with handoffs to Pandera, scikit-learn, and DuckDB."
---

# Polars Dataframes

Default for new Python dataframe code.

[sql](../../sql/SKILL.md) owns SQL over files and exploration, and pandas stays where existing code or libraries require it.

## Workflow

### 1. Scan lazily and watch modern breaks

- Chain `pl.scan_parquet`, `pl.scan_csv`, or `.lazy()`, `.collect()` once at boundaries, and inspect pushdown via `.explain()`.
- Use `join_asof(..., strategy="backward")` for point-in-time joins, checking disk headroom because Polars spills past 80% RAM (64 GB default budget).
- Mind two breaks from the [Polars 2 upgrade guide](https://docs.pola.rs/releases/upgrade/2/): `how="horizontal"` raises on mismatched heights, so use `how="horizontal_extend"`.
- Rewind `io.BytesIO` manually before reads because it is no longer auto-rewound.

### 2. Enforce schemas at the edge

- Pass `schema` or `schema_overrides`, cast explicitly, and prefer `bin_intervals` or `bin_quantiles` over deprecated `cut` and `qcut`.
- With `pandera.polars`, use `Series[Annotated[pl.Datetime, "us", "UTC"]]` and explicit `is_finite()` because `nullable=False` admits `+/-inf`.
- Set `PANDERA_VALIDATION_DEPTH=SCHEMA_AND_DATA` (or `.collect()` first) because `Schema.validate(lf)` defaults to `SCHEMA_ONLY` on `pl.LazyFrame`.
- Note `class Config:` on `pa.DataFrameModel` fails strict `ty` (`incompatible-attribute-override`).
- On hot paths or strict-ty repos, a ~30-LOC pure-Polars schema plus `.select(...)` helper runs ~5x faster with ~7x lower RSS and zero `ty` friction.

```bash
uv add 'pandera[polars]'
```

### 3. Hand off zero-copy and stream cloud artifacts

- **scikit-learn**: Pass Polars directly, set `set_output(transform="polars")`, and pass `sparse_output=False` on `OneHotEncoder`.
- **LightGBM**: Encode `pl.Categorical` columns before fitting because Arrow dictionary columns can abort with `SIGABRT`.
- **DuckDB and pandas**: Query via `duckdb.sql("select ... from df").pl()` (requires `pyarrow`), calling `to_pandas()` only when required.
- **Cloud storage**: Prefer `obstore` over `fsspec` for zero-copy Arrow/Parquet I/O per [object storage](../../python/references/database-and-jobs.md), noting single-maintainer risk.

### 4. Test deterministically

- Assert small literal frames via `polars.testing.assert_frame_equal`.
- Sort explicitly or pass `maintain_order` (`maintain_order="left"` on joins) because the streaming engine does not preserve row order on `group_by`, joins, or `unpivot`.
