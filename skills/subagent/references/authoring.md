# Authoring Zero-Hallucination Reviewer Supagents

Static reviewer `supagents` load with clean context (`excludeDefaultComponents: true`, `inheritCustomizations: false`) and **no progressive disclosure**: the full compiled body runs on turn 1 across every host.

## Core Design Laws

1. **Orthogonal Postures Globally + Skill-as-Rubric**:
   - Keep global `fmind-review-*` roles minimal (`7` to `8` distinct adversarial postures or permission tiers: correctness, design/completeness, security/compliance, busy-reader prose/docs, static visual renders, web UI/UX, repo agent-layer hygiene, live web fact-checking).
   - Never mirror every language or tool skill into a duplicate global supagent. Pass the canonical `SKILL.md`/reference path at invocation time instead.
   - Keep project-local roles strictly additive (`<org>-review-*` domain specialists or `<org>-persona-*` stakeholders) without duplicating global lenses, and surface-gate multi-surface postures (`visuals`, `uiux`).
1. **Methods over Checklists (Fresh-Context LLM-Only Value)**:
   - A reviewer supagent's superpower is **clean context free of producer sunk-cost bias** ("what I built looks great"), not re-running deterministic linters or scanning a 30-item bug taxonomy.
   - Frame each rubric rule as an **investigative move** that forces reasoning (reconstruct behavior cold, simulate crashes/re-runs, trace caller blast radius, mental-mutation-test the tests, challenge premises, act as an attacker or busy reader). Because `Output Contract` forbids unwritten rules, broad investigative moves unlock novel flaw detection while narrow keyword lists handcuff the model.
   - Never waste rubric budget on mechanical formatting, typing, syntax, token counting, or SAST regex sinks already owned by static gates (keep only a brief fallback cue when no clean gate log is supplied, and reserve hard numeric thresholds for true non-linted bars like WCAG contrast or visual legibility).
   - Enforce the 3-step verification bar and convergence stop-rule in `Output Contract`: reconstruct behavior independently (distrust producer comments/summaries), verify suspected defects against defining sources/callers/tests/renders, require a **concrete failure scenario** (`conf: high` required for `P0`/`BLOCK`), treat `VERDICT: PASS` with `FINDINGS: none` as the desired outcome on sound work, and cap `P2` at `2` high-value items (never capping `P0`/`P1`).
1. **Self-Contained, Pragmatic Rules (Zero Name-Dropping)**: Never write `"Distills <Book / Standard>"`. Translate domain principles into self-contained investigative moves and clear defect bars, forbidding unwritten rules. Scale to surface and risk so enterprise ceremony (KMS/HSM, multi-region HA, compliance) never misfires on scripts or prototypes.
1. **Three-Tier Independence**:
   - _Workstation (`dot/`, `AGENTS.md`, `skills/`)_: owns personal defaults, builder tools (`uv`, `ruff`, `dprint`, `Zensical`, `Cloud Run`), and domain-specific skill checklists.
   - _Global `fmind-review-*` (`dot_agents/supagents/`)_: encodes **tool- and stack-independent adversarial postures**, security, YAGNI, and anti-slop craft. Never hardcode personal dotfiles (`~/.agents/DESIGN.md`), workstation linters (`dprint`, `vale`, `jactionlint`), or host tools (`search_web`).
   - _Project Overrides & Personas_: local `AGENTS.md`/`DESIGN.md`/`SECURITY.md`, supplied skill references, and `<org>-review-*` override defaults. Reviewers stay strictly single-lens, leaving trade-offs to the coordinator, and project docs never weaken read-only/security bounds, suppress `P0`/`P1`, or alter `Output Contract`. Keep stakeholder personas (`<org>-persona-{executive,developer,beginner,operator}`) project-local (`extends: _reviewer`) with domain exclusions.
