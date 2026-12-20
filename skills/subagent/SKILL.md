---
name: subagent
description: "Author, compile, calibrate, and run read-only adversarial reviewer subagents (supagents or host roles)."
---

# Adversarial Reviewer Subagents

Keep producers dynamic (built-in subagents plus skills) and domain rules in `skills/`, encoding quality gates as 8 static, clean-context, read-only reviewer `supagents` (`code`, `design`, `security`, `human`, `visuals`, `uiux`, `project`, and web-enabled `factcheck`, detailed in [roles](references/roles.md)) rather than 1:1 skill mirrors.

Pass active skill paths at invocation time (Skill-as-Rubric), or add project-local `<org>-review-*` roles only for standing personas.

Project `AGENTS.md`, `DESIGN.md`, and `SECURITY.md` override defaults without weakening security or `Output Contract`, and the coordinator arbitrates via [balancing](references/balancing.md).

## Triggering & Coordinator Loop

### 1. Skip routine changes (`Tier 0`)

- Skip reviewers on routine local edits, tested refactors, and short 1:1 replies.
- Reserve reviewers for explicit asks, PR or release gates, or untrusted security, architecture, or external-publish boundaries.

### 2. Preflight and bundle evidence

- Run `dot context --check` (catch local shadowing) plus linters, tests, scanners, and renders first.
- Pass a pre-generated `git diff` (or numbered excerpts, because `agy 1.6.1+` `read_file` omits `<line>:` prefixes by default), file manifest, gate logs, and active skill paths so `read_file`-only reviewers never crawl blind.
- Bundle frozen evidence in a temp dir for headless or untrusted runs ([headless-review](../agent-harnesses/references/headless-review/GUIDE.md)).

```bash
dot context --check
```

### 3. Invoke reviewers (`Tier 1` to `Tier 2`)

- **Tier 1 (`1` role)**: Run `code` (`inherit`) or `human`/`visuals`/`uiux`/`project` (`flash`) with diff or target paths and active skills.
- **Tier 2 (`2` roles cap)**: Run `code` + `security` on whole-repo sweeps, adding `design` for refactors or `factcheck` for external claims (sanitized extracts in `/var/tmp` on secret-bearing repos).
- Switch follow-ups to diff-only (`git diff <base>`).
- On headless `agy --agent`, pass `--model gemini-helium-medium` (`-high`) for routine or Round-2 runs and `--model gemini-4-neon-high` (`-xhigh`) for `security` and major releases.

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

## Gotchas

- **Startup snapshot**: `agy` snapshots custom agents at startup, so test edits in a fresh or headless session (`mise run test:supagents:live`).
- **Retired global roles**: In `fmind/dot`, removing a `dot_agents/supagents/fmind-review-*.md` file lets `dot sync` prune `~/.agents/supagents/` and run `supagents clean --global` automatically.

## Documentation

- [Roles](references/roles.md)
- [Authoring](references/authoring.md)
- [Balancing](references/balancing.md)
- [Calibration](references/calibration.md)
- [Template](templates/reviewer.md)
- [agent-supagents](https://github.com/fmind/agent-supagents)
- Companion skills: [full-review](../full-review/SKILL.md), [humanize](../humanize/SKILL.md), [cross-harness-agents](../agent-harnesses/references/cross-harness-agents.md), [headless-review](../agent-harnesses/references/headless-review/GUIDE.md).
