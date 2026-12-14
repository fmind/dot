# Agent Context Budget

Black-box verification of `dot context` discovery measurements, `--source` inspection, budget checks, and duplicate guards.

| Total | Implemented | Todo | Skipped | Broken |
| ----: | ----------: | ---: | ------: | -----: |
|     2 |           2 |    0 |       0 |      0 |

## Overview

| Status        | Claim                                                                                                                                                                                                                                                      | Source                                                                          |
| ------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------- |
| [implemented] | [CTX-BUDGET: `dot context` reports global, local, and combined token budgets (`dot.context/v6`) and honors `--source` and `--quiet`](#ctx-budget-dot-context-reports-global-local-and-combined-token-budgets-dotcontextv6-and-honors---source-and---quiet) | [`tests/claims/test_context_budget.py`](../tests/claims/test_context_budget.py) |
| [implemented] | [CTX-GATES: `dot context --check` exits 1 on over-budget instructions or duplicate names and exits 2 on `--quiet --details`](#ctx-gates-dot-context---check-exits-1-on-over-budget-instructions-or-duplicate-names-and-exits-2-on---quiet---details)       | [`tests/claims/test_context_budget.py`](../tests/claims/test_context_budget.py) |

## CTX-BUDGET: `dot context` reports global, local, and combined token budgets (`dot.context/v6`) and honors `--source` and `--quiet`

Status: [implemented]

Steps:

- [x] Measure source and project catalogs with --check --json
- [x] Verify --quiet --json emits the compact budget envelope only

Records:

- Measured source and project discovery budgets
- `schema`: `dot.context/v6`
- `combined_skills`: `2`
- `combined_subagents`: `2`

Metadata:

- Source: [`tests/claims/test_context_budget.py`](../tests/claims/test_context_budget.py)
- Tags: `cli` `context`

## CTX-GATES: `dot context --check` exits 1 on over-budget instructions or duplicate names and exits 2 on `--quiet --details`

Status: [implemented]

Steps:

- [x] Reject --quiet combined with --details with exit code 2
- [x] Fail --check when local AGENTS.md exceeds the 5,000-token context limit
- [x] Fail --check when duplicate skill or subagent names collide across global and local scopes

Records:

- Verified budget overflow, duplicate collision, and flag conflict gates
- `conflict_exit`: `2`
- `check_fail_exit`: `1`

Metadata:

- Source: [`tests/claims/test_context_budget.py`](../tests/claims/test_context_budget.py)
- Tags: `cli` `context`
