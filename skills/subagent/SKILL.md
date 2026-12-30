---
name: subagent
description: "Author, compile, calibrate, and run read-only adversarial reviewer subagents (supagents or host roles)."
---

# Adversarial Reviewer Subagents

Keep producers dynamic (built-in subagents plus skills) and encode gates as static, read-only reviewer `supagents` ([repo](https://github.com/fmind/supagents)).

Pass active skill paths at invocation (Skill-as-Rubric), and arbitrate findings via [balancing](references/balancing.md).

## Triggering & Coordinator Loop

### 1. Skip routine edits (`Tier 0`)

- Skip reviewers on routine local edits, tested refactors, and short replies.
- Reserve them for explicit asks, PR/release gates, or untrusted security, architecture, or publish boundaries.

### 2. Preflight and invoke (`Tier 1`-`3`)

- Run gates, tests, and renders first, bundling diffs, manifests, and root docs per [headless-review](references/headless-review.md).
- **Tier 1 (`1`)**: One matching role. **Tier 2 (`2`)**: `code` + `security`, `code` + `design`, or `human` + `factcheck`.
- **Tier 3 (`3`-`4`)**: `code` + `security` + `design` (plus `project`) on sweeps and release gates.
- Host caps and `--model` overrides live in [authoring](references/authoring.md#host-permission-limits) and [headless-review](references/headless-review.md).

### 3. Triage and ratchet

- Verify `loc:` live, fix `P0`s (`BLOCK`), arbitrate `P1`s (`REVISE`), apply quick `P2`/`DELETIONS` once, and cap at `2` rounds.
- Run Round 2 in a fresh subagent (`invoke_subagent`, never `send_message`) on the fix diff only.
- Promote `>= 2` recurring defects per [lesson-learned](../skillify/references/lesson-learned.md).

## Author, Compile & Calibrate

Follow [authoring](references/authoring.md), [template](templates/reviewer.md), and [calibration](references/calibration.md), auditing with `fmind-review-design`.

```bash
supagents build --strict --scope project && supagents clean --scope project --no-input && supagents check --strict --scope project
```

## Core Roles

- Active roles, model tiers, and partials live in `dot_agents/supagents/` (default fast tier, stepping up model and thinking on high-stakes roles).

## Task guides

<!-- guides:start -->

- [authoring](references/authoring.md): Design rules, host permission limits, and 4-block blueprint for reviewer supagents.
- [balancing](references/balancing.md): Severity scale, tenet balancing, and coordinator arbitration rules.
- [calibration](references/calibration.md): Seeded-defect calibration matrix and headless probes for reviewer supagents.
- [headless-review](references/headless-review.md): Structured headless reviews across agy, pi, and copilot with JSON schema and fail-closed exit checks.

<!-- guides:end -->

## Gotchas

- **Startup snapshot**: `agy` snapshots agents on start, so verify edits in fresh runs (`go -C dot test -tags live ./tests/workstation`).
- **Retired roles**: Deleting `dot_agents/supagents/fmind-review-*.md` prunes `~/.agents/supagents/` on apply.

## Documentation

- [humanize](../humanize/SKILL.md)
