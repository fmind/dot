---
name: spec-prd
description: "Write evidence-backed PRDs and feature specs with falsifiable metrics, non-goals, edge states, and acceptance criteria."
---

# Product Specs & PRDs

Author concise standalone feature briefs and PRDs that prove user pain, lock scope and non-goals, and define testable acceptance criteria before writing code. For informal colleague feedback headed into executable `tests/claims/`, run the [spec](../../spec/SKILL.md) draft-to-claims loop (escalating to [draft](../../draft/SKILL.md) for formatted PDF or Workspace PRDs, and [acceptance specs](../../python/references/testing/references/acceptance.md) in Python). Pair prose with [humanize](../../humanize/SKILL.md) and technical design with [adr-rfc](adr-rfc.md).

## Default Feature Brief (`~1` Page)

Use by default for features and multi-PR changes (skip formal specs entirely on 1 to 2 day bug fixes):

- **Problem and evidence**: State target user, concrete workflow pain, current workaround, and observed frequency or severity in plain language (for AI or LLM features, explain why simpler code or UX fixes fall short).
- **First slice and out of scope**: Define one testable v1 slice, explicit `Out of Scope` items, and any upstream prerequisites by name.
- **Measurement and pass/fail checks**: Pair one baseline-anchored outcome metric with concrete pass/fail checks, replacing vague terms like _"fast"_ or _"intuitive"_.

## Full PRD (Opt-In)

Add these sections only for new products, cross-team initiatives, or when formal depth is requested:

- **Guardrails and kill criteria**: Pair target gains with counter-metrics (error rate, latency, support load, user trust, unit cost) and an explicit stop or pivot threshold.
- **Edge-state matrix and adoption friction**: Cover first-run onboarding, empty or zero-data states, permission and role boundaries, partial failure and recovery, and migration impact on existing workflows.
- **Open questions and decision ownership**: List risky assumptions (data, legal and privacy consent, vendor quotas) with a single named owner and deadline per unresolved `TBD`.

## Handoff & Review

- **Handoff**: Route architecture boundaries, scale envelopes, and rollback plans to [adr-rfc](adr-rfc.md), track scoped slices and prerequisites in [github/issues](../../github/references/issues/GUIDE.md), and route commercial pricing and WBS to [proposal](../../proposal/SKILL.md).
- **Verify before build**: Confirm non-goals, testable acceptance criteria, and risk-gated review per [subagent](../../subagent/SKILL.md) on substantive PRDs.

## Documentation

- Companion skills: [spec](../../spec/SKILL.md), [adr-rfc](adr-rfc.md), [github/issues](../../github/references/issues/GUIDE.md), [humanize](../../humanize/SKILL.md), [proposal](../../proposal/SKILL.md), [subagent](../../subagent/SKILL.md).
