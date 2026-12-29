---
name: bigquery
description: "Run FinOps-bounded BigQuery dry runs, parameterized SQL, partition pruning, and Polars Storage Read exports."
---

# BigQuery (`bq` & Python Storage Read)

Query BigQuery with hard byte caps, partition pruning, and parameterized SQL. [gcloud](../SKILL.md) owns auth, and [sql](../../sql/SKILL.md) owns local engines.

## FinOps Workflow

- **Dry-run first**: Check `totalBytesProcessed` before spending quota because `LIMIT` does not cut bytes scanned without pruning or dropping `SELECT *`.
- **Parameterize and cap**: Never interpolate untrusted strings. Pass typed `--parameter`, pin `--maximum_bytes_billed`, and request JSON or CSV output.
- **Prune raw partition columns**: Inspect `timePartitioning` and `clustering` with `bq show --format=prettyjson`, and never wrap partition columns in `DATE(...)`.
- **Billing and Trends**: Prune `gcp_billing_export_resource_v1_<account_id>` by `_PARTITIONDATE`.
- Prune `bigquery-public-data.google_trends.international_top_terms` by `refresh_date`.

```bash
bq show --format=prettyjson <project>:<dataset>.<table>
bq query --project_id=<project-id> --use_legacy_sql=false --dry_run --format=prettyjson \
  --parameter='since:DATE:<YYYY-MM-DD>' \
  'SELECT event_date, count(*) AS n FROM `<project>.<dataset>.<table_id>` WHERE event_date >= @since GROUP BY 1'
bq query --project_id=<project-id> --use_legacy_sql=false \
  --maximum_bytes_billed=1073741824 --format=prettyjson \
  --parameter='since:DATE:<YYYY-MM-DD>' \
  'SELECT id, status FROM `<project>.<dataset>.events` WHERE event_date >= @since LIMIT 100'
```

```sql
-- GCP Billing Export net spend by service (dry-run first, prune by _PARTITIONDATE):
SELECT service.description AS service,
  ROUND(SUM(cost) + SUM(IFNULL((SELECT SUM(c.amount) FROM UNNEST(credits) AS c), 0)), 2) AS net_cost
FROM `<project>.<billing_dataset>.gcp_billing_export_resource_v1_<account_id>`
WHERE _PARTITIONDATE >= @since
GROUP BY 1 ORDER BY net_cost DESC LIMIT 20
```

## Python & Polars Storage Read

Install `google-cloud-bigquery` plus `google-cloud-bigquery-storage` for bulk exports.

Export Arrow batches into [polars](../../mlops/references/polars.md) or scan via `polars-bigquery` (`scan_table`).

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

## IAM Gotchas

- **Linked dataset IAM**: `google_logging_linked_dataset` (`type = "LINKED"`) inherits `specialGroup: projectReaders` and rejects dataset-level IAM with HTTP 400.
- **Project-level viewers apply**: Project `roles/bigquery.dataViewer` or `roles/viewer` grants reads regardless of `roles/logging.viewAccessor`.
