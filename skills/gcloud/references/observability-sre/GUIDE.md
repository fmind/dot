---
name: observability-sre
description: "Configure Cloud Monitoring SLOs, burn-rate alerts, Google Chat and Pub/Sub notifications, uptime checks, Error Reporting, audit logs, and billing budgets."
---

# Cloud Monitoring, SRE & Alerting

Own GCP platform observability, SLO alerting, incident notification routing, Error Reporting, audit logging, and billing budget automation in OpenTofu and `gcloud`.

Pair with [monitoring.tf](templates/monitoring.tf) for declarative resources, [engineering/observability](../../../engineering/references/observability.md) for app-level JSON logs and OTel traces, and [runbook-postmortem](../../../docs/references/runbook-postmortem.md) for runbooks and postmortems.

## Workflow

### 1. Define notification channels and severity routing

- Standardize on native **Google Chat** (`type = "google_chat"`, `labels.space = "spaces/<id>"`) plus **Email** and **Pub/Sub** without adding third-party paging vendors by default.
- Route **Billing** budgets, **Error Reporting**, or custom formatters through **Pub/Sub** into a minimal **Cloud Run** adapter when you need custom **Google Chat** cards per [gws/chat](../../../gws/references/chat.md).
- Split **P1** immediate symptom alerts from **P2** async chat or email digests so alert noise stays low.
- Trigger every new alert policy once in staging before launch to prove delivery end to end.

### 2. Configure SLOs, burn-rate alerts, and uptime checks

- Define a `google_monitoring_custom_service` and rolling `google_monitoring_slo` for availability and latency on each user-facing service.
- Alert on multi-window `select_slo_burn_rate` policies rather than noisy CPU spikes, linking `var.runbook_url` inside `documentation.content`.
- Add external `google_monitoring_uptime_check_config` probes against HTTPS `/health` with `validate_ssl = true`.
- Keep cause-based alerts strictly for hard limits such as database connections, disk usage above 85%, TLS certificate expiry, API quota headroom, and backup failures.

### 3. Wire Error Reporting, log retention, and Audit Logs

- Emit one valid JSON object per log line with `severity`, `message`, and `time` per [engineering/observability](../../../engineering/references/observability.md).
- Configure `google_logging_project_bucket_config` retention explicitly and add `google_logging_project_exclusion` filters to drop healthy `/health` and `/ready` probe noise.
- Rely on **Error Reporting** automatic grouping via `severity >= ERROR` with stack frames or `@type: type.googleapis.com/google.devtools.clouderrorreporting.v1beta1.ReportedErrorEvent`.
- Keep **Admin Activity** audit logs enabled (default on GCP) and opt into **Data Access** audit logs (`DATA_READ`, `DATA_WRITE`) for regulated datasets and secrets.

### 4. Pair Billing Budgets with hard ceilings

- Configure `google_billing_budget` alerts at 50%, 80%, and 100% actual plus 100% forecast spend, wired to both notification channels and **Pub/Sub** per [finops](../../../proposal/references/finops.md).
- Remember budgets notify only and never stop spend, so pair them with Cloud Billing spend caps, Cloud Run `maxScale`, and **Service Usage** API consumer quota overrides for Vertex AI and compute.

## Bounded Diagnostics

```bash
gcloud monitoring policies list --project=<project> --limit=25 --format='table(displayName,enabled,notificationChannels)'
gcloud monitoring channels list --project=<project> --limit=25 --format='table(displayName,type,verificationStatus)'
gcloud logging metrics list --project=<project> --limit=25 --format='table(name,filter)'
```

## Gotchas

- **Verify Google Chat room access**: Invite the **Cloud Monitoring** app to the target **Google Chat** space before testing `type = "google_chat"` alerts.
- **Avoid log-based alert loops**: Never alert on raw `stderr` from a notification adapter without rate limiting or `auto_close`.
- **Keep EU log buckets regional**: Create regional **Cloud Logging** buckets in Europe when client residency rules forbid `global` log storage.

## Documentation

- [monitoring.tf](templates/monitoring.tf)
- [Cloud Monitoring notification channels](https://docs.cloud.google.com/monitoring/support/notification-options)
- [SLO alerting](https://docs.cloud.google.com/stackdriver/docs/solutions/slo-monitoring/alerting-on-budget-burn-rate)
- [Cloud Audit Logs](https://docs.cloud.google.com/logging/docs/audit)
- [Cloud Billing budgets](https://docs.cloud.google.com/billing/docs/how-to/budgets)
