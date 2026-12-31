---
name: polars
description: "Build Polars lazy tabular pipelines with handoffs to Pandera, scikit-learn, and DuckDB."
---

# Polars Dataframes

Default for new Python dataframe code.

[sql](../../sql/SKILL.md) owns SQL over files and exploration, and pandas stays where existing code or libraries require it.

## Workflow

### 1. Scan lazily and handle streams cleanly

- Chain `pl.scan_parquet`, `pl.scan_csv`, or `.lazy()`, `.collect()` once at boundaries, and inspect pushdown via `.explain()`.
- Use `join_asof(..., strategy="backward")` for point-in-time joins, checking disk headroom before large streaming or spilling joins.
- Use `how="horizontal_extend"` when horizontally concatenating mismatched heights, and rewind `io.BytesIO` manually before reads.

### 2. Enforce schemas at the edge

- Pass `schema` or `schema_overrides`, cast explicitly, and prefer `bin_intervals` or `bin_quantiles` over deprecated `cut` and `qcut`.
- With `pandera.polars`, use `Series[Annotated[pl.Datetime, "us", "UTC"]]` and explicit `is_finite()` because `nullable=False` admits `+/-inf`.
- Set `PANDERA_VALIDATION_DEPTH=SCHEMA_AND_DATA` (or `.collect()` first) because `Schema.validate(lf)` defaults to `SCHEMA_ONLY` on `pl.LazyFrame`.
- On hot paths or where Pandera clashes with strict type checking, prefer a small pure-Polars `.select(...)` validator.

```bash
uv add 'pandera[polars]'
```

### 3. Hand off zero-copy and stream cloud artifacts

- **scikit-learn**: Pass Polars directly, set `set_output(transform="polars")`, and pass `sparse_output=False` on `OneHotEncoder`.
- **LightGBM**: Encode `pl.Categorical` columns before fitting because Arrow dictionary columns can abort with `SIGABRT`.
- **DuckDB and pandas**: Query via `duckdb.sql("select ... from df").pl()` (requires `pyarrow`), calling `to_pandas()` only when required.
- **Cloud storage**: Prefer `obstore` over `fsspec` for zero-copy Arrow/Parquet I/O per [object storage](../../python/references/database-and-jobs.md).

### 4. Test deterministically

- Assert small literal frames via `polars.testing.assert_frame_equal`.
- Sort explicitly or pass `maintain_order` (`maintain_order="left"` on joins) because the streaming engine does not preserve row order on `group_by`, joins, or `unpivot`.
