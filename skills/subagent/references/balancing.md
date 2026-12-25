---
name: balancing
description: "Severity scale, tenet balancing, and coordinator arbitration rules."
---

# Severity and Priority Balancing

`P0` to `P2` measures defect severity within one reviewer lens.

The coordinator balances trade-offs across lenses using the five tenets in `~/.agents/AGENTS.md` and project risk.

## Canonical Severity Scale

| Severity | Reviewer verdict | Lens meaning                                   | Universal bar                                                                                                                | Coordinator action                                                                                                 |
| -------- | ---------------- | ---------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------ |
| **`P0`** | `BLOCK`          | Severe, irreversible, or trust-destroying harm | Active exploit, secret/PII/client leak, data loss/corruption, broken primary flow/build, fabricated proof/math, legal breach | Verify truth **and** severity. Real `P0`s always block (unless user/`SECURITY.md` explicitly accepts)              |
| **`P1`** | `REVISE`         | Material defect or broken contract             | Reachable bug, broken API/CLI/UX/a11y contract, reliability/perf flaw, dropped scope, major clarity/structure gap            | Verify in live files. Fix cheap real `P1`s, balance collisions by risk and tenets, or reject/downgrade with reason |
| **`P2`** | `PASS`           | Non-blocking improvement or cleanup            | Dead code/prose, secondary edge case, minor perf/ergonomics/maintainability gap                                              | Apply cheap, safe fixes in one pass without re-review. Defer the rest silently or to `## Suggestions`              |

Unreadable or missing primary review targets also emit `BLOCK` (fail closed), and reviewers omit nits with no `P3` tier.

## Five Tenets & Reviewer Map

Never let simplicity weaken security, solidity, or factual truth. Role lenses are defined in [SKILL.md](../SKILL.md#core-roles).

- **Simple**: `project`, `design`, `code`, `human`, `uiux`.
- **Secure**: `security`.
- **Solid**: `code`, `design`, `project`.
- **Supportive**: `human`, `visuals`, `uiux`, `design`.
- **Skeptical**: `factcheck`, `code`, `security`.

## Coordinator Arbitration Rules

### Verification and P0 gating

- **Verify returns live**: Treat returns as hypotheses, re-read `loc:` in live files, and drop fabricated, linter-cleared, or out-of-scope findings.
- **Check P0 calibration**: Downgrade an over-calibrated lens-local `P0` with no severe harm to `P1` with a 1-line rationale in the closing caveat line of `## Explain`.
- **Protect real P0s**: Never downgrade genuine security, leak, data-loss, or fabrication `P0`s.

### Resolving conflicts

- **Conflicting `P1`s**: Seek a minimal both-and fix first, let higher project risk win when clear, or escalate genuine collisions under `## Decisions`.
- **Rigor vs brevity**: Never compress details into dense jargon when `fmind-review-human` collides with `fmind-review-design` or `fmind-review-factcheck`.
- **Two-layer disclosure**: Keep the main surface crisp and short, moving caveats, formulas, and source ledgers to speaker notes, a closing technical section, a thread reply, or a linked doc.
- **Arguable `P1`s**: Fix when cheap and reversible, or reject/defer explicitly under `## Decisions` or `## Suggestions` with a 1-line rationale.

### Round 2 and overrides

- **Fresh Round 2**: Launch a fresh blocking reviewer (`invoke_subagent`, never `send_message`) scoped strictly to the fix diff without re-blocking adjudicated overrides or re-reviewing `P2`/`DELETIONS`.
- **Log overrides lightly**: Note downgraded or deferred verified `P1`s in the closing caveat line of `## Explain` or `## Decisions`, and add a `Trade-Offs` table only when `>= 2` reviewers collide.

```markdown
| Finding            | Lenses                   | Risk / Tenets         | Resolution                                 |
| ------------------ | ------------------------ | --------------------- | ------------------------------------------ |
| <id / short issue> | `<lens A>` vs `<lens B>` | `<risk tier / tenet>` | `<fixed / both-and / deferred with rule:>` |
```
