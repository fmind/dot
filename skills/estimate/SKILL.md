---
name: estimate
description: "Draft proposals, SOWs, RFP pricing, WBS/P10-P90 estimates, and cloud/AI FinOps TCO models."
---

# Proposals, SOWs & Effort Sizing

Deliver proposals, SOWs, RFP pricing, roadmaps, and effort estimates without optimism bias, missing overhead, or arithmetic drift.

Delegate prose and pre-send checks to [humanize](../humanize/SKILL.md), architecture to [adr-rfc](../docs/references/adr-rfc.md), and Workspace deliverables to [write](../write/SKILL.md).

## Workflow

### 1. Pick the lightest tier

- **Default brief (~120 to 250 words, 1 page)**: State the decision and date, 1 short outcome paragraph, a 2 to 3 option table, and 1 risk/safeguard line (no top KPI tiles).
- **Formal tier**: Run Steps 2 to 4 for contractual SOWs, RFPs, or fixed-price quotes, and always run Step 5 when numbers exist.

### 2. Frame options (formal tier)

- Separate one-time build spend from run-rate TCO, mark one option `(Recommended)`, and address residency, IAM/compliance, lock-in, and Day-2 ownership upfront.

### 3. Build WBS and `P10`/`P50`/`P90` model (formal tier)

- Keep leaves `<= 10` ideal days, reserve `>= 20%` overhead (access, discovery, CI/IaC, security, tests, UAT, handover), and size eval curation, guardrail loops, and data cleaning explicitly on AI or legacy migrations.
- Use right-skewed ranges (`0 < P10 < P50 < P90`, `(P90 - P50) >= (P50 - P10)`): `>= P80` fixed-price, or `P50` to `P70` plus contingency for T&M.
- Cap utilization at `<= 75%` to `80%`, compute FTEs net of PTO via `working_days_per_year`, and derive calendar weeks from the critical path (external waits included) rather than dividing person-days by headcount.

### 4. Lock scope and CTA (formal tier)

- Define In/Out of Scope, measurable acceptance, dated client prerequisites (`T+N`), change-control triggers, currency/tax (`HT` / excl. vs incl. tax), burn-aligned milestones, and one dated next step.

### 5. Verify math and gate delivery

- Verify every table deterministically via inline `python3 -I` with `decimal.Decimal` (`ROUND_HALF_UP`), rerunning after any edit, combining skewed uncertainty via asymmetric RSS (`p50 + sqrt(sum((p90 - p50)^2))` upper and `p50 - sqrt(sum((p50 - p10)^2))` lower, or Monte Carlo when summing many strongly skewed tasks), and applying discount before contingency before tax.
- Run [humanize](../humanize/SKILL.md#align--pre-send-gate) checks and risk-gated review per [subagent](../subagent/SKILL.md) on external or contractual deliverables (passing this skill for WBS, ROI, TCO, or compliance clauses).

## Gotchas & boundaries

- **Fixed-price R&D trap**: Gate unverified data or uncurated AI evals with a time-boxed discovery or pilot phase.
- **Commercial approval & isolation**: Never commit pricing, terms, or timelines externally without approval, and keep real client names, rates, and figures inside the customer workspace.

## Task guides

<!-- guides:start -->

- [finops](references/finops.md): Model and bound cloud and AI FinOps TCO, token unit economics, billing budgets, quotas, and spend audits.

<!-- guides:end -->

## Documentation

- [humanize](../humanize/SKILL.md)
- [write](../write/SKILL.md)
- [subagent](../subagent/SKILL.md)
