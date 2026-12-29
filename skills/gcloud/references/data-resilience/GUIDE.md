---
name: data-resilience
description: "Harden Cloud SQL backups and PITR, GCS versioning, regional Secret Manager rotation, and Pub/Sub dead-letter delivery."
---

# Data Resilience, Backups & Pub/Sub

Protect stateful GCP services using [data-resilience.tf](templates/data-resilience.tf), [postgres](../../../sql/references/postgres.md) for live inspection, and [state-encryption](../../../infra/references/state-encryption.md) for KMS/SOPS.

## Operational Choices

- **Cloud SQL HA and pool math**: Pick `REGIONAL` HA for strict RPO/RTO or `ZONAL` for low-cost dev, pinning an off-peak maintenance window.
- Keep `max_instances * (pool_size + max_overflow)` below `max_connections` minus admin headroom.
- **Rehearse restores**: Clone one backup into a temporary instance before launch and delete the clone afterward.
- **Immutable archives**: Add bucket retention policies on compliance backups so compromised writers cannot purge history (baseline locks live in [data-resilience.tf](templates/data-resilience.tf)).
- **Secret Manager residency**: Use EU `user_managed` replication when GDPR residency applies.
- **Zero-downtime rotation**: Add a secret version, deploy a Cloud Run revision pinned to it, verify traffic, then disable the old version per [cloud-run](../cloud-run/GUIDE.md).
- **Pub/Sub push and DLQ**: Authenticate push calls via OIDC `roles/run.invoker` on the target service.
- Keep handlers idempotent on `message.messageId` and alert when DLQ backlog rises above zero per [observability-sre](../observability-sre/GUIDE.md).

## Bounded Verification

```bash
gcloud sql backups list --instance=<instance> --project=<project> --limit=10
gcloud secrets versions list <secret> --project=<project> --limit=10
gcloud pubsub subscriptions describe <subscription> --project=<project> --format='json(ackDeadlineSeconds,retryPolicy,deadLetterPolicy)'
```

## Gotchas

- **Test restores, never assume backups work**: An untested backup schedule is not a recovery plan.
- **Keep DLQ IAM explicit**: Grant the **Pub/Sub** service agent publisher on the DLQ topic and subscriber on the source subscription, or forwarding fails silently.
- **Avoid `latest` secrets**: Always pin numeric secret versions in Cloud Run templates so rollbacks remain deterministic.
