---
name: gcloud
description: "Operate gcloud and GCP products: Cloud Run, BigQuery, IAM/WIF, Secret Manager, Cloud SQL, Cloud Armor, Monitoring."
---

# Google Cloud CLI

Operate Google Cloud accounts, projects, IAM, Cloud Run, BigQuery, billing, and logs with `gcloud`.

## Defaults & workflow

- **Defaults**: GCP is the default cloud for Fmind work (existing project choices win). Resolve project and region explicitly, and prefer Cloud Run over GKE.
- **Verify identity**: Inspect the active configuration and target project first, never switching configurations silently.
- **Pin consequential calls**: Pass `--configuration`, `--account`, `--project`, and `--billing-project` explicitly (`--impersonate-service-account` only when approved).
- **Start read-only**: Combine `--filter`, `--limit`, and field-projected `--format`, keeping full IAM/config payloads during completeness audits.
- **Authorize mutations**: Require explicit approval before API enablement, IAM, billing, deletions, or production edits.

```bash
gcloud config configurations list --format='table(name,is_active)'
gcloud config configurations describe <configuration> --format=json
gcloud projects describe <project-id> --format='json(projectId,projectNumber,lifecycleState)'
```

## Gotchas

- **`--quiet` only suppresses prompts**: Never treat `--quiet` as authorizing a mutation.
- **Principal overrides**: `CLOUDSDK_AUTH_IMPERSONATE_SERVICE_ACCOUNT`, `CLOUDSDK_AUTH_ACCESS_TOKEN_FILE`, and `--impersonate-service-account` replace the active account.
- **Report failures directly**: Never widen IAM, mint keys, or shift billing projects on denied permissions or quota errors.
- **Vendor skill collision**: Preview the colliding `gcloud` skill in `google/skills` without installing it per [vendor-skills](../agent-harnesses/references/vendor-skills.md#name-collisions).

## Task guides

<!-- guides:start -->

- [bigquery](references/bigquery.md): Run FinOps-bounded BigQuery dry runs, parameterized SQL, partition pruning, and Polars Storage Read exports.
- [cloud-run](references/cloud-run.md): Deploy private Go and Python services, jobs, and workers to Cloud Run via Artifact Registry and WIF.
- [production-hardening](references/production-hardening.md): Harden Cloud SQL, GCS, Secret Manager, Pub/Sub DLQ, Cloud Armor/IAP edge, Cloud Monitoring SLOs, and budgets.

<!-- guides:end -->

## Documentation

- [infra](../infra/SKILL.md)
- [estimate/finops](../estimate/references/finops.md)
