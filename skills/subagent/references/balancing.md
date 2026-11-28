# Severity and Priority Balancing

`P0`–`P2` measures **defect severity within one reviewer lens**; the coordinator sets **action priority across lenses** using optional project `Priorities` from `AGENTS.md` (or the user prompt). Reviewers ignore `Priorities` and stay strictly single-lens—only the coordinator balances trade-offs.

## Canonical Severity Scale

| Severity | Reviewer verdict | Lens meaning                                   | Universal bar                                                                                                                | Coordinator action                                                                                                 |
| -------- | ---------------- | ---------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------ |
| **`P0`** | `BLOCK`          | Severe, irreversible, or trust-destroying harm | Active exploit, secret/PII/client leak, data loss/corruption, broken primary flow/build, fabricated proof/math, legal breach | Verify truth **and** severity; real `P0`s always block (unless user/`SECURITY.md` explicitly accepts)              |
| **`P1`** | `REVISE`         | Material defect or broken contract             | Reachable bug, broken API/CLI/UX/a11y contract, reliability/perf flaw, dropped scope, major clarity/structure gap            | Verify in live files; fix cheap real `P1`s, arbitrate collisions via `Priorities`, or reject/downgrade with reason |
| **`P2`** | `PASS`           | Non-blocking improvement or cleanup            | Dead code/prose, secondary edge case, minor perf/ergonomics/maintainability gap                                              | Apply cheap, safe fixes in one pass without re-review; defer rest silently or to `## Suggestions`                  |

Unreadable or missing primary review targets also emit `BLOCK` (fail closed). Reviewers omit nits (no `P3` tier); coordinators ignore them.

## Optional Project Priorities & Axis Map

Read ranked `Priorities` from project `AGENTS.md` (e.g., `UX >= Security > Stability > Simplicity > Cost`) or the user prompt when present. When omitted, infer from project type, fix clear `P1`s normally, and escalate genuine cross-lens `P1` collisions under `## Decisions`.

- **UX**: `human`, `visuals`, `design` (spec fit).
- **Security**: `security`.
- **Stability**: `code`, `design` (architecture/completeness), `factcheck`.
- **Simplicity**: `design` (YAGNI/`DELETIONS`).
- **Performance**: `code`, `design`, `visuals` (CWV/layout).
- **Cost**: `design`, `factcheck` (FinOps/TCO math).
- **Speed**: iteration/scope velocity (governs deferrals under rule 4 rather than a dedicated reviewer lens).

## Coordinator Arbitration Rules

1. **Treat returns as hypotheses, verify `P0` severity**: re-read `loc:` in live files before editing. Drop fabricated, linter-cleared, or out-of-scope findings. If a lens-local `P0` is over-calibrated for the repo's risk tier (e.g., cold-path timeout on a spike) and carries no severe harm in the table above, downgrade it to `P1` with rationale in `Trade-Offs`; never downgrade genuine security, leak, data-loss, or fabrication `P0`s.
1. **Resolve conflicting `P1`s**: when `A > B`, higher priority wins (keep a cheap mitigation for `B` if possible, else defer `B` with its cited `rule:`); when tied (`A >= B`), seek a minimal both-and fix first or escalate under `## Decisions`.
1. **Resolve rigor-vs-brevity collisions via two-layer disclosure**: on human-facing deliverables (docs, decks, emails, memos, proposals), when `fmind-review-human` collides with depth/provenance reviewers (`fmind-review-design`, `fmind-review-factcheck`), **never satisfy both by compressing details into dense jargon**. Keep the main surface crisp, plain, and short (2–3 decision points, mental model, and one global date/assumption line) and place caveats, pricing tiers, edge cases, formulas, and source ledgers in **Speaker Notes**, a closing **`Annex · Sources`**, a **thread reply**, or a **linked doc**.
1. **Handle lower-priority or arguable `P1`s**: fix when cheap and reversible; if a fix degrades a higher priority, clashes with user intent, or expands scope materially, reject or defer explicitly under `## Decisions` or `## Suggestions` with a 1-line rationale.
1. **Prevent round-2 oscillation & log trade-offs**: on round 2, re-run only the blocking reviewer on **only the fix diff** (never re-block on adjudicated overrides, and never re-review for `P2`/`DELETIONS`). Whenever `>= 2` reviewers collide or a verified `P0`/`P1` is downgraded, overruled, or deferred, include a compact `Trade-Offs` table in `## Context`:

```markdown
| Finding            | Lenses                   | Priority Rule          | Resolution                                 |
| ------------------ | ------------------------ | ---------------------- | ------------------------------------------ |
| <id / short issue> | `<lens A>` vs `<lens B>` | `<A > B or risk tier>` | `<fixed / both-and / deferred with rule:>` |
```
