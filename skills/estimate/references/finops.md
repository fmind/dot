---
name: finops
description: "Model and bound cloud and AI FinOps TCO, token unit economics, billing budgets, quotas, and spend audits."
---

# Cloud & AI FinOps

Model, bound, and verify non-human technical spend across compute, warehouses, storage, egress, observability, CI/CD, and AI inference.

Delegate human effort and SOW pricing to [estimate](../SKILL.md).

## Workflow

### 1. Audit live spend first

- Pull baselines from billing exports and ingest meters before proposing cuts.
- Use [bigquery](../../gcloud/references/bigquery.md) for billing exports and dry-run scan bytes, [databricks](../../cloud-ops/SKILL.md#databricks) for DBU spend, and [gcloud/production-hardening](../../gcloud/references/production-hardening.md) for GCP monitoring and budget alerts.

### 2. Pair alert budgets with hard ceilings

- Billing budgets at 50%, 80%, and 100% actual and forecast (plus anomaly alerts) only notify and never stop spend.
- Pair them with hard service quotas, **Service Usage** quota overrides, Cloud Billing spend caps (non-instantaneous), and per-tenant circuit breakers.
- Require `env`, `service`, `owner`, and `cost-center` labels, `infracost` plan diffs per [opentofu](../../infra/references/opentofu.md), and budget alerts per [production-hardening](../../gcloud/references/production-hardening.md).

### 3. Cap compute, storage, and observability burn

- Keep `min-instances = 0` on [Cloud Run](../../gcloud/references/cloud-run.md) and previews unless a latency SLO requires idle capacity, setting `max-instances`, concurrency, preview TTLs, and spot/preemptible batch pools (evaluate CUDs only after steady-state baselines).
- Enforce `maximum_bytes_billed` and partition pruning per [bigquery](../../gcloud/references/bigquery.md), and add lifecycle, archive, TTL, and **Artifact Registry** cleanup policies.
- Prefer private endpoints over NAT gateways and CDN for public assets, exclude healthy `/health` probe logs, and block prod `DEBUG` payloads.
- Ban high-cardinality metric labels (`user_id`, `request_id`, raw URLs), cap trace sampling and retention, cache CI layers, and skip heavy runners on doc-only diffs.

### 4. Model cloud and AI TCO deterministically

- Fetch current rates from primary vendor docs such as [Model Garden pricing](https://cloud.google.com/model-garden/pricing), never memory, separating one-time backfill or migration costs from steady-state monthly unit cost.
- Reuse [estimate's `python3 -I` `Decimal` check](../SKILL.md#5-verify-math-and-gate-delivery) for monthly/annual totals, `$/1k requests`, P50/P90, and iterative monthly growth (`term *= 1 + growth` rather than closed-form division).

### 5. Apply AI cost levers before scaling

- Route routine work to bulk or flash tiers per [agent-frameworks](../../agent-frameworks/SKILL.md), keeping static instructions before dynamic context (never place `now()` or per-user metadata ahead of system prompts).
- Verify cache-write vs TTL breakeven with `reads/write >= (write_mult - 1) / (1 - read_mult)`, because low-reuse prefixes with paid writes cost more than uncached calls.
- Cap `O(T^2)` multi-turn transcripts with rolling summaries, set `max_output_tokens` and thinking effort explicitly, deduplicate embeddings by hash, and shift offline jobs to async Batch APIs.

## Gotchas

- **Uncapped autoscalers monetize bugs**: Retry loops without `max-instances`, per-tenant limits, and hard quotas spike bills before budget alerts fire.
