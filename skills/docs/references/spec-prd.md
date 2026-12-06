---
name: spec-prd
description: "Write evidence-backed PRDs and feature specs with falsifiable metrics, non-goals, edge states, and acceptance criteria."
---

# Product Specs & PRDs

Author concise standalone feature briefs and PRDs that prove user pain, lock scope and non-goals, and define testable acceptance criteria before writing code (for large PRDs, align on structure and ideas first with [draft](../../draft/SKILL.md), then turn approved criteria into executable black-box acceptance tests, such as `tests/acceptance/` in Python via [acceptance specs](../../python/references/testing/references/acceptance.md)). Pair prose with [humanize](../../humanize/SKILL.md) (plain English on top, compact technical details table below when helpful) and technical design with [adr-rfc](adr-rfc.md).

## Default Feature Brief (`~1` Page)

Use by default for features and multi-PR changes (skip formal specs entirely on 1–2 day bug fixes):

1. **Problem & Evidence**: target user, concrete workflow pain, current workaround, and observed frequency/severity in plain language (for AI/LLM features, state why simpler code or UX fixes fall short).
1. **First Slice & Out of Scope**: one testable v1 slice, explicit `Out of Scope` items, and any upstream prerequisites by name.
1. **How We'll Measure It & Pass/Fail Checks**: one baseline-anchored outcome metric plus concrete pass/fail checks (replace vague terms like _"fast"_ or _"intuitive"_).

## Full PRD (Opt-In)

Add these sections only for new products, cross-team initiatives, or when formal depth is requested:

1. **Guardrails & Kill Criteria**: pair target gains with counter-metrics (error rate, latency, support load, user trust, unit cost) and an explicit stop or pivot threshold.
1. **Edge-State Matrix & Adoption Friction**: first-run onboarding, empty/zero-data, permission/role boundaries, partial failure/recovery, and migration impact on existing workflows.
1. **Open Questions & Decision Ownership**: risky assumptions (data, legal/privacy consent, vendor quotas) with a single named owner and deadline per unresolved `TBD`.

## Handoff & Review

- **Handoff**: route architecture boundaries, scale envelopes, and rollback plans to [adr-rfc](adr-rfc.md). Track scoped slices and prerequisites in [github/issues](../../github/references/issues/GUIDE.md), and route commercial pricing/WBS to [proposal](../../proposal/SKILL.md).
- **Verify before build**: check non-goals, testable acceptance criteria, and risk-gated review per [subagent](../../subagent/SKILL.md) on substantive PRDs.

## Documentation

- Companions: [adr-rfc](adr-rfc.md), [github/issues](../../github/references/issues/GUIDE.md), [humanize](../../humanize/SKILL.md), [proposal](../../proposal/SKILL.md), [subagent](../../subagent/SKILL.md).
