---
name: quality-and-dbt
description: "Lint and format SQL with sqruff or sqlfluff and enforce dbt v2/Core contracts and slim CI tests."
---

# SQL Quality (`sqruff` / `sqlfluff`) & `dbt`

Pin `sqruff` per project for raw ANSI, PostgreSQL, BigQuery, and DuckDB `.sql` files.

Use project-pinned `sqlfluff` for mature dbt and Jinja repos or when multi-maintainer governance matters (`sqruff` is single-maintainer heavy).

```bash
mise use --pin aqua:quarylabs/sqruff
```

## `sqruff` (Default for Raw `.sql`)

- Configure `.sqruff` at repo root and wire `check:sql` and `format:sql` into `mise.toml`.
- Use `FROM read_parquet('path.parquet')` in linted DuckDB `.sql` files because `FROM 'path.parquet'` trips `RF05`.
- Prefer `sqlfluff` for production dbt templating even though `sqruff` ships built-in `templater = jinja` and experimental `sqruff[dbt]`.

```bash
sqruff lint --format json <paths>
sqruff fix <paths>
```

```ini
[sqruff]
dialect = duckdb
rules = all
# Avoid RF04/RF06 catch-22 on keyword column names such as timestamp
exclude_rules = RF06

[sqruff:indentation]
indent_unit = space
tab_space_size = 4
```

## `sqlfluff` & `dbt` (Fusion & Core)

- **Apache-2.0 `dbt-oss` (default)**: Prefer `dbt-oss` for open-source static SQL analysis and its built-in DuckDB/ADBC adapter.
- **Commercial `dbt` Fusion**: Verify licensing before adopting Fusion in client deliverables because it is not Apache-2.0.
- **Python `dbt-core`**: Isolate `dbt-core` plus warehouse adapters (`dbt-bigquery`, `dbt-postgres`, `dbt-duckdb`) in a dedicated project env.
- **Templater collision**: Use `dbt lint` on Fusion, `sqlfluff-templater-dbtoss` on `dbt-oss`, and `sqlfluff-templater-dbt` on `dbt-core`, which collides with `dbt-oss`.
- **Contracts and slim CI**: Set `contracts` (`enforced: true`, `data_type`) plus `not_null`, `unique`, and `relationships` tests.
- Pass `--state <prod-manifest-dir> --defer` on slim CI runs.

```bash
uv run --locked sqlfluff lint
dbt build --warn-error
```
