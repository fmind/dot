---
name: remote-storage
description: "Configure remote object storage (S3, GCS, HTTP, Hugging Face) and extensions: install, load, and credentials."
---

# Remote Storage and Extensions

Read this before querying remote object storage or loading a DuckDB extension.

Local CSV, Parquet, and JSON work needs neither.

## Extensions and credentials

- **On-demand extensions**: `httpfs`, `spatial`, and `postgres` install once and need network the first time.
- **Block silent installs**: Disable auto-downloads in locked or untrusted runs with `SET autoinstall_known_extensions = false;`.
- **No literal credentials in SQL**: Always use the extension's credential provider.
- **GCS via core `httpfs`**: Uses the S3 API and requires HMAC credentials because `credential_chain` does not consume Google ADC.
- **GCS via ADC**: Use a reviewed extension such as the community [gcs extension](https://duckdb.org/community_extensions/extensions/gcs), or download with a Google client first.

## S3 and Hugging Face secrets

- **S3 URL params ignored**: DuckDB disables S3 URL parameters, so `?s3_region=...` becomes part of the object key.
- **Strict `SCOPE` matching**: `CREATE SECRET` enforces `/` path boundaries and explicit ports, defaulting to in-memory.
- **Shared host safety**: Never run `CREATE PERSISTENT SECRET` on shared hosts.
- **Hub datasets in place**: `httpfs` reads `hf://datasets/<owner>/<name>@<revision>/<path>`, so pin revisions and use `credential_chain` for private data.

```sql
INSTALL httpfs;
LOAD httpfs;

CREATE SECRET s3_prod (
  TYPE s3,
  PROVIDER credential_chain,
  REGION 'eu-west-1',
  SCOPE 's3://my-bucket/'
);

CREATE SECRET hf_auth (
  TYPE huggingface,
  PROVIDER credential_chain
);
```
