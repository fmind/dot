---
name: gcloud
description: "Operate gcloud and Google Cloud products and services, including Google Cloud MCP."
---

# Google Cloud CLI

Operate Google Cloud accounts, projects, IAM, APIs, billing, and logs with `gcloud` (pin `npm:firebase-tools` per project or use `npx --yes firebase-tools@<version>`).

## Defaults & Workflow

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
- **Firebase precedence**: `firebase` reads `~/.config/configstore/firebase-tools.json` before ADC, so pass `--non-interactive --project <id> --json`.
- **Firebase dry-run hazards**: `firebase deploy --dry-run` may still enable GCP APIs.
- Scope `--only <targets>`, remember `-f` deletes unlisted Cloud Functions, and remove any `firebase-debug.log`.
- **Vendor skill collision**: Preview the colliding `gcloud` skill in `google/skills` without installing it per [name collisions](../agent-harnesses/references/vendor-skills.md#name-collisions).

## Task guides

<!-- guides:start -->

- [bigquery](references/bigquery.md): Run FinOps-bounded BigQuery dry runs, parameterized SQL, partition pruning, and Polars Storage Read exports.
- [cloud-run](references/cloud-run/GUIDE.md): Deploy private Go and Python services to Cloud Run via Artifact Registry and OIDC.
- [data-resilience](references/data-resilience/GUIDE.md): Harden Cloud SQL backups and PITR, GCS versioning, regional Secret Manager rotation, and Pub/Sub dead-letter delivery.
- [managed-mcp](references/managed-mcp.md): Configure project-scoped Google Cloud managed MCP servers for Developer Knowledge, BigQuery, Observability, Cloud Run, and IAM.
- [networking-edge](references/networking-edge/GUIDE.md): Front private Cloud Run with Global External Load Balancer, managed TLS, Cloud Armor WAF, IAP, Cloud DNS, and VPC egress.
- [observability-sre](references/observability-sre/GUIDE.md): Cloud Monitoring SLOs, burn-rate alerts, Google Chat/Pub/Sub channels, uptime checks, Error Reporting, audit logs, and budgets.

<!-- guides:end -->

## Documentation

- [infra](../infra/SKILL.md)
- [finops](../estimate/references/finops.md)
