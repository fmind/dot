---
name: bigquery
description: "Run FinOps-bounded BigQuery dry runs, parameterized SQL, partition pruning, and Polars Storage Read exports."
---

# BigQuery (`bq` & Python Storage Read)

Query and inspect BigQuery datasets safely with hard byte caps, partition pruning, and parameterized SQL. [gcloud](../SKILL.md) owns auth and project identity, while [sql](../../sql/SKILL.md) owns local Parquet, SQLite, and Postgres analysis.

## Workflow (`bq` FinOps Dry-Run & Hard Caps)

### 1. Always dry-run before querying

- Check `totalBytesProcessed` before spending slot or byte quota, since `LIMIT` does not reduce bytes scanned without clustering, partitioning, or replacing `SELECT *`.

```bash
bq query --project_id=<project-id> --use_legacy_sql=false --dry_run --format=prettyjson \
  --parameter='since:DATE:2026-11-01' \
  'SELECT event_date, count(*) AS n FROM `<project>.<dataset>.<table_id>` WHERE event_date >= @since GROUP BY 1'
```

### 2. Enforce hard billing caps and parameterized queries

- Never interpolate untrusted strings into SQL. Pass typed `--parameter`, pin `--maximum_bytes_billed`, and request `--format=prettyjson` or `--format=csv`.

```bash
bq query --project_id=<project-id> --use_legacy_sql=false --nouse_cache \
  --maximum_bytes_billed=1073741824 --format=prettyjson \
  --parameter='since:DATE:2026-11-01' \
  'SELECT id, status FROM `<project>.<dataset>.events` WHERE event_date >= @since LIMIT 100'
```

### 3. Check partition and cluster pruning

- Run `bq show --format=prettyjson <project>:<dataset>.<table>` for `timePartitioning` and `clustering` fields before scanning, and avoid `SELECT *` on columnar storage.
- Filter on raw partition columns directly, since wrapping columns in `DATE(...)` or functions disables partition pruning unless matching a partitioned expression.

```sql
-- GCP Billing Export net spend by service (dry-run first; prune by _PARTITIONDATE):
SELECT service.description AS service,
  ROUND(SUM(cost) + SUM(IFNULL((SELECT SUM(c.amount) FROM UNNEST(credits) AS c), 0)), 2) AS net_cost
FROM `<project>.<billing_dataset>.gcp_billing_export_resource_v1_<account_id>`
WHERE _PARTITIONDATE >= @since
GROUP BY 1 ORDER BY net_cost DESC LIMIT 20
```

## Python, Polars & Gotchas

- **Parameterized client and Storage Read API**: Install `'google-cloud-bigquery'` (plus `google-cloud-bigquery-storage` for bulk analytics), configure `QueryJobConfig(maximum_bytes_billed=..., query_parameters=[ScalarQueryParameter(...)])`, pass `job_config.dry_run = True` first for unverified scans, and export large Arrow batches directly into `pl.from_arrow(...)` ([polars](../../mlops/references/polars.md)) or scan directly via `polars-bigquery` (`scan_table`).
- **Linked datasets (`type = "LINKED"`) inherit `projectReaders`**: `google_logging_linked_dataset` carries `specialGroup: projectReaders` and rejects dataset-level IAM (`HTTP 400`), so project `roles/bigquery.dataViewer` or `roles/viewer` grants reads regardless of `roles/logging.viewAccessor`.
- **Verify scan bounds**: Confirm partition and cluster pruning plus `--maximum_bytes_billed` or dry-run byte estimates before executing large queries.

## Documentation

- [BigQuery dry runs](https://docs.cloud.google.com/bigquery/docs/running-queries)
- [Parameterized queries](https://docs.cloud.google.com/bigquery/docs/parameterized-queries)
- [Storage Read API](https://docs.cloud.google.com/bigquery/docs/reference/storage)
