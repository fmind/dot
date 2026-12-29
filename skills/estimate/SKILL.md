---
name: estimate
description: "Draft proposals, ROI memos, SOWs, RFP pricing, roadmaps, WBS/P10-P90 estimates, and cloud/AI FinOps TCO models, budgets, and spend audits."
---

# Proposals, SOWs & Effort Sizing

Deliver proposals, SOWs, RFP pricing, roadmaps, and effort estimates without optimism bias, missing overhead, or arithmetic drift.

Delegate wireframes to [write/draft](../write/references/draft.md), prose to [humanize](../humanize/SKILL.md), architecture to [adr-rfc](../docs/references/adr-rfc.md), and channel plumbing to [write](../write/SKILL.md).

## Workflow

### 1. Pick the lightest tier

- **Default brief (~120 to 250 words, 1 page)**: State the decision and date, 1 short outcome paragraph, a 2 to 3 option table, and 1 risk/safeguard line.
- **Restraint**: Skip status emojis, middot strips, and top KPI tiles on early pitches.
- **Formal tier**: Run Steps 2 to 4 for contractual SOWs, RFPs, or fixed-price quotes, and always run Step 5 when numbers exist.
- **Zero fabricated proof**: Mark missing metrics, dates, or baselines as explicit placeholders.

### 2. Frame options (formal tier)

- Separate one-time build spend from run-rate TCO, and mark one option `(Recommended)`.
- Address residency, IAM/compliance, lock-in, and Day-2 ownership upfront.

### 3. Build WBS and `P10`/`P50`/`P90` model (formal tier)

- Keep leaves `<= 10` ideal days and reserve `>= 20%` overhead for access, discovery, CI/IaC, security, tests, UAT, and handover.
- Size eval curation, guardrail loops, and data cleaning explicitly on AI or legacy migrations.
- Use right-skewed ranges (`0 < P10 < P50 < P90`, `(P90 - P50) >= (P50 - P10)`): `>= P80` fixed-price, or `P50` to `P70` plus contingency for T&M.
- Cap utilization at `<= 75%` to `80%`, compute FTEs net of PTO via `working_days_per_year`, and place external waits on the critical path.

### 4. Lock scope and CTA (formal tier)

- Define In/Out of Scope, measurable acceptance, dated client prerequisites (`T+N`), and change-control triggers.
- State currency and tax (`HT` / excl. vs incl. tax), burn-aligned milestones, and one dated next step.

### 5. Verify math deterministically

- Run inline `python3 -I` with `decimal.Decimal` (`ROUND_HALF_UP`) for every estimate or table, and rerun after any scope, rate, or discount edit.
- Verify ordering (`0 < P10 < P50 < P90`, `(P90 - P50) >= (P50 - P10)`) and overhead share (`>= 20%`).
- Combine uncertainty via RSS (`p50 +/- sqrt(sum(delta^2))`), apply discount before contingency before tax, and cap FTEs at `<= 0.80` utilization.

```bash
python3 -I -c '
import math
from decimal import Decimal as D, ROUND_HALF_UP
q = lambda x: x.quantize(D("0.01"), ROUND_HALF_UP)
# tasks = [(p10, p50, p90), ...]
'
```

### 6. Pre-send check

- Run Vale and the [humanize pre-send gate](../humanize/SKILL.md#align--pre-send-gate) on outgoing drafts.
- Run risk-gated review per [subagent](../subagent/SKILL.md), passing this skill for WBS, ROI, TCO, or compliance clauses.

## Gotchas & boundaries

- **Commercial approval**: Never send, publish, or commit pricing, terms, or timelines externally without approval.
- **Customer isolation**: Keep client names, rates, and figures in the customer workspace, using synthetic fixtures in templates.
- **Fixed-price R&D trap**: Gate unverified data or uncurated AI evals with a time-boxed discovery or pilot phase.
- **Headcount division fallacy**: Derive calendar weeks from the critical path, not person-days divided by headcount.

## Task guides

<!-- guides:start -->

- [finops](references/finops.md): Model cloud/AI TCO and token unit economics, set billing budgets/quotas, and audit non-human spend.

<!-- guides:end -->

## Documentation

- [humanize](../humanize/SKILL.md)
- [write](../write/SKILL.md)
- [subagent](../subagent/SKILL.md)
