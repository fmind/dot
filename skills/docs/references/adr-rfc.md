---
name: adr-rfc
description: "Write lightweight ADRs and architecture RFCs with scale bounds, alternatives, failure modes, and rollback."
---

# Architecture Decision Records & RFCs

Write concise, spacious ADRs (`docs/decisions/NNNN-<slug>.md`, MADR style, or styled review PDFs via [draft](../../draft/SKILL.md) / [write/doc](../../write/references/doc/GUIDE.md)) for single irreversible or cross-cutting choices, and full RFCs only for multi-service, stateful, or high-risk designs (on repos using opt-in [openspec](../../openspec/SKILL.md), keep durable decisions here and link them from `design.md` so they survive archival).

Open with a plain 2-paragraph big-picture summary before low-level mechanics, vary visual elements (cards, simple diagrams, comparison tables with green highlighted recommended rows and colored status cells), place **Technical details** at the end, and drop boilerplate sections that do not genuinely help the reader. Never leak tool or prompt labels into headings (such as `(Mermaid)` or `(honest snapshot)`). Pair prose with [humanize](../../humanize/SKILL.md) and diagrams with [diagrams-as-code](../../diagrams-as-code/SKILL.md).

## Default Lightweight ADR (`~1` to `4` Spacious Pages)

Use by default unless asked for a full RFC or introducing new distributed/multi-tenant boundaries (keep headings short and drop any optional section that adds no real value):

1. **Big-Picture Summary & Why Now**: 2 short plain paragraphs explaining what changes and why (no host-collector or flag jargon in sentence 1), plus concise bullets on the concrete pain and non-goals.
1. **Options (`2` to `3`) & Key Trade-Off**: compare against **Do nothing** (or a simpler single-process baseline) in a clean table highlighting the recommended option on the 2 to 3 dimensions that matter most, plus a simple architecture or flow diagram.
1. **Main Risks & Technical Details**: top failure modes and safeguards, optional rollback path only when reversal is non-trivial, and a compact **Technical details** table at the bottom.

## Full Architecture RFC (Opt-In)

Add these sections only for distributed, stateful, or high-risk platform designs:

1. **Scale Envelope & Trust Boundaries**: tenancy/data-residency bounds and quantitative targets (users, QPS, dataset size, latency SLO, RPO/RTO).
1. **Bounded Contexts**: acyclic module/service seams, narrow contracts, zero shared mutable databases; prefer boring primitives and modular monoliths unless scale proves a split pays off.
1. **Failure Modes & Graceful Degradation**: partial dependency hangs/rate limits, blast-radius bulkheads, dual-write consistency (outbox/idempotency), degrade-vs-fail-closed behavior.
1. **Expand-Contract Migration & Minute-Scale Rollback**: N-1 compatibility, pre-migration snapshots, verification gates, and an exact rollback procedure before mutating state.
1. **Sources & Review**: cite primary benchmarks/docs with dates and apply risk-gated review per [subagent](../../subagent/SKILL.md) on substantive ADRs/RFCs.

## Gotchas

- **Avoid premature microservices or custom queues**: justify every new runtime component against its Day-2 operational tax.
- **State what would reverse the decision**: name the exact threshold (load, cost, compliance, or vendor change) in plain words instead of calling it a "flip condition".
- **Model-check distributed designs before coding**: for multi-step sagas, consensus, or concurrency/locking protocols, specify and check invariants in **Quint** (TLA+) during the RFC phase; keep implementation-level checks on Python's [3-tier verification ladder](../../python/references/testing/references/property-tests.md#verification-ladder) and skip Lean 4 unless building crypto primitives or prover-compiled policy kernels.

## Documentation

- [MADR (Markdown Architectural Decision Records)](https://adr.github.io/madr/), [C4 Model](https://c4model.com/), [Quint](https://quint.sh/)
- Companions: [repository](repository/GUIDE.md), [humanize](../../humanize/SKILL.md), [diagrams-as-code](../../diagrams-as-code/SKILL.md), [finops](../../finops/SKILL.md), [proposal](../../proposal/SKILL.md).
