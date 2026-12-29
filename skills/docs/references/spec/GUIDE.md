---
name: spec
description: "Write PRDs, feature briefs, Mermaid maps, and executable claim specs (pytest-claims/go-claims)."
---

# PRDs & Spec-to-Claims Loop

Author lean PRDs/feature briefs or turn informal specs into a plain-English draft, executable claims, and verified diffs.

Skip this loop on 1 to 2 day bug fixes or locked tickets (use a direct red-green-refactor unit test).

## Core Principles

- **1-to-1 plain English to claims**: State each rule as one falsifiable behavior with a stable ID and zero test syntax, pairing happy paths with refusals.
- **Local docstrings, global `CONTEXT.md`**: Put each claim's "why" in its docstring and keep boundaries, non-goals, and assumptions in prose-only `claims/CONTEXT.md`.
- **Right-size invariants and evals**: Run property or state-machine checks inside claims, keeping stochastic AI evals outside `claims/`.

## Standalone PRDs & Feature Briefs

Use a ~1-page brief by default, adding full PRD sections only for new products or cross-team initiatives.

- **Problem and evidence**: State user, workflow pain, workaround, and observed frequency. For AI features, explain why simpler code or UX falls short.
- **First slice and metrics**: Define one testable v1 slice, explicit Out of Scope items, upstream prerequisites, and a baseline-anchored metric with pass/fail checks.
- **Full PRD deltas (opt-in)**: Add guardrail counter-metrics plus kill criteria, and name an owner and deadline per unresolved TBD.
- Include an edge-state matrix covering onboarding, empty states, permissions, partial failure, and migration.
- **Handoffs**: Route architecture and rollback to [adr-rfc](../adr-rfc.md), slices to [github/issues](../../../github/references/issues.md), pricing/WBS to [estimate](../../../estimate/SKILL.md), and formatted stakeholder docs to [write/draft](../../../write/references/draft.md).

## Spec-to-Claims Workflow

### 1. Distill input into a draft

- Write plain prose per [humanize](../../../humanize/SKILL.md) with mnemonic IDs (`AUTH-1`, `AUTH-2`).
- Use five sections: `Goal`, `Behaviors & Boundaries`, `Invariants` when stateful, `Out of Scope & Assumptions`, and numbered `Open Questions`.
- Add visual maps and a 2-column domain-to-claims table above `Behaviors & Boundaries` per [visual-maps](visual-maps.md).
- Default to a `[DRAFT] ` Markdown brief (one visible `DRAFT` marker).

### 2. Align and freeze

- Lock IDs, boundaries, and assumptions with sign-off, then copy [CONTEXT.md](templates/CONTEXT.md) to `claims/CONTEXT.md` (untouched by pruning).

### 3. Translate approved rules into claims

- Map IDs 1-to-1 to `@claim(id=..., status="todo", reason="...")` in `tests/claims/` ([pytest-claims](../../../python/references/testing/acceptance.md)).
- In Go, map IDs to `claims.Spec{Status: claims.Todo}` in `claim_<domain>_test.go` ([go-claims](../../../go/references/testing.md#black-box-acceptance-and-go-claims)).
- Batch negative cases via `@pytest.mark.parametrize` or Go `c.Case`, reserving cold subprocesses for CLI proofs.
- Add Hypothesis `@given` / `RuleBasedStateMachine` ([property tests](../../../python/references/testing/GUIDE.md#hypothesis-schemathesis--mutation-probes)) or Go `testing.F` (`go test -fuzz`) for high-risk invariants.

```bash
pytest tests/claims --claims --claims-draft
# Go:
go tool go-claims generate -draft ./...
```

### 4. Freeze red, implement green, and report

- Prove assertion-level red at public boundaries and freeze claim tests before editing production code.
- Implement until green, drop `status="todo"` (`claims.Todo`), refactor, regenerate `claims/` with `TZ=UTC`, and review diffs (`HYPOTHESIS_PROFILE=deep` or Go `-race`).

```bash
TZ=UTC pytest tests/claims --claims && TZ=UTC pytest --claims-check
# Go:
TZ=UTC go tool go-claims generate ./... && TZ=UTC go tool go-claims check ./...
git diff -- tests/claims/ ':(glob)**/claim_*_test.go'
git diff main -- claims/
```

## Gotchas

- **Zero test jargon in drafts**: Keep `@claim`, fixtures, and language types out of Step 1.
- **No green theater**: Never mock internal logic in claim tests, and keep docstrings honest to assertions.
- **Keep diagrams off claim internals**: Keep claim IDs, flags, and schemas out of Mermaid boxes, and skip `requirementDiagram`.
