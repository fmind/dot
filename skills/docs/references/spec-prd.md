---
name: spec-prd
description: "Write evidence-backed PRDs and feature specs with falsifiable metrics, non-goals, edge states, and acceptance criteria."
---

# Product Specs & PRDs

Author concise standalone feature briefs and PRDs that prove user pain, lock scope and non-goals, and define testable acceptance criteria before writing code.

Run the [spec](../../spec/SKILL.md) draft-to-claims loop for informal feedback headed into Python `tests/claims/` per [python/testing](../../python/references/testing/references/acceptance.md) or Go `claim_<domain>_test.go` per [go/testing](../../go/references/testing/references/acceptance.md), escalating to [write/draft](../../write/references/draft.md) for formatted deliverables.

## Default Feature Brief (~1 Page)

Use by default for features and multi-PR changes, skipping formal specs on 1 to 2 day bug fixes.

- **Problem and evidence**: State target user, concrete workflow pain, current workaround, and observed frequency or severity in plain language, explaining why simpler code or UX fixes fall short for AI features.
- **First slice and out of scope**: Define one testable v1 slice, explicit Out of Scope items, and upstream prerequisites by name.
- **Measurement and pass/fail checks**: Pair one baseline-anchored outcome metric with concrete pass/fail checks instead of vague terms like fast or intuitive.

## Full PRD (Opt-In)

Add these sections only for new products, cross-team initiatives, or when formal depth is requested.

- **Guardrails and kill criteria**: Pair target gains with counter-metrics for error rate, latency, support load, user trust, and unit cost plus an explicit stop or pivot threshold.
- **Edge-state matrix and adoption friction**: Cover first-run onboarding, empty states, permission boundaries, partial failure recovery, and migration impact on existing workflows.
- **Open questions and decision ownership**: List risky assumptions across data, legal, privacy, and quotas with a single named owner and deadline per unresolved TBD.

## Handoff & Review

- **Handoff**: Route architecture and rollback plans to [adr-rfc](adr-rfc.md), scoped slices to [github/issues](../../github/references/issues/GUIDE.md), and pricing or WBS to [proposal](../../proposal/SKILL.md).
- **Verify before build**: Confirm non-goals, testable acceptance criteria, and risk-gated review per [subagent](../../subagent/SKILL.md) on substantive PRDs.

## Documentation

### Spec and design

- [spec](../../spec/SKILL.md)
- [adr-rfc](adr-rfc.md)
- [humanize](../../humanize/SKILL.md)

### Delivery and review

- [github/issues](../../github/references/issues/GUIDE.md)
- [proposal](../../proposal/SKILL.md)
- [subagent](../../subagent/SKILL.md)
