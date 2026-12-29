---
name: adr-rfc
description: "Write lightweight ADRs and architecture RFCs with scale bounds, alternatives, failure modes, and rollback."
---

# Architecture Decision Records & RFCs

Write [MADR](https://adr.github.io/madr/)-style ADRs at `docs/decisions/NNNN-<slug>.md` for irreversible or cross-cutting choices.

Escalate to full RFCs only for multi-service, stateful, or high-risk designs.

Pair prose with [humanize](../../humanize/SKILL.md), visuals with [diagrams-as-code](../../diagrams-as-code/SKILL.md), and styled PDFs with [write/draft](../../write/references/draft.md) and [write/doc](../../write/references/doc/GUIDE.md).

## Default Lightweight ADR (~1 to 4 Pages)

### 1. Summary and options

- Open with 2 short plain paragraphs on what changes and why, keeping flags out of sentence 1, then list concrete pain and non-goals.
- Compare 2 to 3 options against **Do nothing** or a single-process baseline, highlighting `(Recommended)` on the 2 to 3 dimensions that matter most.
- Add one compact theme-safe [Mermaid](../../diagrams-as-code/references/mermaid.md) diagram (avoid `C4Context` or `architecture-beta` unless dark mode is checked).

### 2. Risks and technical details

- List top failure modes, safeguards, and non-trivial rollback paths, closing with a compact **Technical details** table.

## Full Architecture RFC (Opt-In)

Add these deltas only for distributed, stateful, or high-risk platform designs.

- **Scale and boundaries**: State tenancy, data residency, users, QPS, dataset size, latency SLO, RPO/RTO, and acyclic seams with no shared mutable databases.
- **Failure modes**: Document hangs, rate limits, bulkheads, outbox/idempotency, and degrade-vs-fail-closed behavior.
- **Safe migration**: Plan N-1 expand-contract steps, pre-migration snapshots, and minute-scale rollback.
- **Cross-cutting sign-off**: Cover **Security and privacy**, **Observability and SLOs**, and **FinOps** run-rate TCO with hard caps ([finops](../../estimate/references/finops.md)).
- **Cloud/AI framing**: Align GCP and AI RFCs with the Well-Architected AI/ML perspective and [Google SAIF](https://saif.google/) without hyperscale ceremony on solo services.
- **Sources and review**: Cite dated primary docs, and run risk-gated review per [subagent](../../subagent/SKILL.md).

## Gotchas

- **Avoid premature splits**: Justify every new service, broker, or custom queue against its Day-2 operational tax.
- **Name reversal thresholds plainly**: State the load, cost, compliance, or vendor limit that reverses the choice instead of calling it a flip condition.
- **Model-check distributed protocols first**: Check multi-step sagas, consensus, or locking invariants in [Quint](https://quint.sh/) (TLA+) during the RFC phase.
- **Right-size code verification**: Stay on Python's [2-tier verification ladder](../../python/references/testing/GUIDE.md#layers--verification-ladder) and skip Lean 4 outside crypto or prover-compiled policy kernels.
