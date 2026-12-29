---
name: quality-and-dbt
description: "Lint and format SQL with sqruff or sqlfluff and enforce dbt v2/Core contracts and slim CI tests."
---

# SQL Quality (`sqruff` / `sqlfluff`) & `dbt`

Pin `sqruff` per project (Rust-fast, zero deps) for raw ANSI, PostgreSQL, BigQuery, and DuckDB `.sql` files.

Use project-pinned `sqlfluff` for mature dbt and Jinja projects or when multi-maintainer governance matters (`sqruff` has high single-maintainer concentration).

```bash
mise use --pin aqua:quarylabs/sqruff
```

## `sqruff` (Default for Raw `.sql`)

- Configure a project `.sqruff` at repo root and wire lint and fix tasks into `mise.toml` (`check:sql`, `format:sql`).
- Use `FROM read_parquet('path.parquet')` in linted DuckDB `.sql` files because `FROM 'path.parquet'` trips `RF05`.
- Prefer `sqlfluff` for production dbt templating even though `sqruff` ships built-in `templater = jinja` and experimental `sqruff[dbt]`.

```bash
sqruff lint --format json <paths>
# auto-fix formatting and safe rules:
sqruff fix <paths>
```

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

## `sqlfluff` & `dbt` (Fusion & Core)

- **Apache-2.0 `dbt-oss` (default)**: Prefer `dbt-oss` for open-source static SQL analysis and a built-in DuckDB/ADBC adapter.
- **Commercial `dbt` Fusion (v2 Rust engine)**: Verify licensing before adopting Fusion in client deliverables because it is not Apache-2.0.
- **Python `dbt-core`**: Keep `dbt-core` plus warehouse adapters (`dbt-bigquery`, `dbt-postgres`, `dbt-duckdb`) in a dedicated project env.
- **SQL linting**: Use `dbt lint` on Fusion, `sqlfluff-templater-dbtoss` on `dbt-oss`, and `sqlfluff-templater-dbt` on `dbt-core` 1.x (collides with `dbt-oss`).
- **Contracts and slim CI**: Set `contracts` (`enforced: true`, `data_type`) plus `not_null`, `unique`, and `relationships` tests, passing `--state <prod-manifest-dir> --defer`.

```bash
uv run --locked sqlfluff lint
dbt build --warn-error
```

## Documentation

- [sqruff](https://github.com/quarylabs/sqruff)
- [SQLFluff docs](https://docs.sqlfluff.com/)
- [dbt contracts](https://docs.getdbt.com/docs/mesh/govern/model-contracts)
- [dbt slim CI](https://docs.getdbt.com/docs/deploy/continuous-integration)
