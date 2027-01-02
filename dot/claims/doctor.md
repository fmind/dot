# Doctor

Read-only workstation health checks across sync, Git signing, agents, context, and trust.

| Total | Implemented | Todo | Skipped | Broken |
| ----: | ----------: | ---: | ------: | -----: |
|     1 |           1 |    0 |       0 |      0 |

## Overview

| Status | ID | Title | Source |
| --- | --- | --- | --- |
| [implemented] | [DOC-HYGIENE](#doc-hygiene-doctor-emits-grouped-read-only-checks-and-honors-quiet-filtering) | Doctor emits grouped read-only checks and honors quiet filtering | [`tests/claims/claim_doctor_test.go`](../tests/claims/claim_doctor_test.go) (`TestDoctorContracts`) |

## Dependencies

```mermaid
flowchart LR
  accTitle: Doctor Dependencies
  accDescr: Local claim dependencies and direct external prerequisites.
  DOC_HYGIENE["DOC-HYGIENE"]
  subgraph ext_budgets["Context Budgets"]
    CTX_BUDGET(["CTX-BUDGET"])
  end
  subgraph ext_trust["Trust"]
    TRUST_LIFECYCLE(["TRUST-LIFECYCLE"])
  end
  DOC_HYGIENE -.-> CTX_BUDGET
  DOC_HYGIENE -.-> TRUST_LIFECYCLE
```

## DOC-HYGIENE: Doctor emits grouped read-only checks and honors quiet filtering

`dot doctor --json` inspects sync and agent health inside an isolated home with explicit `sync`/`agents` groups and condition descriptions, and `--quiet` filters passing or skipped checks without altering exit semantics.

Steps:

- [x] accept: emits workstation scope with grouped checks
- [x] accept: quiet mode omits pass and skip checks

Metadata:

- Status: [implemented]
- Source: [`tests/claims/claim_doctor_test.go`](../tests/claims/claim_doctor_test.go) (`TestDoctorContracts`)
- Requires: [CTX-BUDGET](budgets.md#ctx-budget-context-command-checks-budgets-duplicates-and-conflicting-flags), [TRUST-LIFECYCLE](trust.md#trust-lifecycle-trust-previews-applies-lists-refuses-home-and-prunes-stale-entries)
- Tags: `cli` `doctor`
