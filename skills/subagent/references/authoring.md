---
name: authoring
description: "Design rules, privilege bounds, and 4-block blueprint for reviewer supagents."
---

# Authoring Zero-Hallucination Reviewer Supagents

Static reviewer `supagents` load with clean context (`excludeDefaultComponents: true`, `inheritCustomizations: false`) and no progressive disclosure.

The full compiled body runs on turn 1 across every host, so keep prompts tight and non-redundant.

## Core Design Laws

### Posture and method

- **Orthogonal postures**: Keep global `fmind-review-*` roles minimal (`7` to `8` lenses) and pass canonical `SKILL.md` paths at call time instead of mirroring tool skills.
- **Local extensions**: Keep project-local roles additive (`<org>-review-*` or `<org>-persona-*`) and surface-gate `visuals` and `uiux`.
- **Investigative moves**: Frame rules as active moves (reconstruct cold, simulate crashes, trace callers, mutate tests) rather than checklists.
- **Skip linted trivia**: Reserve thresholds for non-linted bars like WCAG contrast, keeping only a brief fallback cue when no gate log exists.
- **Self-contained prose**: Never cite books or standards directly, and scale defect bars to surface and risk.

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

In partial-based repos, pick `_reviewer` or `_reviewer_web` (`description` targeting `40`-`190` chars, hard-capped `<= 200` in `fmind/dot`).

Omit frontmatter overrides unless raising `AGY.model: inherit` on high-stakes roles:

```yaml
---
extends: _reviewer
name: org-review-role
description: Audit <domain> for <specific defects, contracts, and edge cases>.
---
```

Author four blocks before inherited `## Output Contract` (`SUMMARY: [<surface/scale>] <risk, outcome>`):

1. **H1 persona and gate (`1` paragraph)**: Open with a calm auditor persona (reserve `Skeptical` for attacker lenses), name who pays on failure, and set scope and scale.
2. **`## Audit Rubric` (`4`-`5` moves, ~35-55w each)**: Write active moves plus broad failure classes (`Flag ...`), avoiding keyword lists, `CAPS`/`MUST`, or `!`.
3. **`## Do Not Flag` (`2`-`3` bullets)**: Add linter cues, scale exemptions, and symmetric exclusions between sibling pairs (`code`/`design`, `code`/`security`, `human`/`visuals`, `visuals`/`uiux`, `human`/`factcheck`).
4. **`**Calibration**:` (`1` line)**: Align `P0`/`P1`/`P2` thresholds to [balancing](balancing.md#canonical-severity-scale) (no nits), mapping classes to `## Audit Rubric`.

## Pre-Delivery Meta-Audit

Build, clean, and check per [SKILL.md](../SKILL.md#author-compile--calibrate), audit with `fmind-review-design` passing this guide as rubric, and calibrate per [calibration](calibration.md).
