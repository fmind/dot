---
name: finops
description: "Model cloud/AI TCO and token unit economics, set billing budgets/quotas, and audit non-human spend."
---

# Cloud & AI FinOps

Model, bound, and verify non-human technical spend across compute, warehouses, storage, egress, observability, CI/CD, and AI inference.

Delegate human effort and SOW pricing to [estimate](../SKILL.md).

## Workflow

### 1. Audit live spend first

- Measure baselines across billing exports and ingest meters before proposing changes.
- Use [gcloud/bigquery](../../gcloud/references/bigquery.md) for billing exports and dry-run scan bytes, [cloud-ops/databricks](../../cloud-ops/references/databricks.md) for warehouse and job DBU spend, and [cloud-ops/pup](../../cloud-ops/references/pup.md) for observability ingest.

### 2. Pair alert budgets with hard ceilings

- Treat billing budgets (50%, 80%, 100% actual and forecast plus anomaly alerts) as notifications only, since they never stop spend.
- Pair budgets with hard service quotas, **Service Usage** API quota overrides, Cloud Billing spend caps (non-instantaneous), and per-tenant circuit breakers.
- Require labels (`env`, `service`, `owner`, `cost-center`), `infracost` plan diffs in [opentofu](../../infra/references/opentofu/GUIDE.md), and the [monitoring.tf](../../gcloud/references/observability-sre/templates/monitoring.tf) baseline.

### 3. Cap compute, storage, and observability burn

- Keep `min-instances = 0` on [Cloud Run](../../gcloud/references/cloud-run/GUIDE.md) and preview stacks unless a latency SLO justifies idle spend, setting `max-instances`, concurrency, preview TTLs, and spot or preemptible batch pools.
- Evaluate **Cloud Run** and **Cloud SQL** Committed Use Discounts (CUDs) only after measuring steady-state baselines.
- Enforce `maximum_bytes_billed` and partition pruning per [bigquery](../../gcloud/references/bigquery.md), adding lifecycle, archive, TTL, and **Artifact Registry** cleanup policies.
- Prefer private endpoints over NAT gateways and CDN for public assets, exclude healthy `/health` probe logs, block prod `DEBUG` payloads, and ban high-cardinality metric labels (`user_id`, `request_id`, raw URLs).
- Cap trace sampling and retention, cache CI layers, and skip heavy runners on doc-only diffs.

### 4. Model cloud and AI TCO deterministically

- Fetch current pricing from primary documentation rather than memory.
- Compute exact decimal monthly and annual totals, `$/1k requests`, P50/P90, and one-time vs run-rate splits with inline `python3 -I` (`decimal.Decimal`, `ROUND_HALF_UP`).
- Sum monthly growth iteratively (`term *= 1 + growth`) instead of closed-form division.

```bash
python3 -I -c '
from decimal import Decimal as D, ROUND_HALF_UP
q = lambda x: x.quantize(D("0.01"), ROUND_HALF_UP)
# Sum term *= (1 + growth) over months; separate one-time from run-rate.
'
```

### 5. Apply AI cost levers before scaling

- Route routine work to bulk or flash tiers per [request-contracts](../../agent-frameworks/references/request-contracts.md), placing static instructions and schemas before dynamic context for prompt-cache hits.
- Verify cache-write vs TTL breakeven (`reads/write >= (write_mult - 1) / (1 - read_mult)`), since low-reuse prefixes with paid cache writes cost more than uncached calls.
- Cap `O(T^2)` multi-turn transcripts with rolling summaries, set `max_output_tokens` and thinking effort, deduplicate embeddings by hash, and shift offline jobs to async Batch APIs.

### 6. Verify figures

- Freeze IaC, config, and model sheets and reconcile pricing, units, and totals end to end.
- Apply risk-gated review per [subagent](../../subagent/SKILL.md) on external cost models.

## Gotchas

- **Uncapped autoscalers monetize bugs**: Retry loops without `max-instances`, per-tenant rate limits, and hard quotas spike bills before budget alerts fire.
- **Dynamic prefixes bust prompt caches**: Putting `now()` or per-user metadata before system prompts drops cache hits to zero per [system-prompts](../../agent-frameworks/references/system-prompts.md).
- **Separate one-time vs run-rate spend**: Never blend backfill or migration costs into steady-state monthly unit cost.

## Documentation

- [FinOps Framework](https://www.finops.org/framework/)
- [GCP Billing Budgets](https://docs.cloud.google.com/billing/docs/how-to/budgets)
- [Model Garden Pricing](https://cloud.google.com/model-garden/pricing)
- [estimate](../SKILL.md)
