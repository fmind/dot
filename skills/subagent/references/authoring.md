# Authoring Zero-Hallucination Reviewer Supagents

Static reviewer `supagents` load with clean context (`excludeDefaultComponents: true`, `inheritCustomizations: false`) and no progressive disclosure.

The full compiled body runs on turn 1 across every host, so keep prompts tight and non-redundant.

## Core Design Laws

### Posture and method

- **Orthogonal postures**: Keep global `fmind-review-*` roles minimal (`7` to `8` distinct lenses or permission tiers).
- **Skill-as-Rubric**: Pass canonical `SKILL.md` paths at invocation time instead of mirroring language or tool skills into duplicate global supagents.
- **Local extensions**: Keep project-local roles additive (`<org>-review-*` or `<org>-persona-*`) and surface-gate multi-surface postures (`visuals`, `uiux`).
- **Investigative moves**: Frame each rule as an active move (reconstruct cold, simulate crashes, trace callers, mental-mutate tests) rather than a keyword checklist.
- **Skip linted trivia**: Reserve numeric thresholds for non-linted bars like WCAG contrast, keeping only a brief fallback cue when no gate log is supplied.
- **Self-contained prose**: Never write `"Distills <Book / Standard>"`, and scale defect bars to surface and risk.

### Independence and privilege

- **Workstation tier**: `dot/`, `AGENTS.md`, and `skills/` own personal defaults, builder tools, and domain checklists.
- **Global tier**: `dot_agents/supagents/` encodes stack-independent postures without personal paths, workstation linters, or host tool names.
- **Project overrides**: Local `AGENTS.md`, `DESIGN.md`, `SECURITY.md`, and supplied skills override defaults without weakening read-only/security bounds, suppressing `P0`/`P1`, or altering `Output Contract`.
- **Shared contract**: Inherit the 3-step verification bar, stop-rule, `Output Contract`, and host caps from [templates/reviewer.md](../templates/reviewer.md) (`_reviewer_base.md`) and [cross-harness-agents](../../agent-harnesses/references/cross-harness-agents.md#permission-limits).
- **Fail-closed isolation**: Keep shell, MCPs (`inheritMcp: false`), edits, and delegation blocked, with coordinators pre-capturing gates, manifests, and renders into `$render_dir`.

## Grounded Research Workflow

Use authoritative primary sources only (official docs, IETF/W3C/WCAG/OWASP/NIST/SPDX specs, peer-reviewed papers).

1. **Model-delta filter**: Drop textbook basics and linter traps, keeping semantic blind spots, silent failure modes, and concrete pass/fail thresholds.
2. **URL-free compiled prompts**: Verify against primary docs during authoring, and never inline URLs, HTML tags, or `## Sources` walls.

## Canonical 4-Block Blueprint (`~35`-`75` Lines, `< 7,000` Body Chars)

Use [templates/reviewer.md](../templates/reviewer.md) for standalone repos.

In partial-based repos, pick `_reviewer` or `_reviewer_web` (`description` targeting `40`-`190` chars, hard-capped `<= 200` in `fmind/dot`) and omit frontmatter overrides unless raising `AGY.model: inherit` on high-stakes roles:

```yaml
---
extends: _reviewer
name: org-review-role
description: Audit <domain> for <specific defects, contracts, and edge cases>.
---
```

Author four blocks before inherited `## Output Contract` (`SUMMARY: [<surface/scale>] <risk, outcome>`):

1. **H1 persona and gate (`1` paragraph)**: Open with a calm H1 persona (`External` or `Independent <Domain> Auditor`, reserving `Skeptical` for attacker lenses), name who pays on failure, scope artifacts, and set surface/scale classification.
2. **`## Audit Rubric` (`4`-`5` moves, ~35-55w each)**: Write active reasoning moves plus broad failure classes (`Flag ...`), avoiding keyword laundry lists, `CAPS`/`MUST`, or `!`.
3. **`## Do Not Flag` (`2`-`3` bullets)**: Add conditional linter cues, scale exemptions, and symmetric exclusions for sibling pairs (`code`/`design`, `code`/`security`, `human`/`visuals`, `visuals`/`uiux`, `human`/`factcheck`).
4. **`**Calibration**:` (`1` line)**: Align `P0`/`P1`/`P2` thresholds to [balancing](balancing.md#canonical-severity-scale) (omit nits), mapping each defect class to `## Audit Rubric` rules.

## Pre-Delivery Meta-Audit

Build, clean, and check per [SKILL.md](../SKILL.md#author-compile--calibrate), audit with `fmind-review-design` passing this guide as rubric, and calibrate per [calibration](calibration.md).
