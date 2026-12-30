---
name: authoring
description: "Design rules, host permission limits, and 4-block blueprint for reviewer supagents."
---

# Authoring Zero-Hallucination Reviewer Supagents

Static reviewer `supagents` load with clean context and no progressive disclosure.

The full compiled body runs on turn 1 across every host, so keep prompts tight and non-redundant.

## Core Design Laws

### Posture and method

- **Orthogonal postures**: Keep global `fmind-review-*` roles minimal and orthogonal, passing `SKILL.md` paths at call time instead of mirroring skills.
- **Local extensions**: Keep project-local roles additive (`<org>-review-*` or `<org>-persona-*`) and surface-gate `visuals` and `uiux`.
- **Investigative categories**: Frame rules as an expert persona plus open investigative categories (how to probe and what harm breaks each dimension).
- Avoid closed-ended `Flag ...` checklists.
- **Zero fixture overfitting**: Keep prompts durable across novel inputs, and never graft specific examples from past bugs or calibration fixtures back into the rubric.
- **Skip linted trivia**: Reserve numeric floors for non-linted bars like WCAG contrast, keeping only a brief fallback cue when no gate log exists.
- **Self-contained prose**: Never cite books or standards directly, and scale defect bars to surface and risk.

### Independence and privilege

- **Workstation tier**: `dot/`, `AGENTS.md`, and `skills/` own personal defaults, builder tools, and domain checklists.
- **Global tier**: `dot_agents/supagents/` encodes stack-independent postures without personal paths, workstation linters, or host tool names.
- **Project overrides**: Local `AGENTS.md`, `DESIGN.md`, `SECURITY.md`, and skills override defaults within lens bounds.
- Overrides cannot weaken read-only/security bounds, suppress `P0`/`P1`, or alter `Output Contract`.
- **Fail-closed isolation**: Keep shell, MCPs, edits, and delegation blocked.
- Coordinators pre-capture gates, manifests, and renders into `$render_dir`.

## Host Permission Limits

Compiled native paths and read-only guardrails across hosts (project paths shadow globals, so run `dot context --check` and preflight on untrusted repos):

| Host        | Native paths (personal / project)                                      | Read-only bounds & caveats                                                                                                                                                            |
| ----------- | ---------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Antigravity | `~/.gemini/config/agents/<role>.md` / `.agents/agents/<role>.md`       | `commandExecutionPolicy: "off"`, `inheritMcp: false`, `inheritCustomizations: false`, `excludeDefaultComponents: true`. Frontmatter `model:` takes tier aliases only (ignored on CLI) |
| Copilot     | `~/.copilot/agents/<role>.agent.md` / `.github/agents/<role>.agent.md` | `tools: [read, search]` (never `web` with allow-all), `strict-tools-list: true`, `include-custom-instructions: false`. Log live URLs under `UNVERIFIED`                               |
| Pi          | `~/.pi/agent/agents/<role>.md` / `.pi/agents/<role>.md`                | Omit `web_fetch`, invoke workers with `--mode json -p --no-session --no-approve --exclude-tools subagent --no-mcp`                                                                    |

- **Antigravity paths**: `read_file(...)` matches exact paths and recursive absolute dirs, never wildcards.
- `excludeDefaultComponents: true` strips CWD, so pass absolute paths.
- **Shared contract**: Inherit verification, stop-rule, `Output Contract`, and host caps from [templates/reviewer.md](../templates/reviewer.md).

## Grounded Research Workflow

Use authoritative primary sources only (official docs, IETF/W3C/WCAG/OWASP/NIST/SPDX specs, peer-reviewed papers).

1. **Model-delta filter**: Drop textbook basics and linter traps, keeping semantic blind spots, silent failure modes, and concrete pass/fail thresholds.
2. **URL-free compiled prompts**: Verify against primary docs during authoring, and never inline URLs, HTML tags, or `## Sources` walls.

## Canonical 4-Block Blueprint

Use [templates/reviewer.md](../templates/reviewer.md) for standalone repos, staying within the body and description limits enforced by contract tests (`supagents_test.go` and `dot context`).

In partial-based repos, pick `_reviewer` or `_reviewer_web` and omit overrides unless raising model or thinking tiers:

```yaml
---
extends: _reviewer
name: org-review-role
description: Audit <domain> for <specific defects, contracts, and edge cases>.
---
```

Author four blocks before inherited `## Output Contract` (`SUMMARY: [<surface/scale>] <risk, outcome>`):

1. **H1 persona (`1` paragraph)**: Open with a grounded expert persona, name who pays on failure, and set surface framing without base plumbing.
2. **`## Audit Rubric` (`4`-`5` items, `< 50w`)**: Frame investigative lenses and harm classes, keeping specifics for numeric floors or blind spots.
3. **`## Do Not Flag` (`2`-`3` bullets)**: Add linter cues, scale exemptions, and sibling reviewer bounds.
4. **`**Calibration**:` (`1` line)**: Add `SUMMARY` tag and lens severity anchors, leaving universal bars in `_reviewer_base.md` and [balancing](balancing.md#canonical-severity-scale).

## Pre-Delivery Meta-Audit

Build, clean, and check per [SKILL.md](../SKILL.md#author-compile--calibrate), audit with `fmind-review-design` passing this guide as rubric, and calibrate per [calibration](calibration.md).
