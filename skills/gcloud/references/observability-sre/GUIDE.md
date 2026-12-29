---
name: observability-sre
description: "Cloud Monitoring SLOs, burn-rate alerts, Google Chat/Pub/Sub channels, uptime checks, Error Reporting, audit logs, and budgets."
---

# Cloud Monitoring, SRE & Alerting

Configure GCP SLO alerting, notification routing, Error Reporting, audit logs, and billing budgets with [monitoring.tf](templates/monitoring.tf), [observability](../../../engineering/references/observability.md), and [runbook-postmortem](../../../docs/references/runbook-postmortem.md).

## Operational Rules

- **Notification channels**: Standardize on native **Google Chat**, **Email**, and **Pub/Sub** (skip third-party paging vendors by default).
- Split **P1** immediate symptom alerts from **P2** async digests so alert noise stays low.
- **Custom Chat cards**: Route **Billing** budgets, **Error Reporting**, or custom payloads via **Pub/Sub** into a **Cloud Run** adapter per [gws/chat](../../../gws/references/chat.md).
- **Verify delivery**: Fire every new alert policy once in staging before launch.
- **Cause-based limits only**: Prefer multi-window SLO burn-rate alerts from [monitoring.tf](templates/monitoring.tf).
- Reserve cause alerts for DB connections, disk > 85%, TLS expiry, API quotas, and backup failures.
- **Logs and Error Reporting**: Emit one JSON line (`severity`, `message`, `time`) per [observability](../../../engineering/references/observability.md).
- Group errors via `severity >= ERROR` with stack frames or `ReportedErrorEvent`.
- Keep **Admin Activity** audit logs enabled and opt into **Data Access** (`DATA_READ`, `DATA_WRITE`) for regulated data.
- **Budgets notify only**: Pair `google_billing_budget` alerts with spend caps, Cloud Run `maxScale`, and **Service Usage** quota overrides per [finops](../../../estimate/references/finops.md).

## Bounded Diagnostics

```bash
gcloud monitoring policies list --project=<project> --limit=25 --format='table(displayName,enabled,notificationChannels)'
gcloud monitoring channels list --project=<project> --limit=25 --format='table(displayName,type,verificationStatus)'
gcloud logging metrics list --project=<project> --limit=25 --format='table(name,filter)'
```

## Gotchas

- **Verify Google Chat room access**: Invite the **Cloud Monitoring** app to the target **Google Chat** space before testing `type = "google_chat"` alerts.
- **Avoid log-based alert loops**: Never alert on raw `stderr` from a notification adapter without rate limiting or `auto_close`.
- **Keep EU log buckets regional**: Set regional **Cloud Logging** buckets in Europe when client residency forbids `global` storage.
