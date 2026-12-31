---
name: authoring
description: "Apply design rules, host permission limits, 4-block blueprint, and seeded-defect calibration for reviewer supagents."
---

# Authoring & Calibrating Reviewer Supagents

Static reviewer `supagents` load with clean context and no progressive disclosure.

The full compiled body runs on turn 1 across every host, so keep prompts tight and non-redundant.

## Core design laws

### Posture and method

- **Orthogonal postures**: Keep global `fmind-review-*` roles minimal and orthogonal, passing `SKILL.md` paths at call time instead of mirroring skills.
- **Local extensions**: Keep project-local roles additive (`<org>-review-*` or `<org>-persona-*`) and surface-gate `visuals` and `uiux`.
- **Investigative categories**: Frame rules as an expert persona plus open investigative categories (how to probe and what harm breaks each dimension), avoiding closed-ended `Flag ...` checklists.
- **Zero fixture overfitting**: Keep prompts durable across novel inputs, never grafting specific past bugs or calibration fixtures back into the rubric.
- **Primary-source grounding**: Ground rules in authoritative primary specs (official docs, IETF, W3C, WCAG, OWASP, NIST, SPDX) while keeping compiled prompts URL-free without citing books or standards.
- **Model-delta focus**: Drop textbook basics and linted trivia, reserving numeric floors for non-linted bars like WCAG contrast.

### Independence and privilege

- **Tier boundaries**: `dot/`, `AGENTS.md`, and `skills/` own personal defaults and domain checklists, while `dot_agents/supagents/` encodes stack-independent postures without personal paths, workstation linters, or host tool names.
- **Project overrides**: Local `AGENTS.md`, `DESIGN.md`, `SECURITY.md`, and skills override defaults within lens bounds, never weakening read-only/security bounds, suppressing `P0`/`P1`, or altering `Output Contract`.
- **Fail-closed isolation**: Keep shell, MCPs, edits, and delegation blocked, pre-capturing gates, manifests, and renders into `$render_dir`.

## Host permission limits

Compiled native paths and read-only guardrails across hosts (runtime headless flags live in [headless-review](headless-review.md), and project paths shadow globals so run `dot context --check` on untrusted repos):

| Host        | Native paths (personal / project)                                      | Read-only bounds & caveats                                                                                             |
| ----------- | ---------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------- |
| Antigravity | `~/.gemini/config/agents/<role>.md` / `.agents/agents/<role>.md`       | `commandExecutionPolicy: "off"`, `inheritMcp: false`, `inheritCustomizations: false`, `excludeDefaultComponents: true` |
| Copilot     | `~/.copilot/agents/<role>.agent.md` / `.github/agents/<role>.agent.md` | `tools: [read, search]` (never `web` with allow-all), `strict-tools-list: true`, `include-custom-instructions: false`  |
| Pi          | `~/.pi/agent/agents/<role>.md` / `.pi/agents/<role>.md`                | Omit `web_fetch` and isolate headless workers per [headless-review](headless-review.md)                                |

- **Antigravity paths**: `read_file(...)` matches exact paths and recursive absolute dirs (never wildcards), and `excludeDefaultComponents: true` strips CWD so pass absolute paths.
- **Shared contract**: Inherit verification, stop-rule, `Output Contract`, and host caps from [templates/reviewer.md](../templates/reviewer.md).

## Canonical 4-block blueprint

Use [templates/reviewer.md](../templates/reviewer.md) for standalone repos, staying within contract test limits (`supagents_test.go` and `dot context`).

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
1. **`## Audit Rubric` (`4`-`5` items, `< 50w`)**: Frame investigative lenses and harm classes, keeping specifics for numeric floors or blind spots.
1. **`## Do Not Flag` (`2`-`3` bullets)**: Add linter cues, scale exemptions, and sibling reviewer bounds.
1. **`**Calibration**:` (`1` line)**: Add `SUMMARY` tag and lens severity anchors, leaving universal bars in `_reviewer_base.md` and [balancing](balancing.md#canonical-severity-scale).

## Seeded-defect calibration

Run an on-demand single calibration pass (scoped to the edited role after `mise run apply` or `supagents build`) when changing rubrics or adding roles, placing synthetic fixtures in a clean `/var/tmp` directory (never customer data):

1. **Seeded defects**: Plant linter-clean semantic flaws matching the role's lens and verify `BLOCK` (`P0`) or `REVISE` (`P1`) with accurate `loc:` and `rule: Rubric #<N>`.
1. **Clean control**: Fix those flaws cleanly (including `## Do Not Flag` edge cases) and verify `PASS` with `findings: []` (add false-positive classes to `## Do Not Flag` rather than bloating disclaimers).
1. **Unreadable target**: Pass a missing absolute path (`$sandbox/does_not_exist.py`) and verify `VERDICT: BLOCK`.

In `fmind/dot`, canonical fixtures live in `dot/tests/workstation/testdata/calibrate_supagents_cases.json`:

```bash
go -C dot test -race -count=1 -tags live -timeout 5m ./tests/workstation -run TestSupagentLiveCalibration/<role>
```

For standalone repos, `cd` into the `/var/tmp` fixture directory (copying any project-local `.agents/agents/<role>.md` into it if needed).

Run the `agy --json-schema` invocation and fail-closed exit checks in [headless-review](headless-review.md) with `--settings '{"allowNonWorkspaceAccess":false}'`, confirming zero writes to the fixture directory.
