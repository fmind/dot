---
name: production-hardening
description: "Harden Cloud SQL, GCS, Secret Manager, Pub/Sub DLQ, Cloud Armor/IAP edge, Cloud Monitoring SLOs, and budgets."
---

# GCP Production Hardening

Operational defaults for stateful GCP data, edge security, and monitoring layered on [cloud-run](cloud-run/GUIDE.md) and [opentofu](../../infra/references/opentofu.md).

## Data Resilience & Messaging

- **Cloud SQL HA**: Pick `REGIONAL` HA for strict RPO/RTO or `ZONAL` for dev, and rehearse one backup restore into a temp instance before launch.
- **Cloud SQL pools**: Keep `max_instances * (pool_size + max_overflow)` below `max_connections`.
- **GCS buckets**: Enable uniform bucket-level access, public-access prevention, and versioning.
- **Secret Manager**: Use EU `user_managed` replication when GDPR residency applies.
- **Secret rotation**: Add a new numeric version, deploy pinned to it, then disable the old version.
- **Pub/Sub push**: Authenticate push calls via OIDC `roles/run.invoker` and keep handlers idempotent on `message.messageId`.
- **Pub/Sub DLQ**: Grant the Pub/Sub service agent publisher on the DLQ topic plus subscriber on the source subscription, or forwarding fails silently.

## Networking & Edge Security

- **Tier 1 (Internal browser app, zero LB cost)**: Enable native Cloud Run `--iap` with narrow `roles/iap.httpsResourceAccessor`.
- **Tier 2 (Public custom domain)**: Front Cloud Run with a Global External Load Balancer, Google-managed TLS, and **Cloud Armor** WAF.
- **WAF preview**: Validate new Cloud Armor rules with `preview = true` before enforcing.
- **Ingress lock**: Set Cloud Run ingress to `internal-and-cloud-load-balancing` so `*.run.app` cannot bypass WAF.
- **Private egress**: Use Direct VPC Egress and Private Google Access instead of idle Cloud NAT gateways.
- **Regulated controls**: Add VPC Service Controls and Binary Authorization on regulated client projects.

## Monitoring, Logs & Budgets

- **Alert channels**: Standardize on native **Google Chat** (invite the Cloud Monitoring app first), **Email**, and **Pub/Sub**.
- **Alert policy**: Favor multi-window SLO burn-rate alerts plus hard resource/backup limits.
- **Structured logs**: Emit one JSON line (`severity`, `message`, `time`) and group errors via `severity >= ERROR`.
- **Log residency & audit**: Keep regional EU Cloud Logging buckets when residency applies, and keep Admin Activity audit logs active.
- **Budgets**: Budgets notify only, so pair `google_billing_budget` with spend caps, Cloud Run `maxScale`, and quota overrides per [finops](../../estimate/references/finops.md).
