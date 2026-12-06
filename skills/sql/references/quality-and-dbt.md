---
name: quality-and-dbt
description: "Lint and format SQL with sqruff or sqlfluff and enforce dbt v2/Core contracts and slim CI tests."
---

# SQL Quality (`sqruff` / `sqlfluff`) & `dbt`

Pin `sqruff` per project (`mise use --pin aqua:quarylabs/sqruff`, Rust-fast, zero deps) for raw ANSI, PostgreSQL, BigQuery, and DuckDB `.sql` files. Use project-pinned `sqlfluff` (`>=4.5`) for mature dbt/Jinja projects or when multi-maintainer governance matters (`sqruff` currently has high single-maintainer concentration).

## `sqruff` (`0.44+`, Default for Raw `.sql`)

Configure a project `.sqruff` at repo root and gate in `mise.toml` (`check:sql`, `format:sql`):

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

Run `sqruff lint <paths>` (pass `--format json` for structured CI diagnostics) and `sqruff fix <paths>` safely over raw queries, migrations, and SQL files. In linted DuckDB `.sql` files, prefer `FROM read_parquet('path.parquet')` over `FROM 'path.parquet'` (which trips `RF05`). `sqruff` also ships built-in `templater = jinja` and experimental `sqruff[dbt]`, though `sqlfluff` remains the safer choice for production dbt templating.

## `sqlfluff` & `dbt` (v2 Fusion & Legacy Core)

- **Greenfield `dbt` v2 (Fusion Rust engine)**: prefer `dbt` v2 (or Apache-2.0 `dbt-oss`, GA 2026-09-16) for new projects. It ships fast static SQL analysis and a built-in DuckDB/ADBC adapter without a separate Python adapter install.
- **Legacy Python `dbt-core` (`>=1.12.7`)**: keep `dbt-core` plus warehouse adapters (`dbt-bigquery`, `dbt-postgres`, `dbt-duckdb`) in a dedicated project env for existing Python-adapter repos.
- **Jinja/dbt SQL linting (`sqlfluff`)**: add project-scoped `sqlfluff` (`sqlfluff-templater-dbt` for `dbt`) via `uv add --dev`, pin exact `.sqlfluff` dialect/templater config, and run `uv run --locked sqlfluff lint`.
- **Strict gates & data contracts**: enforce `--warn-error` in CI (`dbt build --warn-error`), define model `contracts` (`enforced: true` + column `data_type`) alongside `not_null`, `unique`, and `relationships` schema tests on boundary models, and pass `--state <prod-manifest-dir> --defer` for slim PR builds so unchanged upstream models are not re-materialized.

## Documentation

- [sqruff docs](https://quarylabs.github.io/sqruff/) · [SQLFluff docs](https://docs.sqlfluff.com/) · [dbt docs](https://docs.getdbt.com/) · [dbt contracts](https://docs.getdbt.com/docs/mesh/govern/model-contracts) · [dbt slim CI](https://docs.getdbt.com/docs/deploy/continuous-integration) · Companions: [postgres](postgres.md), [gcloud/bigquery](../../gcloud/references/bigquery.md), [mlops/polars](../../mlops/references/polars.md).
