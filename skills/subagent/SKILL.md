---
name: subagent
description: "Author, compile, calibrate, and run read-only adversarial reviewer subagents (supagents or host roles)."
---

# Adversarial Reviewer Subagents

Keep producers dynamic (built-in subagents plus skills) and rules in `skills/`, encoding gates as 8 static, read-only reviewer `supagents`.

Pass active skill paths at invocation (Skill-as-Rubric), or add project-local `<org>-review-*` roles for standing personas.

Project `AGENTS.md`, `DESIGN.md`, and `SECURITY.md` override defaults without weakening security, and the coordinator arbitrates via [balancing](references/balancing.md).

## Triggering & Coordinator Loop

### 1. Skip routine changes (`Tier 0`)

- Skip reviewers on routine local edits, tested refactors, and short 1:1 replies.
- Reserve reviewers for explicit asks, PR or release gates, or untrusted security, architecture, or external-publish boundaries.

### 2. Preflight and bundle evidence

- Run `dot context --check` plus linters, tests, scanners, and renders first.
- Pass a pre-generated `git diff` (or numbered excerpts because `read_file` omits line prefixes), manifest, logs, and active skills so reviewers never crawl blind.
- Bundle frozen evidence in a temp dir for headless or untrusted runs ([headless-review](../agent-harnesses/references/headless-review/GUIDE.md)).

```bash
dot context --check
```

### 3. Invoke reviewers (`Tier 1` to `Tier 2`)

- **Tier 1 (`1` role)**: Run `code` (`inherit`) or `human`, `visuals`, `uiux`, or `project` (`flash`) with target paths and skills.
- **Tier 2 (`2` roles cap)**: Run `code` plus `security` on sweeps, adding `design` for refactors or `factcheck` for external claims.
- **Follow-ups**: Use diff-only follow-ups, and check [permission limits](../agent-harnesses/references/cross-harness-agents.md#permission-limits) for headless `--model` flags.

### 4. Triage and ratchet

- Verify `loc:` live, fix `P0`s (`BLOCK`), arbitrate `P1`s (`REVISE`) per [balancing](references/balancing.md), apply quick `P2`/`DELETIONS` once, and cap at `2` rounds.
- Start Round 2 in a fresh subagent (`invoke_subagent`, never `send_message`) on the fix diff only.
- Promote defects flagged `>= 2` times into hard gates, and route style heuristics to advisory warnings or skills ([lesson-learned](../skillify/references/lesson-learned.md)).

## Author, Compile & Calibrate

- Follow [authoring](references/authoring.md) and [template](templates/reviewer.md) for a calm H1 persona plus `4` to `5` moves.
- Audit with `fmind-review-design`, and calibrate per [calibration](references/calibration.md).

```bash
supagents build --strict --project && supagents clean --project --no-input && supagents check --strict --project
```

## Core Roles

All `fmind-review-*` roles inherit `_reviewer_base.md` plus `_reviewer.md` (air-gapped) or `_reviewer_web.md` (public web), with host caps in [permission limits](../agent-harnesses/references/cross-harness-agents.md#permission-limits).

| Role                          | Lens                                                                |
| ----------------------------- | ------------------------------------------------------------------- |
| `code`                        | Logic, crash/re-run safety, callers, test theater, bloat            |
| `design`                      | State ownership, rollback, compatibility, YAGNI, scope              |
| `security`                    | Dataflow, authz/state bypasses, AI/CI bounds, secrets, privacy      |
| `human`                       | Stakes, signal, proof, flow, voice, audience safety                 |
| `visuals`                     | Rendered decks, docs, charts, diagrams (hierarchy, CVD, legibility) |
| `uiux`                        | Web UI/UX (clarity, flows, craft, WCAG 2.2 AA)                      |
| `project`                     | Lean `AGENTS.md`, governance, skills, local supagents, lanes        |
| `factcheck` (`_reviewer_web`) | Live URL/version checks and FinOps math                             |

## Gotchas

- **Startup snapshot**: `agy` snapshots custom agents at startup, so test edits in a fresh or headless session (`mise run test:supagents:live`).
- **Retired global roles**: Removing a `dot_agents/supagents/fmind-review-*.md` file lets `dot sync` prune `~/.agents/supagents/` automatically.

## Documentation

- [Authoring](references/authoring.md)
- [Balancing](references/balancing.md)
- [Calibration](references/calibration.md)
- [Template](templates/reviewer.md)
- [supagents](https://github.com/fmind/supagents)
- [full-review](../full-review/SKILL.md)
- [humanize](../humanize/SKILL.md)
- [cross-harness-agents](../agent-harnesses/references/cross-harness-agents.md)
- [headless-review](../agent-harnesses/references/headless-review/GUIDE.md)
