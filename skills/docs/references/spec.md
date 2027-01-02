---
name: spec
description: "Write PRDs, feature briefs, Mermaid maps, and executable claim specs."
---

# PRDs & Spec-to-Claims Loop

Author lean PRDs/feature briefs or turn informal specs into a plain-English draft, executable black-box claims, and verified diffs.

Skip this loop on 1 to 2 day bug fixes or locked tickets (use a direct red-green-refactor unit test).

## Core principles

- **1-to-1 plain English to claims**: State each rule as one falsifiable behavior with a stable ID and zero test syntax, pairing happy paths with refusals.
- **Local docstrings, global `CONTEXT.md`**: Put each claim's "why" in its docstring and keep non-goals, agreed assumptions, and unit or runtime-only budgets (as short prose or a compact table without repeating Claim-verified values) in `claims/CONTEXT.md`.
- **Right-size invariants and evals**: Run property or state-machine checks inside claims, keeping stochastic AI evals outside `claims/`.
- **Retire sidecar drafts**: Once a `[DRAFT]` brief is translated into frozen claim tests, delete or archive the draft instead of maintaining a parallel spec outside code.

## Standalone PRDs & feature briefs

Use a ~1-page brief by default, adding full PRD sections only for new products or cross-team initiatives.

- **Problem and evidence**: State user, workflow pain, workaround, and observed frequency, explaining why simpler code or UX falls short on AI features.
- **First slice and metrics**: Define one testable v1 slice, explicit Out of Scope items, upstream prerequisites, and a baseline-anchored metric with pass/fail checks.
- **Full PRD deltas (opt-in)**: Add guardrail counter-metrics, kill criteria, and an owner/deadline per TBD.
- **Edge-state matrix**: Cover onboarding, empty, permissions, partial failure, and migration.
- **Handoffs**: Route architecture and rollback to [adr-rfc](adr-rfc.md), slices to [github/issues](../../github/references/issues.md), pricing/WBS to [estimate](../../estimate/SKILL.md), and formatted stakeholder docs to [write/doc](../../write/references/doc.md).

## Spec-to-claims workflow

### 1. Distill input into a draft with visual maps

- Write plain prose per [humanize](../../humanize/SKILL.md) with mnemonic IDs (`AUTH-1`, `AUTH-2`) in a `[DRAFT]` brief.
- Include `Goal`, `Behaviors & Boundaries`, `Invariants`, `Out of Scope & Assumptions`, and numbered `Open Questions`.
- Open with one portable `flowchart LR` System Map per [mermaid](../../diagrams-as-code/references/mermaid.md), adding `sequenceDiagram`, `stateDiagram-v2`, or `erDiagram` only when needed.
- Pair the diagram with a 2-column mapping table keeping claim IDs out of boxes:

| Component    | Claims                        |
| ------------ | ----------------------------- |
| Core Service | `claims/core.md` (`CORE-*`)   |
| State Store  | `claims/store.md` (`STORE-*`) |

### 2. Align and translate approved rules into claims

- Lock IDs, boundaries, and assumptions with sign-off, recording non-goals and unit or runtime-only budgets in `claims/CONTEXT.md`.
- Map approved IDs 1-to-1 to black-box acceptance tests per [Go testing](../../go/references/testing.md) (`claim_<domain>_test.go` via `go get github.com/fmind/go-claims` and `go get -tool github.com/fmind/go-claims/cmd/go-claims`, linking cross-module prerequisites with `Spec.Requires` and installing its skill with `gh skill install fmind/go-claims go-claims` when needed) or [Python testing](../../python/references/testing.md) (`tests/claims/`), excluding `"**/claims/**"` with `"!**/claims/CONTEXT.md"` in `dprint.jsonc`.
- Batch negative cases in-process, reserving cold subprocesses for CLI proofs, and pair high-risk invariants with Go fuzzing or Hypothesis properties.

### 3. Freeze red, implement green, and report

- Prove assertion-level red at public boundaries and freeze claim tests before editing production code.
- Implement until green, refactor, regenerate `claims/` with `TZ=UTC`, and audit test diffs before reporting.

```bash
git diff -- tests/claims/ ':(glob)**/claim_*_test.go'
git diff main -- claims/
```

## Gotchas

- **Zero test jargon in drafts**: Keep fixtures, test helpers, and language types out of Step 1.
- **No green theater**: Never mock internal logic in claim tests, and keep descriptions honest to assertions.
- **Let `go-claims` generate `requirementDiagram`**: Omit hand-written `requirementDiagram` blocks from PRD drafts and instead link prerequisites with `Spec.Requires` so `claims/diagrams/requirements.md` compiles automatically with grounded DAG validation.
