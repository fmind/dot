---
name: gcloud
description: "Operate gcloud, Cloud Run, BigQuery, Cloud Monitoring/SRE, networking, data resilience, Firebase, and Google Cloud MCP."
---

# Google Cloud CLI

Operate Google Cloud accounts, projects, IAM, APIs, billing, and logs with `gcloud`.

Pin Firebase CLI per project as `npm:firebase-tools` in `mise.toml`, or run `npx --yes firebase-tools@<version>`.

## Defaults

- Google Cloud is the default cloud for Fmind work, while existing project choices always win.
- Resolve project and region from explicit config or ask before acting.
- Prefer Cloud Run over GKE unless Kubernetes is explicitly adopted.

## Workflow

### 1. Verify active identity and scope

- Inspect the active configuration and target project before running operations.
- Never switch configurations silently to force a command through.

```bash
gcloud config configurations list --format='table(name,is_active)'
gcloud config configurations describe <configuration> --format=json
gcloud projects describe <project-id> --format='json(projectId,projectNumber,lifecycleState)'
```

### 2. Pin consequential calls

- Pass `--configuration`, `--account`, `--project`, and `--billing-project` explicitly on consequential commands.
- Add `--impersonate-service-account` only when explicitly approved.

### 3. Start read-only and bounded

- Combine `--filter`, `--limit`, and field-projected `--format`, scoping log queries by time and resource first.
- Retain full IAM and config payloads when auditing completeness.

### 4. Authorize mutations

- Request explicit approval before API enablement, IAM changes, billing changes, deletions, or production edits.

## Gotchas

### Auth and flags

- **`--quiet` only suppresses prompts**: Never treat `--quiet` as making an unapproved mutation safe.
- **Check principal overrides**: `CLOUDSDK_AUTH_IMPERSONATE_SERVICE_ACCOUNT`, `CLOUDSDK_AUTH_ACCESS_TOKEN_FILE`, and `--impersonate-service-account` replace the active account.
- **Report failures as findings**: Report denied permissions or quota errors directly instead of widening IAM, minting keys, or shifting billing projects unasked.

### Firebase CLI

- **Firebase credential precedence**: `firebase` checks `~/.config/configstore/firebase-tools.json` before ADC, so pass `--non-interactive --project <id> --json`.
- **Firebase dry-run hazards**: `firebase deploy --dry-run` may still enable GCP APIs, so scope `--only <targets>`, remember `-f` deletes unlisted Cloud Functions, and remove any `firebase-debug.log`.

## Task guides

<!-- guides:start -->

- [bigquery](references/bigquery.md): Run FinOps-bounded BigQuery dry runs, parameterized SQL, partition pruning, and Polars Storage Read exports.
- [cloud-run](references/cloud-run/GUIDE.md): Deploy private Go and Python services to Cloud Run via Artifact Registry and OIDC.
- [data-resilience](references/data-resilience/GUIDE.md): Harden Cloud SQL backups and PITR, GCS versioning, regional Secret Manager rotation, and Pub/Sub dead-letter delivery.
- [google-developer](references/google-developer.md): Find Google developer docs and vendor skills (google/skills) across Cloud, Ads, Analytics, and Identity.
- [managed-mcp](references/managed-mcp.md): Configure project-scoped Google Cloud managed MCP servers for Developer Knowledge, BigQuery, Observability, Cloud Run, and IAM.
- [networking-edge](references/networking-edge/GUIDE.md): Front private Cloud Run with Global External Load Balancer, managed TLS, Cloud Armor WAF, IAP, Cloud DNS, and VPC egress.
- [observability-sre](references/observability-sre/GUIDE.md): Configure Cloud Monitoring SLOs, burn-rate alerts, Google Chat and Pub/Sub notifications, uptime checks, Error Reporting, audit logs, and billing budgets.

<!-- guides:end -->

## Official Skills

- Upstream `google/skills` (`skills/cloud`) is indexed by [google-developer](references/google-developer.md).
- Preview its colliding `gcloud` guardrail skill without installing it per [name collisions](../agent-harnesses/references/vendor-skills.md#name-collisions).

## Documentation

- [gcloud reference](https://docs.cloud.google.com/sdk/gcloud/reference)
- [gcloud auth](https://docs.cloud.google.com/sdk/docs/authenticate)
- [Firebase CLI](https://firebase.google.com/docs/cli)
- [Release notes](https://docs.cloud.google.com/sdk/docs/release-notes)
- [infra](../infra/SKILL.md)
- [finops](../proposal/references/finops.md)
