# Authoring Zero-Hallucination Reviewer Supagents

Static reviewer `supagents` load with clean context (`excludeDefaultComponents: true`, `inheritCustomizations: false`) and **no progressive disclosure**: the full compiled body runs on turn 1 across every host.

## Core Design Laws

1. **Orthogonal Postures + Skill-as-Rubric**:
   - Keep global `fmind-review-*` roles minimal (`7` to `8` distinct adversarial postures or permission tiers).
   - Never mirror language or tool skills into duplicate global supagents; pass the canonical `SKILL.md` or reference path at invocation time instead.
   - Keep project-local roles additive (`<org>-review-*` domain specialists or `<org>-persona-*` stakeholders) without duplicating global lenses, and surface-gate multi-surface postures (`visuals`, `uiux`).
1. **Methods over Checklists (Fresh-Context LLM Value)**:
   - A reviewer's edge is **clean context free of producer sunk-cost bias**, not re-running deterministic linters or scanning a 30-item bug taxonomy.
   - Frame each rubric rule as an **investigative move** (reconstruct behavior cold, simulate crashes/re-runs, trace callers, mental-mutation-test tests, act as attacker or busy reader) instead of narrow keyword lists.
   - Skip mechanical formatting, typing, syntax, token counting, or SAST regex sinks owned by static gates; keep only a brief fallback cue when no gate log is supplied, and reserve numeric thresholds for non-linted bars like WCAG contrast.
   - Inherit the 3-step verification bar and stop-rule from [templates/reviewer.md](../templates/reviewer.md) (`_reviewer_base.md`): reconstruct behavior cold, require a concrete failure scenario (`conf: high` for `P0`/`BLOCK`), treat clean `VERDICT: PASS` as success, and cap `P2` at `2` items.
1. **Self-Contained, Pragmatic Rules**: never write `"Distills <Book / Standard>"`. State self-contained investigative moves and clear defect bars scaled to surface and risk so enterprise ceremony never misfires on scripts or prototypes.
1. **Three-Tier Independence**:
   - _Workstation (`dot/`, `AGENTS.md`, `skills/`)_: owns personal defaults, builder tools (`uv`, `ruff`, `dprint`, `Zensical`), and domain checklists.
   - _Global `fmind-review-*` (`dot_agents/supagents/`)_: encodes stack-independent adversarial postures. Never hardcode personal dotfiles (`~/.agents/DESIGN.md`), workstation linters, or host tool names (`search_web`, `manage_task`).
   - _Project Overrides & Personas_: local `AGENTS.md`/`DESIGN.md`/`SECURITY.md`, supplied skill references, and `<org>-review-*` override defaults without weakening read-only/security bounds, suppressing `P0`/`P1`, or altering `Output Contract`.
1. **Tiered Least Privilege & Fail-Closed Contract**:
   - Hard-block shell, MCPs (`inheritMcp: false`), workspace inheritance (`inheritCustomizations: false`), edits, and delegation; coordinators pre-capture gates, manifests, and renders into `$render_dir`.
   - Share host permissions and `Output Contract` via `_reviewer_base.md`, `_reviewer.md`, and `_reviewer_web.md` (see [cross-harness-agents](../../agent-harnesses/references/cross-harness-agents.md#permission-limits) for model routing and headless `agy --model` flags).
   - Reserve `BLOCK` for `P0` and unreadable primary targets (`P1` -> `REVISE`), and enforce secret redaction, SSRF/privacy bounds, and bans on remote images, background task-control tools (`send_input`/`kill`), and non-caller messaging in `Output Contract`.

## Grounded Research Workflow

Use **authoritative primary sources only** (official docs, IETF/W3C/WCAG/OWASP/NIST/SPDX specs, peer-reviewed papers):

1. **Model-delta filter**: drop textbook basics and linter traps; keep semantic blind spots, producer-bias traps, silent failure modes, and concrete pass/fail thresholds.
1. **URL-free compiled prompts**: verify against primary docs during authoring, and never inline URLs, HTML tags, or `## Sources` walls.

## Canonical 4-Block Blueprint (`~35`-`75` Lines, `< 7,000` Body Chars)

Use [templates/reviewer.md](../templates/reviewer.md) for standalone repos. In partial-based repos, omit frontmatter overrides unless raising `AGY.model: inherit` on high-stakes roles (`description` `40`-`190` chars, picking `_reviewer` or `_reviewer_web`):

```yaml
---
extends: _reviewer
name: org-review-role
description: Audit <domain> for <specific defects, contracts, and edge cases>.
---
```

Author four blocks before inherited `## Output Contract` (`SUMMARY: [<surface/scale>] <risk, outcome>`):

1. **H1 Persona & Surface/Scale Gate (`1` paragraph)**: open with a broad, calm H1 persona (`External` or `Independent <Domain> Auditor`/`Critic`, reserving `Skeptical` for attacker lenses), avoiding hostile adjectives or narrow labels (`On-Call`).
   - Name who pays if this fails, contrast static gates vs this lens, scope artifacts, and set surface/scale classification.
1. **`## Audit Rubric` (`4`-`5` investigative moves, ~35-55w each)**: write active reasoning moves (_how to probe or break the artifact_) plus broad failure classes (`Flag ...`). Avoid 20-keyword laundry lists, `CAPS`/`MUST`, or `!`.
1. **`## Do Not Flag` (`2`-`3` bullets)**: conditional linter cue, scale exemptions, and symmetric exclusions for sibling pairs (`code`/`design`, `code`/`security`, `human`/`visuals`, `visuals`/`uiux`, `human`/`factcheck`).
1. **`**Calibration**:` (`1` line)**: `P0`/`P1`/`P2` thresholds aligned to [balancing](balancing.md#canonical-severity-scale) (omit nits), mapping every defect class to `## Audit Rubric` rules.

## Pre-Delivery Meta-Audit

Build, clean, and check per [SKILL.md](../SKILL.md#author-compile--calibrate), audit with `fmind-review-design` passing this guide as rubric, and calibrate per [calibration](calibration.md).