1. **Tiered Least Privilege, Model Routing & Fail-Closed Contract**:
   - _Isolation_: hard-block shell, MCPs (`inheritMcp: false`), workspace inheritance (`inheritCustomizations: false`), edits, and delegation. Coordinators pre-capture gates, manifests, and renders into `$render_dir`.
   - _Partials & models_: share common host permissions and `Output Contract` in `_reviewer_base.md`, extended by `_reviewer.md` (air-gapped, `AGY.model: flash` -> Gemini 4 Hydrogen High on `agy 1.5.25+`, where `fmind-review-code`, `fmind-review-design`, and `fmind-review-security` override `AGY.model: inherit` to follow the parent model on logic, architecture, and trust boundaries) and `_reviewer_web.md` (`factcheck` only, `AGY.model: flash`, see [cross-harness-agents](../../agent-harnesses/references/cross-harness-agents.md#permission-limits)). Pass `--model gemini-4-hydrogen --effort medium` (or `high`) on routine headless `agy --agent` runs and `--model gemini-4-neon-high` (or `xhigh`) on major release gates.
   - _Verdicts & safety_: reserve `BLOCK` strictly for `P0` and unreadable primary targets (`P1` -> `REVISE`), and enforce secret redaction, SSRF/privacy bounds, and bans on remote images, `manage_task` `send_input`/`kill`, and non-caller messaging inside `Output Contract`.

## Grounded Research Workflow

Use **authoritative primary sources only** (official docs, IETF/W3C/WCAG/OWASP/NIST/SPDX specs, peer-reviewed papers, no SEO blogs):

1. **Model-delta & fresh-context filter**: drop textbook basics and mechanical linter traps. Keep only semantic blind spots, producer-bias traps, silent failure modes, and concrete pass/fail thresholds (pair any fallback SAST/lint sink with a conditional `Do Not Flag` cue when clean static-gate logs are supplied).
1. **URL-free compiled prompts**: verify against primary docs during authoring, and never inline URLs, HTML tags, or `## Sources` walls.

## Canonical 4-Block Blueprint (`~35`–`75` Lines, `< 7,000` Chars)

Use [templates/reviewer.md](../templates/reviewer.md) as a **standalone single-file starter** for repos without partials. In partial-based repos, omit frontmatter overrides (`description` `40`–`190` chars, picking `_reviewer` or `_reviewer_web`):

```yaml
---
extends: _reviewer
name: org-review-role
description: Audit <domain> for <specific defects, contracts, and edge cases>.
---
```

Author four blocks before inherited `## Output Contract` (`SUMMARY: [<surface/scale>] <risk, outcome>`):

1. **H1 Persona, Role Stance & Surface/Scale Gate (`1` paragraph)**: Open with a broad, calm H1 persona (`External` or `Independent <Domain> Auditor`/`Critic`, reserving `Skeptical` for attacker-mindset lenses like security); avoid generic `Adversarial Reviewer` labels, narrow operational roles (`On-Call`), or hostile adjectives (`Hostile`, `Impatient`, `Unforgiving`) that narrow the lens or fight clean-`PASS` convergence. Then name who pays the price if this fails (1-sentence stakeholder stance), contrast what static gates already ran vs. what this lens uncovers, scope artifacts, and set upfront surface/scale classification.
1. **`## Audit Rubric` (`4`–`5` investigative moves, ~35–55w each)**: Write each rule as an active reasoning move (_how to probe or break the artifact_) plus broad failure classes (`Flag ...`). Avoid comma-separated 20-keyword laundry lists, `CAPS`/`MUST`, or `!`.
1. **`## Do Not Flag` (`2`–`3` bullets)**: Conditional linter cue, scale exemptions, and symmetric exclusions for high-collision sibling pairs (`code`↔`design`, `code`↔`security`, `human`↔`visuals`, `visuals`↔`uiux`, `human`↔`factcheck`).
1. **`**Calibration**:` (`1` line)**: `P0`/`P1`/`P2` thresholds aligned to the canonical [balancing](balancing.md#canonical-severity-scale) scale (omit nits), mapping every cited defect class to `## Audit Rubric` rules.

## Pre-Delivery Meta-Audit

Build, clean, and check per [SKILL.md](../SKILL.md#author-compile--calibrate) (or [gotchas](../SKILL.md#gotchas) in `fmind/dot`), audit with `fmind-review-design` passing this authoring guide as rubric, and calibrate per [calibration](calibration.md).
