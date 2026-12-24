---
name: subagent
description: "Author, compile, calibrate, and run read-only adversarial reviewer subagents (supagents or host roles)."
---

# Adversarial Reviewer Subagents

Keep producers dynamic (built-in subagents plus skills) and rules in `skills/`, encoding gates as 8 static, read-only reviewer `supagents`.

Pass active skill paths at invocation (Skill-as-Rubric). Project `AGENTS.md`, `DESIGN.md`, and `SECURITY.md` override defaults without weakening security, and the coordinator arbitrates via [balancing](references/balancing.md).

## Triggering & Coordinator Loop

### 1. Skip routine changes (`Tier 0`)

- Skip reviewers on routine local edits, tested refactors, and short 1:1 replies.
- Reserve reviewers for explicit asks, PR or release gates, or untrusted security, architecture, or external-publish boundaries.

### 2. Preflight and bundle evidence

- Run `dot context --check`, linters, tests, scanners, and renders first.
- Pass a pre-generated `git diff` (or numbered excerpts since `read_file` omits line numbers) and a compact tracked file manifest (`git ls-files` or targeted listing).
- Name explicit present root docs (`AGENTS.md`, `DESIGN.md`, `SECURITY.md`, or `none`), logs, and skills, using `dot review` for headless runs ([headless-review](../agent-harnesses/references/headless-review/GUIDE.md)).

### 3. Invoke reviewers (`Tier 1` to `Tier 3`)

- **Tier 1 (`1` role)**: Run one matching role from the table below on focused diffs with target paths and skills.
- **Tier 2 (`2` roles)**: Pair two roles on higher-risk diffs or PRs (`code` + `security`, `code` + `design` for refactors, or `human` + `factcheck` for external claims).
- **Tier 3 (`3` to `4` roles)**: Run `code` + `security` + `design` and/or `project` on whole-repo sweeps and release gates.
- **Follow-ups and fast Round 2**: Keep `AGY.model: inherit` on `code`, `design`, and `security` for deep Round 1 and release gates.
- **Fast Round 2**: Pass narrow fix-diff-only prompts or run `dot review --agent <role> --model <fast-model> --effort medium` (headless `agy --agent` overrides frontmatter `model:`).
- **Headless flags**: Check [permission limits](../agent-harnesses/references/cross-harness-agents.md#permission-limits) for headless `--model` flags.

### 4. Triage and ratchet

- Verify `loc:` live, fix `P0`s (`BLOCK`), arbitrate `P1`s (`REVISE`) per [balancing](references/balancing.md), apply quick `P2`/`DELETIONS` once, and cap at `2` rounds.
- Run Round 2 in a fresh subagent (`invoke_subagent`, never `send_message`) on the fix diff only.
- Promote recurring defects (`>= 2` hits) to hard gates per [lesson-learned](../skillify/references/lesson-learned.md).

## Author, Compile & Calibrate

Follow [authoring](references/authoring.md) and [template](templates/reviewer.md), audit with `fmind-review-design`, and calibrate per [calibration](references/calibration.md).

```bash
supagents build --strict --project && supagents clean --project --no-input && supagents check --strict --project
```

## Core Roles

Global `fmind-review-*` roles inherit `_reviewer_base.md` plus `_reviewer.md` (air-gapped) or `_reviewer_web.md` (public web).

| Role                          | Model     | Lens                                                    |
| ----------------------------- | --------- | ------------------------------------------------------- |
| `code`                        | `inherit` | Logic, crash/re-run safety, callers, test theater       |
| `design`                      | `inherit` | State ownership, rollback, compatibility, YAGNI, scope  |
| `security`                    | `inherit` | Dataflow, authz/state bypasses, AI/CI bounds, privacy   |
| `human`                       | `flash`   | Stakes, signal, proof, flow, voice, audience safety     |
| `visuals`                     | `flash`   | Rendered decks, docs, charts, diagrams (CVD/legibility) |
| `uiux`                        | `flash`   | Web UI/UX (clarity, flows, craft, WCAG 2.2 AA)          |
| `project`                     | `flash`   | Lean `AGENTS.md`, governance, skills, local supagents   |
| `factcheck` (`_reviewer_web`) | `flash`   | Live URL/version checks and FinOps math                 |

## Gotchas

- **Startup snapshot**: `agy` snapshots custom agents on start, so test edits in a fresh or headless run (`go -C dot test -tags live ./tests/workstation`).
- **Retired global roles**: Deleting `dot_agents/supagents/fmind-review-*.md` prunes `~/.agents/supagents/` on apply.

## Documentation

- [supagents](https://github.com/fmind/supagents)
- [full-review](../full-review/SKILL.md)
- [humanize](../humanize/SKILL.md)
- [headless-review](../agent-harnesses/references/headless-review/GUIDE.md)
