---
name: bigquery
description: "Run FinOps-bounded BigQuery dry runs, parameterized SQL, partition pruning, and Polars Storage Read exports."
---

# BigQuery (`bq` & Python Storage Read)

Query and inspect BigQuery datasets safely with hard byte caps, partition pruning, and parameterized SQL.

[gcloud](../SKILL.md) owns auth and project identity, while [sql](../../sql/SKILL.md) owns local Parquet, SQLite, and Postgres analysis.

## Workflow (`bq` FinOps Dry-Run & Hard Caps)

### 1. Always dry-run before querying

- Check `totalBytesProcessed` before spending slot or byte quota because `LIMIT` does not reduce bytes scanned without clustering, partitioning, or replacing `SELECT *`.

```bash
bq query --project_id=<project-id> --use_legacy_sql=false --dry_run --format=prettyjson \
  --parameter='since:DATE:<YYYY-MM-DD>' \
  'SELECT event_date, count(*) AS n FROM `<project>.<dataset>.<table_id>` WHERE event_date >= @since GROUP BY 1'
```

### 2. Enforce hard billing caps and parameterized queries

- Never interpolate untrusted strings into SQL.
- Pass typed `--parameter`, pin `--maximum_bytes_billed`, and request `--format=prettyjson` or `--format=csv`.

```bash
bq query --project_id=<project-id> --use_legacy_sql=false --nouse_cache \
  --maximum_bytes_billed=1073741824 --format=prettyjson \
  --parameter='since:DATE:<YYYY-MM-DD>' \
  'SELECT id, status FROM `<project>.<dataset>.events` WHERE event_date >= @since LIMIT 100'
```

### 3. Check partition and cluster pruning

- Inspect `timePartitioning` and `clustering` fields before scanning, and avoid `SELECT *` on columnar storage.
- Filter on raw partition columns directly because wrapping columns in `DATE(...)` disables partition pruning unless matching a partitioned expression.

```bash
bq show --format=prettyjson <project>:<dataset>.<table>
```

```sql
-- GCP Billing Export net spend by service (dry-run first, prune by _PARTITIONDATE):
SELECT service.description AS service,
  ROUND(SUM(cost) + SUM(IFNULL((SELECT SUM(c.amount) FROM UNNEST(credits) AS c), 0)), 2) AS net_cost
FROM `<project>.<billing_dataset>.gcp_billing_export_resource_v1_<account_id>`
WHERE _PARTITIONDATE >= @since
GROUP BY 1 ORDER BY net_cost DESC LIMIT 20
```

```sql
-- Google Trends public dataset for content and demand research (dry-run first, prune by refresh_date):
SELECT term, rank, refresh_date
FROM `bigquery-public-data.google_trends.international_top_terms`
WHERE refresh_date >= @since AND country_code = 'FR'
ORDER BY refresh_date DESC, rank ASC LIMIT 25
```

## Python, Polars & Gotchas

### Python and Polars Storage Read

- Install `google-cloud-bigquery` plus `google-cloud-bigquery-storage` for bulk analytics exports.
- Set `dry_run = True` first for unverified scans, enforce `maximum_bytes_billed`, and export Arrow batches into [polars](../../mlops/references/polars.md) or scan via `polars-bigquery` (`scan_table`).

```python
params = [bigquery.ScalarQueryParameter("since", "DATE", "<YYYY-MM-DD>")]
dry_cfg = bigquery.QueryJobConfig(dry_run=True, use_query_cache=False, query_parameters=params)
dry_job = client.query(sql, job_config=dry_cfg)
# Inspect dry_job.total_bytes_processed before executing:
run_cfg = bigquery.QueryJobConfig(
    dry_run=False,
    maximum_bytes_billed=1_073_741_824,
    query_parameters=params,
)
df = pl.from_arrow(client.query(sql, job_config=run_cfg).to_arrow())
```

### IAM gotchas

- **Linked datasets inherit `projectReaders`**: `google_logging_linked_dataset` (`type = "LINKED"`) carries `specialGroup: projectReaders` and rejects dataset-level IAM with HTTP 400.
- **Project-level viewers apply**: Project `roles/bigquery.dataViewer` or `roles/viewer` grants reads regardless of `roles/logging.viewAccessor`.

## Documentation

- [BigQuery dry runs](https://docs.cloud.google.com/bigquery/docs/running-queries)
- [Parameterized queries](https://docs.cloud.google.com/bigquery/docs/parameterized-queries)
- [Storage Read API](https://docs.cloud.google.com/bigquery/docs/reference/storage)
