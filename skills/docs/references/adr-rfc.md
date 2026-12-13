---
name: adr-rfc
description: "Write lightweight ADRs and architecture RFCs with scale bounds, alternatives, failure modes, and rollback."
---

# Architecture Decision Records & RFCs

Write concise, spacious ADRs (`docs/decisions/NNNN-<slug>.md`, MADR style, or styled review PDFs via [draft](../../draft/SKILL.md) and [write/doc](../../write/references/doc/GUIDE.md)) for single irreversible or cross-cutting choices, and full RFCs only for multi-service, stateful, or high-risk designs. Open with a plain 2-paragraph big-picture summary before low-level mechanics, vary visual elements (cards, simple diagrams, comparison tables with green highlighted recommended rows and colored status cells), place **Technical details** at the end, drop boilerplate sections that add no value, and never leak tool or prompt labels into headings (such as `(Mermaid)` or `(honest snapshot)`). Pair prose with [humanize](../../humanize/SKILL.md) and diagrams with [diagrams-as-code](../../diagrams-as-code/SKILL.md).

## Default Lightweight ADR (`~1` to `4` Spacious Pages)

Use by default unless asked for a full RFC or introducing new distributed or multi-tenant boundaries (keep headings short and drop optional sections that add no value):

### 1. Big-Picture Summary & Why Now

- Open with 2 short plain paragraphs explaining what changes and why, keeping host-collector and flag jargon out of sentence 1.
- Add concise bullets on the concrete pain and non-goals.

### 2. Options (`2` to `3`) & Key Trade-Off

- Compare against **Do nothing** (or a simpler single-process baseline) in a clean table highlighting the recommended option on the 2 to 3 dimensions that matter most.
- Include one simple architecture or flow diagram.

### 3. Main Risks & Technical Details

- List top failure modes and safeguards, adding a rollback path only when reversal is non-trivial.
- Place a compact **Technical details** table at the bottom.

## Full Architecture RFC (Opt-In)

Add these sections only for distributed, stateful, or high-risk platform designs:

- **Scale envelope and trust boundaries**: State tenancy and data-residency bounds plus quantitative targets (users, QPS, dataset size, latency SLO, RPO/RTO).
- **Bounded contexts**: Keep module and service seams acyclic with narrow contracts and zero shared mutable databases, preferring boring primitives and modular monoliths unless scale proves a split pays off.
- **Failure modes and graceful degradation**: Specify partial dependency hangs and rate limits, blast-radius bulkheads, dual-write consistency (outbox and idempotency), and degrade-vs-fail-closed behavior.
- **Expand-contract migration and minute-scale rollback**: Specify N-1 compatibility, pre-migration snapshots, verification gates, and an exact rollback procedure before mutating state.
- **Cross-cutting sign-off**: Add a compact check for **Security and privacy** (authz, secrets, data residency), **Observability and SLOs** (burn-rate alerts, trace correlation), and **FinOps** (run-rate TCO and hard spend caps).
- **Sources and review**: Cite primary benchmarks and docs with dates, and apply risk-gated review per [subagent](../../subagent/SKILL.md) on substantive ADRs and RFCs.

## Gotchas

- **Avoid premature microservices or custom queues**: Justify every new runtime component against its Day-2 operational tax.
- **State what would reverse the decision**: Name the exact threshold (load, cost, compliance, or vendor change) in plain words instead of calling it a "flip condition".
- **Model-check distributed designs before coding**: For multi-step sagas, consensus, or concurrency and locking protocols, specify and check invariants in Quint (TLA+) during the RFC phase. Keep implementation checks on Python's [2-tier verification ladder](../../python/references/testing/references/property-tests.md#verification-ladder) and skip Lean 4 unless building crypto primitives or prover-compiled policy kernels.

## Documentation

- [MADR (Markdown Architectural Decision Records)](https://adr.github.io/madr/)
- [C4 Model](https://c4model.com/)
- [Quint](https://quint.sh/)
- Companion skills: [repository](repository/GUIDE.md), [humanize](../../humanize/SKILL.md), [diagrams-as-code](../../diagrams-as-code/SKILL.md), [finops](../../finops/SKILL.md), [proposal](../../proposal/SKILL.md).
