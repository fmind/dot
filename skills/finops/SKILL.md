---
name: finops
description: "Model cloud/AI TCO and token unit economics, set billing budgets/quotas, and audit non-human spend."
---

# Cloud & AI FinOps

Model, bound, and verify non-human technical spend across compute, warehouses, storage, egress, observability, CI/CD, and AI inference.

Delegate human effort and SOW pricing to [proposal](../proposal/SKILL.md).

## Workflow

### 1. Audit live spend first

- Measure baselines across billing exports (including FOCUS 1.5 AI token billing fields where exported) and ingest meters before proposing changes.
- Use [gcloud/bigquery](../gcloud/references/bigquery.md) for billing exports and dry-run scan bytes, [cloud-ops/databricks](../cloud-ops/references/databricks/GUIDE.md) for warehouse and job DBU spend, and [cloud-ops/pup](../cloud-ops/references/pup.md) for log, trace, and metric ingest.

### 2. Pair alert budgets with hard ceilings

- Treat billing budgets (`50%`, `80%`, `100%` actual and forecast plus anomaly alerts) as notifications only, since they never stop spend.
- Pair budgets with hard service quotas, Cloud Billing spend caps (service-scoped and non-instantaneous), per-tenant circuit breakers, mandatory labels (`env`, `service`, `owner`, `cost-center`), and `infracost` plan cost diffs in [infra/opentofu](../infra/references/opentofu/GUIDE.md).

### 3. Cap compute, storage, and observability burn

- Keep `min-instances = 0` on [Cloud Run](../gcloud/references/cloud-run/GUIDE.md) and preview stacks unless a latency SLO justifies idle spend, and set `max-instances`, concurrency, preview TTLs, and spot or preemptible batch pools.
- Enforce `maximum_bytes_billed` and partition or cluster pruning per [bigquery](../gcloud/references/bigquery.md), add lifecycle, archive, abort-multipart, TTL, and image retention rules, and prefer private endpoints over NAT gateways and CDN for public assets.
- Block prod `DEBUG` payload logs, ban high-cardinality metric labels (`user_id`, `request_id`, raw URLs), cap trace sampling and retention, cache CI layers, and skip heavy runners on doc-only diffs.

### 4. Model cloud and AI TCO deterministically

- Fetch current pricing from primary documentation rather than memory.
- Compute `Decimal` monthly and annual totals, `$/1k requests`, `P50`/`P90`, and one-time vs run-rate splits with [tco_model.py](scripts/tco_model.py).

```bash
python3 -I ~/.agents/skills/finops/scripts/tco_model.py scenario.json --json
```

### 5. Apply AI cost levers before scaling

- Route routine work to bulk or flash tiers ([request-contracts](../agent-frameworks/references/request-contracts.md)) and place static instructions and schemas before dynamic context for prompt-cache hits.
- Verify cache-write vs TTL breakeven (`reads/write >= (write_mult - 1) / (1 - read_mult)`), since low-reuse prefixes with paid cache writes cost more than uncached calls.
- Cap multi-turn $O(T^2)$ transcript growth with rolling summaries or compaction caps, set explicit `max_output_tokens` and thinking effort, deduplicate embeddings by content hash, and shift offline jobs to `50%`-off Batch APIs.

### 6. Verify figures

- Freeze IaC, config, and model sheets and reconcile pricing, units, and totals end to end.
- Apply risk-gated review per [subagent](../subagent/SKILL.md) on external cost models.

## Gotchas

- **Uncapped autoscalers monetize bugs**: Retry loops without `max-instances`, per-tenant rate limits, and hard quotas spike bills before budget alerts fire.
- **Dynamic prefixes bust prompt caches**: Putting `now()` or per-user metadata before system prompts drops cache hits to zero ([system-prompts](../agent-frameworks/references/system-prompts.md)).
- **Separate one-time vs run-rate spend**: Never blend backfill or migration costs into steady-state monthly unit cost.

## Documentation

- [FinOps Framework](https://www.finops.org/framework/)
- [GCP Billing Budgets](https://docs.cloud.google.com/billing/docs/how-to/budgets)
- [Model Garden Pricing](https://cloud.google.com/model-garden/pricing)
- Companion skills: [gcloud](../gcloud/SKILL.md), [bigquery](../gcloud/references/bigquery.md), [cloud-ops](../cloud-ops/SKILL.md), [agent-frameworks](../agent-frameworks/SKILL.md), [infra](../infra/SKILL.md), [proposal](../proposal/SKILL.md).
