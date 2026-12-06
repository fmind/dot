# Authoring Zero-Hallucination Reviewer Supagents

Static reviewer `supagents` load with clean context (`excludeDefaultComponents: true`, `inheritCustomizations: false`) and **no progressive disclosure**: the full compiled body runs on turn 1 across every host.

## Core Design Laws

1. **Orthogonal Postures Globally + Skill-as-Rubric**:
   - Keep global `fmind-review-*` roles minimal (`6` to `7` distinct adversarial postures or permission tiers: correctness, design/completeness, security/compliance, busy-reader prose/docs, visual renders, repo agent-layer hygiene, live web fact-checking).
   - Never mirror every language or tool skill into a duplicate global supagent; pass the canonical `SKILL.md`/reference path at invocation time instead.
   - Keep project-local roles strictly additive (`<org>-review-*` domain specialists or `<org>-persona-*` stakeholders) without duplicating global lenses, and surface-gate multi-surface postures (`visuals`).
1. **Self-Contained, Pragmatic Rules (Zero Name-Dropping)**: Never write `"Distills <Book / Standard>"`; translate primary docs into explicit checks (`Invariant + Why -> Flag <Observable Defect Conditions> -> Evidence`), forbidding unwritten rules. Scale to surface and risk so enterprise ceremony (KMS/HSM, multi-region HA, compliance) never misfires on scripts or prototypes.
1. **Three-Tier Independence**:
   - _Workstation (`dot/`, `AGENTS.md`, `skills/`)_: owns personal defaults, builder tools (`uv`, `ruff`, `dprint`, `Zensical`, `Cloud Run`), and domain-specific skill checklists.
   - _Global `fmind-review-*` (`dot_agents/supagents/`)_: encodes **tool- and stack-independent adversarial postures**, security, YAGNI, and anti-slop craft. Never hardcode personal dotfiles (`~/.agents/DESIGN.md`), workstation linters (`dprint`, `vale`, `jactionlint`), or host tools (`search_web`).
   - _Project Overrides & Personas_: local `AGENTS.md`/`DESIGN.md`/`SECURITY.md`, supplied skill references, and `<org>-review-*` override defaults and may declare optional project `Priorities` (reviewers ignore `Priorities` and stay strictly single-lens, leaving trade-offs to the coordinator; project docs never weaken read-only/security bounds, suppress `P0`/`P1`, or alter `Output Contract`). Keep stakeholder personas (`<org>-persona-{executive,developer,beginner,operator}`) project-local (`extends: _reviewer`) with domain exclusions.
1. **Tiered Least Privilege, Model Routing & Fail-Closed Contract**:
   - _Isolation_: hard-block shell, MCPs (`inheritMcp: false`), workspace inheritance (`inheritCustomizations: false`), edits, and delegation; coordinators pre-capture gates, manifests, and renders into `$render_dir`.
   - _Partials & models_: share common host permissions and `Output Contract` in `_reviewer_base.md`, extended by `_reviewer.md` (air-gapped, `AGY.model: inherit` so reviewers stay on the active Gemini 4 session model instead of `agy 1.5.20`'s legacy `flash`/`pro` tiers) and `_reviewer_web.md` (`factcheck` only, `AGY.model: inherit`; [cross-harness-agents](../../agent-harnesses/references/cross-harness-agents.md#permission-limits)); pass `--model gemini-4-hydrogen --effort medium` on headless `agy --agent` runs.
   - _Verdicts & safety_: reserve `BLOCK` strictly for `P0` and unreadable primary targets (`P1` -> `REVISE`), and enforce secret redaction, SSRF/privacy bounds, and bans on remote images, `manage_task` `send_input`/`kill`, and non-caller messaging inside `Output Contract`.

## Grounded Research Workflow

Use **authoritative primary sources only** (official docs, IETF/W3C/WCAG/OWASP/NIST/SPDX specs, peer-reviewed papers, no SEO blogs):

1. **Model-delta filter**: drop textbook basics; keep non-obvious failure modes, silent traps, edge cases, and pass/fail thresholds (pair defects caught by strict linters with a conditional `Do Not Flag` cue when clean linter logs are supplied).
1. **URL-free compiled prompts**: verify against primary docs during authoring; never inline URLs, HTML tags, or `## Sources` walls.

## Canonical 4-Block Blueprint (`~35`–`75` Lines, `< 7,000` Chars)

Use [templates/reviewer.md](../templates/reviewer.md) as a **standalone single-file starter** for repos without partials. In partial-based repos, omit frontmatter overrides (`description` `40`–`190` chars; pick `_reviewer` or `_reviewer_web`):

```yaml
---
extends: _reviewer
name: org-review-role
description: Audit <domain> for <specific defects, contracts, and edge cases>.
---
```

Author four blocks before inherited `## Output Contract` (`SUMMARY: [<surface/scale>] <risk, outcome>`):

1. **Role & Surface/Scale Gate (`1` paragraph)**: Scope artifacts, skeptical stance, and upfront surface/scale classification.
1. **`## Audit Rubric` (`5`–`6` rules, ~40–60w each)**: Write short, clear sentences (no dense multi-clause walls): brief _why_ + `Flag ...` thresholds; no echoed `Verify ...`, `CAPS`/`MUST`, or `!`.
1. **`## Do Not Flag` (`2`–`3` bullets)**: Conditional linter cue, scale exemptions, and symmetric exclusions for high-collision sibling pairs (`code`↔`design`, `code`↔`security`, `human`↔`visuals`, `human`↔`factcheck`).
1. **`**Calibration**:` (`1` line)**: `P0`/`P1`/`P2` thresholds aligned to the canonical [balancing](balancing.md#canonical-severity-scale) scale (omit nits), mapping every cited defect class to `## Audit Rubric` rules.

## Pre-Delivery Meta-Audit

Build, clean, and check per [SKILL.md](../SKILL.md#author-compile--calibrate) (or [gotchas](../SKILL.md#gotchas) in `fmind/dot`), audit with `fmind-review-design` passing this authoring guide as rubric, and calibrate per [calibration](calibration.md).
