---
name: subagent
description: "Author, compile, calibrate, and run read-only adversarial reviewer subagents (supagents or host roles)."
---

# Adversarial Reviewer Subagents

Keep producers dynamic (built-in subagents plus skills) and encode gates as static, read-only reviewer `supagents` ([repo](https://github.com/fmind/supagents)).

Pass active skill paths at invocation (Skill-as-Rubric), and arbitrate findings via [balancing](references/balancing.md).

## Triggering & coordinator loop

### 1. Skip routine edits (`Tier 0`)

- Use supagents strictly for final review after you finish thinking, designing, or coding, never for coding or early exploratory passes.
- Skip reviewers on routine local edits, tested refactors, and short replies.
- Reserve them for explicit asks, PR/release gates, or untrusted security, architecture, or publish boundaries.

### 2. Preflight and invoke (`Tier 1`-`3`)

- Run gates, tests, and renders first, passing explicit `git diff` plus changed-file paths as primary targets per [headless-review](references/headless-review.md).
- **Tier 1 (`1`)**: One matching role. **Tier 2 (`2`)**: `code` + `security`, `code` + `design`, or `human` + `factcheck`.
- **Tier 3 (`3`-`4`)**: `code` + `security` + `design` (plus `project`) strictly on release gates, major architecture shifts, or high-risk security boundaries (skip Tier 3 on routine alignment sweeps).
- Host caps and `--model` overrides live in [authoring](references/authoring.md#host-permission-limits) and [headless-review](references/headless-review.md).

### 3. Triage and ratchet

- Verify `loc:` live, fix `P0`s (`BLOCK`), arbitrate `P1`s (`REVISE`), apply quick `P2`/`DELETIONS` once, and cap at `2` rounds.
- Run Round 2 in a fresh subagent (`invoke_subagent`, never `send_message`) on the fix diff only.
- Promote `>= 2` recurring defects per [lesson-learned](../skillify/references/lesson-learned.md).

## Author, compile & calibrate

Follow [authoring](references/authoring.md) (including [calibration](references/authoring.md#seeded-defect-calibration)) and [template](templates/reviewer.md), auditing new roles or major rewrites with `fmind-review-design`.

```bash
supagents build --strict --scope project && supagents clean --scope project --no-input && supagents check --strict --scope project
```

## Core roles

- Active roles, model tiers, and partials live in `dot_agents/supagents/` (default fast tier, stepping up model and thinking on high-stakes roles).

## Gotchas

- **Startup snapshot**: `agy` snapshots compiled agents on start, so run `mise run apply` (or `supagents build`) before verifying edits in fresh runs (`go -C dot test -tags live ./tests/workstation -run TestSupagentLiveCalibration/<role>`).
- **Retired roles**: When deleting `dot_agents/supagents/fmind-review-*.md`, add `.agents/supagents/<file>` to `.chezmoiremove` so apply removes the target.

## Task guides

<!-- guides:start -->

- [authoring](references/authoring.md): Apply design rules, host permission limits, 4-block blueprint, and seeded-defect calibration for reviewer supagents.
- [balancing](references/balancing.md): Apply severity scale, tenet balancing, and coordinator arbitration rules.
- [headless-review](references/headless-review.md): Run structured headless reviews across agy, pi, and copilot with JSON schema and fail-closed exit checks.

<!-- guides:end -->

## Documentation

- [humanize](../humanize/SKILL.md)
