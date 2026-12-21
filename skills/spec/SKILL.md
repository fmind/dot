---
name: spec
description: "Turn informal specs and feedback into colleague-ready drafts, executable claims (pytest-claims/go-claims), and verification diffs (/spec)."
---

# Spec-to-Claims Loop

Turn informal specs or colleague feedback into a plain-English draft, translate approved rules into executable claims, and share verified diffs back.

Keep code and acceptance tests as the living spec instead of maintaining separate scenario trees.

## Core Principles

- **Plain English first, 1-to-1 to claims**: State each rule as one falsifiable behavior with a stable ID and zero test syntax in drafts, pairing every happy path with a refusal or fail-closed boundary.
- **Per-claim focus, global `CONTEXT.md`**: Put each claim's local "why" in its docstring and test; keep global boundaries, data flow, non-goals, and cross-claim decisions in hand-written `claims/CONTEXT.md`.
- **Right-size invariants and evals**: Prove high-risk logic with fast in-process property or `RuleBasedStateMachine` checks inside `@claim`; keep stochastic AI evals outside `claims/`.

## Workflow

### 1. Distill informal input into a claim-ready draft

- Extract goals, behaviors, edge cases, and gaps in plain prose ([humanize](../humanize/SKILL.md)), grouping rules by capability with mnemonic IDs (`AUTH-1` happy path, `AUTH-2` refusal).
- Limit the draft to five short sections: `Goal`, `Behaviors & Boundaries`, `Invariants` (when stateful), `Out of Scope & Assumptions`, and numbered `Open Questions`.
- Default to a lightweight `[DRAFT]` Markdown brief, escalating to [draft](../draft/SKILL.md) (`fmind-brief` or Google Doc) when stakeholders expect a formatted document.

### 2. Align and freeze before coding

- Get colleague sign-off and update IDs, boundaries, and assumptions before writing code.
- Record agreed global context in `claims/CONTEXT.md` (untouched by `pytest-claims` pruning).

### 3. Translate approved rules into executable claims

- Map each ID 1-to-1 to `@claim(id=..., status="todo", reason="...")` in `tests/claims/` ([python](../python/references/testing/references/acceptance.md)) or `claims.Spec{Status: claims.Todo}` in `claim_<domain>_test.go` ([go](../go/references/testing/references/acceptance.md)).
- Batch negative cases via `@pytest.mark.parametrize`/`subtests` (or Go `c.Case`); reserve cold subprocesses for CLI proofs.
- For high-risk claims, add Hypothesis `@given`, differential oracles, or `RuleBasedStateMachine` ([property tests](../python/references/testing/references/property-tests.md)).
- Generate the draft baseline from day one: `pytest tests/claims --claims --claims-draft` (Go: `go tool go-claims generate -draft ./...`).

### 4. Freeze red, implement green, refactor, and report

- Write real public-boundary assertions, confirm assertion-level red (not import/syntax errors), and freeze `tests/claims/` (or `claim_*_test.go`) before editing production code.
- Implement until green, drop `status="todo"` (`claims.Todo`), refactor, and regenerate `claims/`.
- Audit `git diff -- tests/claims/` so frozen assertions stay intact and match docstrings (`HYPOTHESIS_PROFILE=deep` on high-risk claims).
- Verify zero drift, update `claims/CONTEXT.md` if assumptions shifted, and share the `claims/` diff back to colleagues.

```bash
TZ=UTC pytest tests/claims --claims && TZ=UTC pytest --claims-check  # Go: go tool go-claims generate ./... && go tool go-claims check ./...
git diff -- tests/claims/
git diff main -- claims/
```

## Gotchas

- **Zero test jargon in drafts**: Keep `@claim`, fixtures, and Python types out of Step 1 so colleagues verify intent, not syntax.
- **No green theater**: Never mock internal logic in `tests/claims/`, prove assertion-level red first, and keep claim docstrings honest to their assertions.
- **Skip `/spec` on tiny fixes**: Go straight to a red-green-refactor unit test on small bug fixes or locked tickets.

## Documentation

- [Black-box acceptance specs (`pytest-claims`)](../python/references/testing/references/acceptance.md)
- [Black-box acceptance specs (`go-claims`)](../go/references/testing/references/acceptance.md)
- [Property tests & fast Hypothesis profiles](../python/references/testing/references/property-tests.md)
- [Draft big deliverables (`draft`)](../draft/SKILL.md)
- [Product specs & PRDs (`docs/spec-prd`)](../docs/references/spec-prd.md)
- [Architecture decisions (`docs/adr-rfc`)](../docs/references/adr-rfc.md)
- [Prose clarity (`humanize`)](../humanize/SKILL.md)
- [Stochastic AI evals (`agent-frameworks/evaluation`)](../agent-frameworks/references/evaluation/GUIDE.md)
