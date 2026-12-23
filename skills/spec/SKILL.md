---
name: spec
description: "Turn informal specs and feedback into colleague-ready drafts, Mermaid visual maps, executable claims (pytest-claims/go-claims), and verification diffs (/spec)."
---

# Spec-to-Claims Loop

Turn informal specs or colleague feedback into a plain-English draft, translate approved rules into executable claims, and share verified diffs.

## Core Principles

- **Plain English 1-to-1 to claims**: State each rule as one falsifiable behavior with a stable ID and zero test syntax, pairing happy paths with refusals.
- **Per-claim focus, global `CONTEXT.md`**: Put each claim's local "why" in its docstring and keep global boundaries, non-goals, and assumptions in hand-written `claims/CONTEXT.md` (without Mermaid maps).
- **Right-size invariants and evals**: Use fast in-process property or `RuleBasedStateMachine` checks inside `@claim`, keeping stochastic AI evals outside `claims/`.

## Workflow

### 1. Distill input into a claim-ready draft

- Extract goals, behaviors, edge cases, and gaps in plain prose per [humanize](../humanize/SKILL.md), assigning mnemonic IDs (`AUTH-1`, `AUTH-2`).
- Limit the draft to five sections: `Goal`, `Behaviors & Boundaries`, `Invariants` when stateful, `Out of Scope & Assumptions`, and numbered `Open Questions`.
- Open every `[DRAFT]` brief with a `flowchart LR` System Map and optional `sequenceDiagram` or `stateDiagram-v2` views as needed above `Behaviors & Boundaries`, linking domains to claims in a 2-column table underneath per [visual-maps](references/visual-maps.md).
- Default to a `[DRAFT]` Markdown brief, escalating to [draft](../draft/SKILL.md) for formatted stakeholder docs.

### 2. Align and freeze before coding

- Get colleague sign-off and update IDs, boundaries, and assumptions before coding.
- Copy [CONTEXT.md](templates/CONTEXT.md) into `claims/CONTEXT.md` with the approved boundaries, non-goals, and assumptions (untouched by `pytest-claims` and `go-claims` pruning).

### 3. Translate approved rules into claims

- Map each ID 1-to-1 to `@claim(id=..., status="todo", reason="...")` in `tests/claims/` per [pytest-claims](../python/references/testing/references/acceptance.md) or `claims.Spec{Status: claims.Todo}` in `claim_<domain>_test.go` per [go-claims](../go/references/testing/references/acceptance.md).
- Batch negative cases via `@pytest.mark.parametrize` or Go `c.Case`, reserving cold subprocesses for CLI proofs.
- Add Hypothesis `@given`, differential oracles, or `RuleBasedStateMachine` for high-risk claims per [property tests](../python/references/testing/references/property-tests.md).

```bash
pytest tests/claims --claims --claims-draft
# Go:
go tool go-claims generate -draft ./...
```

### 4. Freeze red, implement green, and report

- Write public-boundary assertions, prove assertion-level red, and freeze `tests/claims/` or `claim_*_test.go` before editing production code.
- Implement until green, drop `status="todo"` (`claims.Todo`), refactor, and regenerate `claims/`.
- Audit `git diff -- tests/claims/` or `claim_*_test.go` for drift (`HYPOTHESIS_PROFILE=deep` on high-risk claims), update `claims/CONTEXT.md` when boundaries changed, validate changed Mermaid diagrams with `mermaid render`, and share the `claims/` diff.

```bash
TZ=UTC pytest tests/claims --claims && TZ=UTC pytest --claims-check
# Go:
TZ=UTC go tool go-claims generate ./... && TZ=UTC go tool go-claims check ./...
git diff -- tests/claims/ ':(glob)**/claim_*_test.go'
git diff main -- claims/
```

## Gotchas

- **Zero test jargon in drafts**: Keep `@claim`, fixtures, and Python types out of Step 1.
- **No green theater**: Never mock internal logic in `tests/claims/`, and keep docstrings honest to assertions.
- **Skip `/spec` on tiny fixes**: Use a direct red-green-refactor unit test on small bug fixes or locked tickets.
- **Keep diagrams off claim internals**: Never put claim IDs, flags, or schemas inside Mermaid boxes, and skip `requirementDiagram` because generated `claims/*.md` tables own traceability.

## Documentation

### Acceptance and property tests

- [pytest-claims acceptance specs](../python/references/testing/references/acceptance.md)
- [go-claims acceptance specs](../go/references/testing/references/acceptance.md)
- [Property tests](../python/references/testing/references/property-tests.md)

### Related skills and guides

- [visual-maps](references/visual-maps.md)
- [CONTEXT.md template](templates/CONTEXT.md)
- [mermaid](../diagrams-as-code/references/mermaid/GUIDE.md)
- [draft](../draft/SKILL.md)
- [docs/spec-prd](../docs/references/spec-prd.md)
- [docs/adr-rfc](../docs/references/adr-rfc.md)
- [humanize](../humanize/SKILL.md)
- [agent-frameworks/evaluation](../agent-frameworks/references/evaluation/GUIDE.md)
