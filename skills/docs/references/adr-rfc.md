---
name: adr-rfc
description: "Write lightweight ADRs and architecture RFCs with scale bounds, alternatives, failure modes, and rollback."
---

# Architecture Decision Records & RFCs

Write concise MADR-style ADRs at `docs/decisions/NNNN-<slug>.md` for single irreversible or cross-cutting choices, escalating to full RFCs only for multi-service, stateful, or high-risk designs.

Pair prose with [humanize](../../humanize/SKILL.md), visuals with [diagrams-as-code](../../diagrams-as-code/SKILL.md), and styled review PDFs with [draft](../../draft/SKILL.md) and [write/doc](../../write/references/doc/GUIDE.md).

## Default Lightweight ADR (~1 to 4 Spacious Pages)

Use by default unless asked for a full RFC or adding distributed or multi-tenant boundaries.

### 1. Big-Picture Summary & Why Now

- Open with 2 short plain paragraphs explaining what changes and why, keeping implementation or flag jargon out of sentence 1.
- Add concise bullets on the concrete pain and non-goals, dropping boilerplate sections and tool labels in headings.

### 2. Options (2 to 3) & Key Trade-Off

- Compare against **Do nothing** or a simpler single-process baseline in a clean table highlighting the recommended option on the 2 to 3 dimensions that matter most.
- Include one native inline [Mermaid](../../diagrams-as-code/references/mermaid/GUIDE.md) diagram without hardcoded colors, defaulting to the five classic types (`flowchart`, `sequenceDiagram`, `stateDiagram-v2`, `erDiagram`, or `classDiagram`) and keeping `C4Context` or `architecture-beta` opt-in so GitHub and Zensical render cleanly in light and dark modes.

### 3. Main Risks & Technical Details

- List top failure modes and safeguards, adding a rollback path only when reversal is non-trivial.
- Place a compact **Technical details** table at the bottom.

## Full Architecture RFC (Opt-In)

Add these sections only for distributed, stateful, or high-risk platform designs.

### Scope and architecture

- **Scale envelope and trust boundaries**: State tenancy and data-residency bounds plus quantitative targets for users, QPS, dataset size, latency SLO, and RPO/RTO.
- **Bounded contexts**: Keep module and service seams acyclic with narrow contracts and zero shared mutable databases, preferring modular monoliths unless scale proves a split pays off.
- **Failure modes and graceful degradation**: Specify dependency hangs, rate limits, blast-radius bulkheads, dual-write consistency via outbox and idempotency, and degrade-vs-fail-closed behavior.

### Rollout, sign-off, and review

- **Expand-contract migration and minute-scale rollback**: Specify N-1 compatibility, pre-migration snapshots, verification gates, and an exact rollback procedure before mutating state.
- **Cross-cutting sign-off**: Include concise checks for **Security and privacy**, **Observability and SLOs**, and **FinOps** run-rate TCO and hard spend caps.
- **Sources and review**: Cite primary benchmarks and docs with dates, applying risk-gated review per [subagent](../../subagent/SKILL.md) on substantive ADRs and RFCs.

## Gotchas

- **Avoid premature microservices or custom queues**: Justify every new runtime component against its Day-2 operational tax.
- **State what would reverse the decision**: Name the exact load, cost, compliance, or vendor threshold in plain words instead of calling it a flip condition.
- **Model-check distributed designs before coding**: Specify and check invariants in Quint (TLA+) during the RFC phase for multi-step sagas, consensus, or locking protocols.
- **Right-size implementation checks**: Keep routine code verification on Python's [2-tier verification ladder](../../python/references/testing/references/property-tests.md#verification-ladder) and skip Lean 4 unless building crypto primitives or prover-compiled policy kernels.

## Documentation

### References

- [MADR (Markdown Architectural Decision Records)](https://adr.github.io/madr/)
- [C4 Model](https://c4model.com/)
- [Quint](https://quint.sh/)

### Companion skills

- [repository](repository/GUIDE.md)
- [humanize](../../humanize/SKILL.md)
- [diagrams-as-code](../../diagrams-as-code/SKILL.md)
- [mermaid](../../diagrams-as-code/references/mermaid/GUIDE.md)
- [finops](../../finops/SKILL.md)
- [proposal](../../proposal/SKILL.md)
