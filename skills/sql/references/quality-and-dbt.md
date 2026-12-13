---
name: quality-and-dbt
description: "Lint and format SQL with sqruff or sqlfluff and enforce dbt v2/Core contracts and slim CI tests."
---

# SQL Quality (`sqruff` / `sqlfluff`) & `dbt`

Pin `sqruff` per project (`mise use --pin aqua:quarylabs/sqruff`, Rust-fast, zero deps) for raw ANSI, PostgreSQL, BigQuery, and DuckDB `.sql` files. Use project-pinned `sqlfluff` (`>=4.5`) for mature dbt and Jinja projects or when multi-maintainer governance matters (`sqruff` currently has high single-maintainer concentration).

## `sqruff` (`0.44+`, Default for Raw `.sql`)

- Configure a project `.sqruff` at repo root and wire `sqruff lint <paths>` (`--format json` for structured CI diagnostics) and `sqruff fix <paths>` into `mise.toml` (`check:sql`, `format:sql`).
- In linted DuckDB `.sql` files, prefer `FROM read_parquet('path.parquet')` over `FROM 'path.parquet'` (which trips `RF05`).
- `sqruff` ships built-in `templater = jinja` and experimental `sqruff[dbt]`, though `sqlfluff` remains safer for production dbt templating.

```ini
[sqruff]
# Dialects: duckdb, postgres, bigquery, ansi
dialect = duckdb
rules = all
# Avoid RF04/RF06 catch-22 on keyword column names such as timestamp
exclude_rules = RF06

[sqruff:indentation]
indent_unit = space
tab_space_size = 4
```

## `sqlfluff` & `dbt` (v2 Fusion & Legacy Core)

- **Greenfield `dbt` v2 (Fusion Rust engine)**: Prefer `dbt` v2 (or Apache-2.0 `dbt-oss`, GA 2026-09-16) for new projects, since it ships fast static SQL analysis and a built-in DuckDB/ADBC adapter without a separate Python adapter install.
- **Legacy Python `dbt-core`**: Keep `dbt-core` plus warehouse adapters (`dbt-bigquery`, `dbt-postgres`, `dbt-duckdb`) in a dedicated project env for existing Python-adapter repos.
- **Jinja and dbt SQL linting**: Use native `dbt lint` on `dbt` v2 (Fusion), add `sqlfluff-templater-dbtoss` (or Jinja fallback) on Apache-2.0 `dbt-oss`, and reserve `sqlfluff-templater-dbt` for legacy `dbt-core` 1.x repos (it collides with `dbt-oss`), running `uv run --locked sqlfluff lint`.
- **Strict gates and data contracts**: Enforce `dbt build --warn-error` in CI, define model `contracts` (`enforced: true` plus `data_type`) and `not_null`, `unique`, and `relationships` tests on boundary models, and pass `--state <prod-manifest-dir> --defer` for slim PR builds.

## Documentation

- [sqruff](https://github.com/quarylabs/sqruff)
- [SQLFluff docs](https://docs.sqlfluff.com/)
- [dbt docs](https://docs.getdbt.com/)
- [dbt contracts](https://docs.getdbt.com/docs/mesh/govern/model-contracts)
- [dbt slim CI](https://docs.getdbt.com/docs/deploy/continuous-integration)
- Companion skills: [postgres](postgres.md), [gcloud/bigquery](../../gcloud/references/bigquery.md), [mlops/polars](../../mlops/references/polars.md).
