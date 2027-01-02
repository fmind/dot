# Context Budgets

Context budget measurement and duplicate discovery checks for instructions, skills, and subagents.

| Total | Implemented | Todo | Skipped | Broken |
| ----: | ----------: | ---: | ------: | -----: |
|     1 |           1 |    0 |       0 |      0 |

## Overview

| Status | ID | Title | Source |
| --- | --- | --- | --- |
| [implemented] | [CTX-BUDGET](#ctx-budget-context-command-checks-budgets-duplicates-and-conflicting-flags) | Context command checks budgets, duplicates, and conflicting flags | [`tests/claims/claim_budgets_test.go`](../tests/claims/claim_budgets_test.go) (`TestContextBudgetContracts`) |

## Dependencies

```mermaid
flowchart LR
  accTitle: Context Budgets Dependencies
  accDescr: Local claim dependencies and direct external prerequisites.
  CTX_BUDGET["CTX-BUDGET"]
  subgraph ext_cli["CLI"]
    CLI_CONTRACTS(["CLI-CONTRACTS"])
  end
  CTX_BUDGET -.-> CLI_CONTRACTS
```

## CTX-BUDGET: Context command checks budgets, duplicates, and conflicting flags

`dot context --check` accepts clean workspaces within token budgets, fails on duplicate skill names, and rejects conflicting flags such as `--quiet` with `--details` or positional paths combined with `--project`.

Steps:

- [x] accept: passes clean project scope within token budget
- [x] reject: fails --check when duplicate skill names exist
- [x] reject: rejects conflicting --quiet/--details and positional/--project flags

Metadata:

- Status: [implemented]
- Source: [`tests/claims/claim_budgets_test.go`](../tests/claims/claim_budgets_test.go) (`TestContextBudgetContracts`)
- Requires: [CLI-CONTRACTS](cli.md#cli-contracts-cli-enforces-exit-codes-and-json-error-envelopes)
- Tags: `cli` `context`
