# Repositories

Read-only status inspection and safe fast-forward-only repository pulling.

| Total | Implemented | Todo | Skipped | Broken |
| ----: | ----------: | ---: | ------: | -----: |
|     2 |           2 |    0 |       0 |      0 |

## Overview

| Status | ID | Title | Source |
| --- | --- | --- | --- |
| [implemented] | [REPO-PULL](#repo-pull-pull-fast-forwards-safely-and-refuses-dirty-or-diverged-trees) | Pull fast-forwards safely and refuses dirty or diverged trees | [`tests/claims/claim_repositories_test.go`](../tests/claims/claim_repositories_test.go) (`TestRepoPullContracts`) |
| [implemented] | [REPO-STATUS](#repo-status-status-reports-git-state-and-rejects-non-repositories) | Status reports Git state and rejects non-repositories | [`tests/claims/claim_repositories_test.go`](../tests/claims/claim_repositories_test.go) (`TestRepoStatusContracts`) |

## Dependencies

```mermaid
flowchart LR
  accTitle: Repositories Dependencies
  accDescr: Local claim dependencies and direct external prerequisites.
  REPO_PULL["REPO-PULL"]
  REPO_STATUS["REPO-STATUS"]
  subgraph ext_architecture["Architecture"]
    ARCH_BOUNDARIES(["ARCH-BOUNDARIES"])
  end
  REPO_PULL --> REPO_STATUS
  REPO_STATUS -.-> ARCH_BOUNDARIES
```

## REPO-PULL: Pull fast-forwards safely and refuses dirty or diverged trees

`dot pull` leaves files untouched under `--dry-run`, fast-forwards clean behind clones from their upstream remote, skips dirty checkouts, and refuses diverged histories without merging or rebasing.

Steps:

- [x] accept: dry-run previews and pull fast-forwards a behind clone
- [x] reject: refuses diverged branches without merging or rebasing
- [x] accept: skips dirty working tree without overwriting edits

Metadata:

- Status: [implemented]
- Source: [`tests/claims/claim_repositories_test.go`](../tests/claims/claim_repositories_test.go) (`TestRepoPullContracts`)
- Requires: [REPO-STATUS](#repo-status-status-reports-git-state-and-rejects-non-repositories)
- Tags: `cli` `git`

## REPO-STATUS: Status reports Git state and rejects non-repositories

`dot status` emits cached branch and cleanliness records for valid Git repositories and fails closed with exit 1 (`not_git_work_tree` and a recovery hint) on non-repository directories.

Steps:

- [x] accept: reports cached branch state for valid repository
- [x] reject: fails with not_git_work_tree outside Git repositories

Metadata:

- Status: [implemented]
- Source: [`tests/claims/claim_repositories_test.go`](../tests/claims/claim_repositories_test.go) (`TestRepoStatusContracts`)
- Requires: [ARCH-BOUNDARIES](architecture.md#arch-boundaries-cli-git-config-and-harness-boundaries-enforce-contracts)
- Tags: `cli` `git`
