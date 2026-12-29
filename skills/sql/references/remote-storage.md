---
name: remote-storage
description: "Remote object storage (S3, GCS, HTTP, Hugging Face) and extensions: install, load, and credential providers."
---

# Remote Storage and Extensions

Read this before querying remote object storage or loading a DuckDB extension.

Local CSV, Parquet, and JSON work needs neither.

## Extensions and credentials

- **Extensions load on demand**: `httpfs`, `spatial`, and `postgres` install once and need network the first time.
- Disable silent auto-downloads in locked or untrusted runs with `SET autoinstall_known_extensions = false;`.
- **No literal credentials in SQL**: Always use the selected extension's credential provider.
- **GCS via core `httpfs`**: Core `httpfs` accesses GCS over the S3 API and needs HMAC credentials because `credential_chain` does not consume Google ADC.
- **GCS via ADC**: Use a separately reviewed extension such as the community [gcs extension](https://duckdb.org/community_extensions/extensions/gcs), or download through an authorized Google client first.

## S3 and Hugging Face secrets

- **S3 options via secrets**: DuckDB disables S3 URL parameters, so `?s3_region=...` becomes part of the object key.
- **Strict `SCOPE` matching**: DuckDB enforces strict `SCOPE` `/` path boundaries and explicit port matching in `CREATE SECRET` (default is temporary in-memory, never `CREATE PERSISTENT SECRET` on shared hosts).
- **Hub datasets in place**: `httpfs` reads `hf://datasets/<owner>/<name>@<revision>/<path>`, so pin the revision and use `credential_chain` for gated or private data.

```sql
INSTALL httpfs;
LOAD httpfs;

-- S3 region and credentials (never literal keys in committed SQL):
CREATE SECRET s3_prod (
  TYPE s3,
  PROVIDER credential_chain,
  REGION 'eu-west-1',
  SCOPE 's3://my-bucket/'
);

-- Gated or private Hugging Face datasets:
CREATE SECRET hf_auth (
  TYPE huggingface,
  PROVIDER credential_chain
);
```

## Documentation

- [DuckDB httpfs extension](https://duckdb.org/docs/stable/core_extensions/httpfs/overview)
- [DuckDB secrets manager](https://duckdb.org/docs/stable/configuration/secrets_manager)
- [Community gcs extension](https://duckdb.org/community_extensions/extensions/gcs)
