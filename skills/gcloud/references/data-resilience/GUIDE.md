---
name: data-resilience
description: "Harden Cloud SQL backups and PITR, GCS versioning, regional Secret Manager rotation, and Pub/Sub dead-letter delivery."
---

# Data Resilience, Backups & Pub/Sub

Protect stateful GCP services against accidental deletion, regional faults, secret leaks, and poisoned async messages.

Pair with [data-resilience.tf](templates/data-resilience.tf) for OpenTofu baselines, [sql/postgres](../../../sql/references/postgres.md) for safe live inspection, and [state-encryption](../../../infra/references/state-encryption.md) for KMS state and SOPS encryption.

## Workflow

### 1. Harden Cloud SQL (PostgreSQL)

- Disable public IPs (`ipv4_enabled = false`), enforce `ssl_mode = "ENCRYPTED_ONLY"`, enable `cloudsql.iam_authentication = "on"`, and connect through private VPC or Cloud SQL Auth Proxy.
- Enable automated daily backups plus Point-in-Time Recovery (`point_in_time_recovery_enabled = true`, `transaction_log_retention_days = 7`). Set `deletion_protection = true` with `lifecycle { prevent_destroy = true }`.
- Match `availability_type` to your RPO and RTO (`REGIONAL` HA for strict availability, `ZONAL` for low-cost dev or non-critical apps), pinning an off-peak maintenance window.
- Cap app pool sizes so `max_instances * (pool_size + max_overflow)` stays below `max_connections` minus admin headroom.
- Rehearse one restore into a temporary clone before launch and delete the clone afterward.

### 2. Protect Cloud Storage (GCS) buckets

- Enable `uniform_bucket_level_access = true`, `public_access_prevention = "enforced"`, object versioning, soft delete policies, and lifecycle expiration rules.
- Add bucket retention policies on immutable backup or compliance archives so compromised writers cannot purge history.

### 3. Enforce Secret Manager residency and zero-downtime rotation

- Use `user_managed` replication pinned to approved EU regions when GDPR residency applies instead of `automatic` global replication.
- Rotate pinned secret versions without downtime: add a new version, deploy a Cloud Run revision pinned to the new version, verify live traffic, then disable the prior version per [cloud-run](../cloud-run/GUIDE.md).

### 4. Wire Pub/Sub push delivery with dead-letter queues

- Authenticate push subscriptions to private Cloud Run with an OIDC `service_account_email` holding `roles/run.invoker` only on the target service.
- Configure explicit `ack_deadline_seconds`, exponential `retry_policy`, and a dedicated **Dead-Letter Topic** (`dead_letter_policy` with `max_delivery_attempts`).
- Keep handlers idempotent on `message.messageId` and alert when DLQ backlog rises above zero per [observability-sre](../observability-sre/GUIDE.md).

## Bounded Verification

```bash
gcloud sql backups list --instance=<instance> --project=<project> --limit=10
gcloud secrets versions list <secret> --project=<project> --limit=10
gcloud pubsub subscriptions describe <subscription> --project=<project> --format='json(ackDeadlineSeconds,retryPolicy,deadLetterPolicy)'
```

## Gotchas

- **Test restores, never assume backups work**: An untested backup schedule is not a recovery plan.
- **Keep DLQ IAM explicit**: Grant the **Pub/Sub** service agent publisher on the dead-letter topic and subscriber on the source subscription, or forwarding fails silently.
- **Avoid accidental `latest` secrets**: Always pin numeric secret versions in Cloud Run templates so rollbacks remain deterministic.

## Documentation

- [data-resilience.tf](templates/data-resilience.tf)
- [Cloud SQL backups and PITR](https://docs.cloud.google.com/sql/docs/postgres/backup-recovery/backups)
- [Secret Manager replication](https://docs.cloud.google.com/secret-manager/docs/choosing-replication)
- [Pub/Sub dead-letter topics](https://docs.cloud.google.com/pubsub/docs/dead-letter-topics)
