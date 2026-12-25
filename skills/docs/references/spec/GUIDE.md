---
name: spec
description: "Turn informal specs into drafts, Mermaid maps, executable claims (pytest-claims/go-claims), and diffs."
---

# Spec-to-Claims Loop

Turn informal specs or feedback into a plain-English draft, translate approved rules into executable claims, and share verified diffs.

## Core Principles

- **1-to-1 plain English to claims**: State each rule as one falsifiable behavior with a stable ID and zero test syntax, pairing happy paths with refusals.
- **Local docstrings, global `CONTEXT.md`**: Put each claim's "why" in its docstring and keep boundaries, non-goals, and assumptions in prose-only `claims/CONTEXT.md`.
- **Right-size invariants and evals**: Run property or state-machine checks inside claims, keeping stochastic AI evals outside `claims/`.

## Workflow

### 1. Distill input into a draft

- Write plain prose per [humanize](../../../humanize/SKILL.md) with mnemonic IDs (`AUTH-1`, `AUTH-2`) in five sections: `Goal`, `Behaviors & Boundaries`, `Invariants` when stateful, `Out of Scope & Assumptions`, and numbered `Open Questions`.
- Add visual maps and a 2-column domain-to-claims table above `Behaviors & Boundaries` per [visual-maps](references/visual-maps.md).
- Default to a `[DRAFT]` Markdown brief, escalating to [write/draft](../../../write/references/draft.md) for stakeholder docs.

### 2. Align and freeze

- Get colleague sign-off and lock IDs, boundaries, and assumptions before coding.
- Copy [CONTEXT.md](templates/CONTEXT.md) to `claims/CONTEXT.md` (untouched by `pytest-claims` and `go-claims` pruning).

### 3. Translate approved rules into claims

- Map IDs 1-to-1 to `@claim(id=..., status="todo", reason="...")` in `tests/claims/` ([pytest-claims](../../../python/references/testing/references/acceptance.md)) or `claims.Spec{Status: claims.Todo}` in `claim_<domain>_test.go` ([go-claims](../../../go/references/testing/references/acceptance.md)).
- Batch negative cases via `@pytest.mark.parametrize` or Go `c.Case`, reserving cold subprocesses for CLI proofs.
- Add Hypothesis `@given` / `RuleBasedStateMachine` ([Python property tests](../../../python/references/testing/references/property-tests.md)) or Go `testing.F` (`go test -fuzz`) for high-risk invariants.

```bash
pytest tests/claims --claims --claims-draft
# Go:
go tool go-claims generate -draft ./...
```

### 4. Freeze red, implement green, and report

- Prove assertion-level red at public boundaries and freeze claim tests before editing production code.
- Implement until green, drop `status="todo"` (`claims.Todo`), refactor, and regenerate `claims/`.
- Audit claim diffs (`HYPOTHESIS_PROFILE=deep` or Go `-race` on high-risk code), validate Mermaid via `mermaid render`, update `claims/CONTEXT.md` if needed, and share the `claims/` diff.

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
- **Skip this loop on tiny fixes**: Use a direct red-green-refactor unit test on small bug fixes or locked tickets.
- **Keep diagrams off claim internals**: Keep claim IDs, flags, and schemas out of Mermaid boxes, and skip `requirementDiagram`.

## Documentation

- [pytest-claims acceptance](../../../python/references/testing/references/acceptance.md)
- [go-claims acceptance](../../../go/references/testing/references/acceptance.md)
- [visual-maps](references/visual-maps.md)
- [docs/adr-rfc](../adr-rfc.md)
