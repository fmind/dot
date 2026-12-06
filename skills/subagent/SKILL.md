---
name: subagent
description: "Author, compile, calibrate, and run read-only adversarial reviewer subagents (supagents or host roles)."
license: MIT
metadata:
  kind: task
  author: Médéric HURIER (Fmind)
  source: github.com/fmind/dot/tree/main/skills/subagent
  created: "2026-09-09"
  updated: "2026-12-06"
---

# Adversarial Reviewer Subagents

Keep producers dynamic (built-in subagents + skills) and domain rules single-sourced in `skills/`. Encode quality gates as **8 static, clean-context, read-only reviewer `supagents`** (never 1:1 skill mirrors). Pass active `SKILL.md`/reference paths for stack checks (Skill-as-Rubric), or add project-local `<org>-review-*` roles only for standing domain personas. Project `AGENTS.md`/`DESIGN.md`/`SECURITY.md` override defaults without weakening security or `Output Contract`. Reviewers stay single-lens while the coordinator arbitrates via [balancing](references/balancing.md).

## Core Reviewer Roles

Global roles compile from a shared base partial (`_reviewer_base.md`, `AGY.model: flash` -> Gemini 4 Hydrogen High) extended by `_reviewer.md` (air-gapped, where `fmind-review-code`, `fmind-review-design`, and `fmind-review-security` override `AGY.model: inherit` to follow the parent model on logic, architecture, and trust boundaries) and `_reviewer_web.md` (`AGY.model: flash` + public web, with limits in [cross-harness-agents](../agent-harnesses/references/cross-harness-agents.md#permission-limits)):

- `fmind-review-code`: silent logic bugs, crash/re-run safety, caller fallout, test theater, sunk-cost bloat.
- `fmind-review-design`: state ownership, rollback and runbook safety, compatibility, YAGNI/`DELETIONS`, scope and doc parity.
- `fmind-review-security`: attacker dataflow past safe APIs, authz/state bypasses, AI/CI/hook bounds, secrets in motion, privacy/licenses.
- `fmind-review-human`: stakes and asks, signal and insight, skeptical objections, narrative flow, authentic voice, audience safety.
- `fmind-review-visuals`: rendered decks, docs, charts, diagrams (hierarchy, selectivity, scales, CVD, legibility).
- `fmind-review-uiux`: web UI and UX (task clarity, progressive disclosure, flows/states, visual craft, WCAG 2.2 AA).
- `fmind-review-project`: lean `AGENTS.md`, minimal governance, skills, local supagents, lanes.
- `fmind-review-factcheck` (`_reviewer_web`): live primary URL/version checks and arithmetic/FinOps math.

## Triggering & Coordinator Loop

1. **Skip (`Tier 0`)**: routine local coding edits, tested refactors, and short 1:1 replies. Keep reviewers opt-in unless triggered by an explicit review ask, PR/release readiness gate, or untrusted security, architecture, or external-publish boundary.
1. **Preflight & evidence bundle**: check `dot context --check` for local shadowing (`.agents/agents/`, `.github/agents/`, `.pi/agents/`) and run linters, tests, scanners, and renders first. Because `agy` CLI binds `read_file` only, always supply a pre-generated `git diff` plus a bounded file manifest (`git status --short` or `git ls-files`) or explicit absolute target list alongside gate logs and active skill paths (never ask a reviewer to crawl a whole repo blind). Bundle frozen evidence into a temp dir on headless or untrusted runs ([headless-review](../agent-harnesses/references/headless-review/GUIDE.md)).
1. **Invoke (`Tier 1` to `Tier 2`)**:
   - **Tier 1 (`1` role)**: run `code` (`model: inherit`) or `human`, `visuals`, `uiux`, or `project` (`model: flash` = Hydrogen High) with explicit diff, manifest, or target paths and active skills (copy external skills into `$render_dir` on headless runs).
   - **Tier 2 (`2` roles cap by default)**: on whole-repo sweeps, run `code` + `security` (both `model: inherit`, following the parent model on logic and trust boundaries). Add `design` (`model: inherit`) as a `3`rd role only for architectural changes or multi-module refactors, or `factcheck` (`model: flash`) for external claims (isolated in `/var/tmp` with sanitized extracts on secret-bearing repos). Switch follow-up reviews of the same repo to diff-only (`git diff <base>`) instead of repeating full-repo sweeps back-to-back.
   - Headless `agy --agent` strips CWD and binds `read_file` only (mapped from `view_file`), so unreadable targets fail closed (`BLOCK`). Pass `--model gemini-4-hydrogen-high` (or `-medium`) for routine and Round-2 runs, reserving `--model gemini-4-neon-high` (or `-xhigh`) for `security` and major release gates.
1. **Triage & ratchet**: verify `loc:` live, fix `P0`s (`BLOCK`), arbitrate `P1`s (`REVISE`) per [balancing](references/balancing.md), apply quick `P2`/`DELETIONS` once, and cap at `2` rounds. Always start Round 2 in a fresh subagent (`invoke_subagent`, never `send_message` to a high-context Round-1 thread) scoped strictly to the fix diff. Promote objective defects flagged `>= 2` times into hard gates, and route length/style heuristics to advisory warnings or skills ([lesson-learned](../skillify/references/lesson-learned.md)).

## Author, Compile & Calibrate

Follow [authoring](references/authoring.md) ([template](templates/reviewer.md)) to pair a broad, calm H1 persona (`External`/`Independent` over hostile or narrow labels) with `4` to `5` fresh-context investigative moves instead of linter-style keyword checklists. Then run `supagents build --strict --project && supagents clean --project --no-input && supagents check --strict --project`, audit with `fmind-review-design`, and calibrate live ([calibration](references/calibration.md)).

## Gotchas

- `agy` snapshots custom agents at startup: test edits in a fresh or headless session (`mise run test:supagents:live` in `fmind/dot`).
- In `fmind/dot`, retire removed global roles in `.chezmoiremove` before `mise run apply`.

## Documentation

- [Authoring](references/authoring.md) · [Balancing](references/balancing.md) · [Calibration](references/calibration.md) · [Template](templates/reviewer.md) · [agent-supagents](https://github.com/fmind/agent-supagents) · Companions: [full-review](../full-review/SKILL.md), [humanize](../humanize/SKILL.md), [cross-harness-agents](../agent-harnesses/references/cross-harness-agents.md), [headless-review](../agent-harnesses/references/headless-review/GUIDE.md).
