# Severity and Priority Balancing

`P0` to `P2` measures **defect severity within one reviewer lens**, while the coordinator balances **trade-offs across lenses** using the five tenets in `~/.agents/AGENTS.md` and project risk. Reviewers stay strictly single-lens, and only the coordinator arbitrates trade-offs.

## Canonical Severity Scale

| Severity | Reviewer verdict | Lens meaning                                   | Universal bar                                                                                                                | Coordinator action                                                                                                 |
| -------- | ---------------- | ---------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------ |
| **`P0`** | `BLOCK`          | Severe, irreversible, or trust-destroying harm | Active exploit, secret/PII/client leak, data loss/corruption, broken primary flow/build, fabricated proof/math, legal breach | Verify truth **and** severity. Real `P0`s always block (unless user/`SECURITY.md` explicitly accepts)              |
| **`P1`** | `REVISE`         | Material defect or broken contract             | Reachable bug, broken API/CLI/UX/a11y contract, reliability/perf flaw, dropped scope, major clarity/structure gap            | Verify in live files. Fix cheap real `P1`s, balance collisions by risk and tenets, or reject/downgrade with reason |
| **`P2`** | `PASS`           | Non-blocking improvement or cleanup            | Dead code/prose, secondary edge case, minor perf/ergonomics/maintainability gap                                              | Apply cheap, safe fixes in one pass without re-review. Defer the rest silently or to `## Suggestions`              |

Unreadable or missing primary review targets also emit `BLOCK` (fail closed). Reviewers omit nits (no `P3` tier), and coordinators ignore them.

## Five Tenets & Reviewer Map

Balance the five tenets according to project risk (never letting simplicity weaken security, solidity, or factual truth), fix clear `P1`s normally, and escalate genuine cross-lens `P1` collisions under `## Decisions`.

- **Simple**: `project` (minimal repos, lanes, zero ceremony), `design` (YAGNI/`DELETIONS`, no custom bloat), `code` (focused diffs, no over-engineered reinvention), `human` (select, never dump), `uiux` (minimal chrome, progressive disclosure).
- **Secure**: `security` (exploits, IAM/CI/AI boundaries, pins, privacy, licenses).
- **Solid**: `code` (correctness, failure atomicity, contracts, mutation-strong tests), `design` (architecture, rollback, zero stubs), `project` (single sources of truth).
- **Supportive**: `human` (busy-reader clarity, voice, empathy), `visuals` (layout, selectivity, scales, CVD), `uiux` (task clarity, flows/states, WCAG 2.2 AA), `design` (user/spec fit).
- **Skeptical**: `factcheck` (live primary sources, arithmetic, FinOps/TCO), `code` (anti-cheating, real assertions), `security` (untrusted inputs, fail closed).

## Coordinator Arbitration Rules

1. **Treat returns as hypotheses, verify `P0` severity**: re-read `loc:` in live files before editing and drop fabricated, linter-cleared, or out-of-scope findings.
   - If a lens-local `P0` is over-calibrated for the repo's risk tier (for example, a cold-path timeout on a spike) and carries no severe harm in the table above, downgrade it to `P1` with a 1-line rationale in the closing caveat line of `## Explain`.
   - Never downgrade genuine security, leak, data-loss, or fabrication `P0`s.
1. **Resolve conflicting `P1`s**: seek a minimal both-and fix first, let higher project risk win when clear (never trading away security, solidity, or truth for simplicity), or escalate genuine collisions under `## Decisions`.
1. **Resolve rigor-vs-brevity collisions via two-layer disclosure**: when `fmind-review-human` collides with depth/provenance reviewers (`fmind-review-design`, `fmind-review-factcheck`) on human-facing deliverables (docs, decks, emails, memos, proposals):
   - **Never satisfy both by compressing details into dense jargon**; keep the main surface crisp, plain, and short (2 to 3 decision points, mental model, and one global date/assumption line).
   - Place caveats, pricing tiers, edge cases, formulas, and source ledgers in **Speaker Notes**, a closing **Technical details / Sources** section, a **thread reply**, or a **linked doc**.
1. **Handle arguable `P1`s**: fix when cheap and reversible. If a fix degrades a higher-risk tenet, clashes with user intent, or expands scope materially, reject or defer explicitly under `## Decisions` or `## Suggestions` with a 1-line rationale.
1. **Prevent round-2 oscillation & log overrides lightly**: on round 2, launch a fresh blocking reviewer (`invoke_subagent`, never `send_message` to a high-context round-1 thread) scoped strictly to the fix diff (never re-block on adjudicated overrides or re-review for `P2`/`DELETIONS`).
   - Log a 1-line override in the closing caveat line of `## Explain` (or `## Decisions`) when downgrading or deferring a verified `P1`, and use a compact `Trade-Offs` table only when `>= 2` reviewers collide:

```markdown
| Finding            | Lenses                   | Risk / Tenets         | Resolution                                 |
| ------------------ | ------------------------ | --------------------- | ------------------------------------------ |
| <id / short issue> | `<lens A>` vs `<lens B>` | `<risk tier / tenet>` | `<fixed / both-and / deferred with rule:>` |
```
