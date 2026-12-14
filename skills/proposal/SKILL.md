---
name: proposal
description: "Draft commercial proposals, ROI memos, SOWs, RFP pricing, roadmaps, and WBS/P10-P90 effort estimates."
---

# Proposals, SOWs & Effort Sizing

Deliver executive-ready proposals, SOWs, RFP pricing tables, steering memos, roadmaps, and effort estimates without optimism bias, missing overhead, or arithmetic drift.

Own commercial framing, WBS sizing, and pricing reconciliation here, delegating wireframes to [draft](../draft/SKILL.md), prose craft to [humanize](../humanize/SKILL.md), technical design to [adr-rfc](../docs/references/adr-rfc.md), channel plumbing to [write](../write/SKILL.md), and cloud or AI infra TCO to [finops](../finops/SKILL.md).

## Workflow

### 1. Pick the lightest tier that fits

- **Default (1-page executive brief or early pitch, `~120` to `250` words)**: Open with the decision needed and date, one short paragraph stating the outcome and headline savings or impact, a clean 2 to 3 option table highlighting the recommended option, and one plain closing sentence on the main risk and safeguard (no status emojis, middot strips, or top KPI tiles).
- **Opt-in (formal SOW, RFP, or fixed-price quote)**: Run Steps 2 to 4 when requested or committing contractual scope or pricing, and always run Step 5 whenever pricing tables or effort estimates exist.
- Never invent client metrics, logos, case studies, or baselines, and mark missing inputs as explicit placeholders.

### 2. Frame options and deal-breakers (formal tier)

- Separate one-time build or migration spend from run-rate TCO, and mark one option `(Recommended)`.
- Address the top `2` to `3` objections upfront (data residency, IAM and compliance, vendor lock-in, Day-2 ownership).

### 3. Build WBS and right-skewed `P10`/`P50`/`P90` model (formal tier)

- Keep leaf packages `<= 10` ideal person-days and budget `>= 20%` of SOW delivery for non-coding overhead (access, discovery, CI/IaC, security, privacy, tests, handover, UAT, rollback).
- Size eval curation, retrieval or guardrail loops, and data cleaning explicitly on AI or legacy migrations.
- Use right-skewed ranges (`0 < P10 < P50 < P90`, `(P90 - P50) >= (P50 - P10)`) matched to tier (`>= P80` for fixed-price, or `P50`-`P70` plus contingency for T&M).
- Cap utilization at `<= 75%`-`80%`, compute FTEs net of PTO and holidays (`working_days_per_year`), and put external waits (access, InfoSec, legal, procurement) on the critical path.

### 4. Lock scope boundaries and CTA (formal tier)

- State `In Scope`, `Out of Scope`, measurable acceptance criteria, dated client prerequisites (`T+N` access and SMEs), and change-control triggers.
- State explicit currency and tax labels (`HT` / excl. tax vs incl. tax), burn-aligned payment milestones, and one dated next step matched to buyer authority.

### 5. Verify math deterministically

- Run [`check_estimate.py`](scripts/check_estimate.py) whenever tables or estimates exist (`--help` prints the exact JSON schema and units: `0..1` for `tax_rate` and `utilization`, `0..100` for `discount_pct` and `contingency_pct`).
- Rerun after any scope, rate, or discount edit before exporting.

```bash
python3 -I ~/.agents/skills/proposal/scripts/check_estimate.py estimate.json --json
```

### 6. Verify before sending

- Run Vale and apply the [humanize pre-send gate](../humanize/SKILL.md#pre-send-gate) plus risk-gated review per [subagent](../subagent/SKILL.md), passing this skill when checking WBS, ROI, TCO math, or compliance clauses.

## Gotchas & Boundaries

### Approval and isolation

- **Commercial approval**: Never send, publish, or commit pricing, SOW terms, or timelines externally without explicit user approval.
- **Customer isolation**: Keep client names, rates, and figures strictly inside the customer's repo or approved workspace, using synthetic fixtures only in reusable templates.

### Sizing traps

- **Fixed-price R&D trap**: Gate unverified data, legacy schema archaeology, or uncurated AI evals with a time-boxed discovery or pilot phase instead of committing fixed-price.
- **Headcount division fallacy**: Derive calendar weeks from the critical path because dividing person-days by headcount ignores review slack, serialization, PTO, and client approvals.

## Documentation

- [NASA Systems Engineering Handbook](https://www.nasa.gov/reference/systems-engineering-handbook/)
- Companion skills: [draft](../draft/SKILL.md), [write](../write/SKILL.md), [humanize](../humanize/SKILL.md), [finops](../finops/SKILL.md), [extract](../extract/SKILL.md), [adr-rfc](../docs/references/adr-rfc.md), [subagent](../subagent/SKILL.md).
