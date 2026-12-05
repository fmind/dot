# Severity and Priority Balancing

`P0` to `P2` measures **defect severity within one reviewer lens**; the coordinator sets **action priority across lenses** using the 5 North Stars in `~/.agents/AGENTS.md` plus any project `Priorities` in `AGENTS.md` (or the user prompt). Reviewers ignore `Priorities` and stay strictly single-lens; only the coordinator balances trade-offs.

## Canonical Severity Scale

| Severity | Reviewer verdict | Lens meaning                                   | Universal bar                                                                                                                | Coordinator action                                                                                                 |
| -------- | ---------------- | ---------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------ |
| **`P0`** | `BLOCK`          | Severe, irreversible, or trust-destroying harm | Active exploit, secret/PII/client leak, data loss/corruption, broken primary flow/build, fabricated proof/math, legal breach | Verify truth **and** severity; real `P0`s always block (unless user/`SECURITY.md` explicitly accepts)              |
| **`P1`** | `REVISE`         | Material defect or broken contract             | Reachable bug, broken API/CLI/UX/a11y contract, reliability/perf flaw, dropped scope, major clarity/structure gap            | Verify in live files; fix cheap real `P1`s, arbitrate collisions via `Priorities`, or reject/downgrade with reason |
| **`P2`** | `PASS`           | Non-blocking improvement or cleanup            | Dead code/prose, secondary edge case, minor perf/ergonomics/maintainability gap                                              | Apply cheap, safe fixes in one pass without re-review; defer rest silently or to `## Suggestions`                  |

Unreadable or missing primary review targets also emit `BLOCK` (fail closed). Reviewers omit nits (no `P3` tier); coordinators ignore them.

## 5 North Stars & Reviewer Map

Read ranked `Priorities` from project `AGENTS.md` (for example, `Supportive >= Secure > Solid > Simple`) or the user prompt when present. When omitted, balance the 5 North Stars according to project risk (never letting simplicity weaken security, solidity, or factual truth), fix clear `P1`s normally, and escalate genuine cross-lens `P1` collisions under `## Decisions`.

- **Simple**: `project` (minimal repos, lanes, zero ceremony), `design` (YAGNI/`DELETIONS`, no custom bloat), `code` (focused diffs, no over-engineered reinvention), `human` (select, never dump).
- **Secure**: `security` (exploits, IAM/CI/AI boundaries, pins, privacy, licenses).
- **Solid**: `code` (correctness, failure atomicity, contracts, mutation-strong tests), `design` (architecture, rollback, zero stubs), `project` (single sources of truth).
- **Supportive**: `human` (busy-reader clarity, voice, empathy), `visuals` (layout, scales, WCAG AA, CVD), `design` (user/spec fit).
- **Skeptical**: `factcheck` (live primary sources, arithmetic, FinOps/TCO), `code` (anti-cheating, real assertions), `security` (untrusted inputs, fail closed).

## Coordinator Arbitration Rules

1. **Treat returns as hypotheses, verify `P0` severity**: re-read `loc:` in live files before editing. Drop fabricated, linter-cleared, or out-of-scope findings. If a lens-local `P0` is over-calibrated for the repo's risk tier (for example, a cold-path timeout on a spike) and carries no severe harm in the table above, downgrade it to `P1` with a 1-line rationale in the closing caveat line of `## Explain`; never downgrade genuine security, leak, data-loss, or fabrication `P0`s.
1. **Resolve conflicting `P1`s**: when `A > B`, higher priority wins (keep a cheap mitigation for `B` if possible, else defer `B` with its cited `rule:`); when tied (`A >= B`), seek a minimal both-and fix first or escalate under `## Decisions`.
1. **Resolve rigor-vs-brevity collisions via two-layer disclosure**: on human-facing deliverables (docs, decks, emails, memos, proposals), when `fmind-review-human` collides with depth/provenance reviewers (`fmind-review-design`, `fmind-review-factcheck`), **never satisfy both by compressing details into dense jargon**. Keep the main surface crisp, plain, and short (2 to 3 decision points, mental model, and one global date/assumption line) and place caveats, pricing tiers, edge cases, formulas, and source ledgers in **Speaker Notes**, a closing **Technical details / Sources** section, a **thread reply**, or a **linked doc**.
1. **Handle lower-priority or arguable `P1`s**: fix when cheap and reversible; if a fix degrades a higher priority, clashes with user intent, or expands scope materially, reject or defer explicitly under `## Decisions` or `## Suggestions` with a 1-line rationale.
1. **Prevent round-2 oscillation & log overrides lightly**: on round 2, re-run only the blocking reviewer on **only the fix diff** (never re-block on adjudicated overrides, and never re-review for `P2`/`DELETIONS`). Log a 1-line override in the closing caveat line of `## Explain` (or `## Decisions`) when downgrading or deferring a verified `P1`, and use a compact `Trade-Offs` table only when `>= 2` reviewers collide:

```markdown
| Finding            | Lenses                   | Priority Rule          | Resolution                                 |
| ------------------ | ------------------------ | ---------------------- | ------------------------------------------ |
| <id / short issue> | `<lens A>` vs `<lens B>` | `<A > B or risk tier>` | `<fixed / both-and / deferred with rule:>` |
```
