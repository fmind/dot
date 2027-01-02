# Trust

Additive folder trust, listing, forbidden-path refusal, and stale-entry pruning across agent harnesses.

| Total | Implemented | Todo | Skipped | Broken |
| ----: | ----------: | ---: | ------: | -----: |
|     1 |           1 |    0 |       0 |      0 |

## Overview

| Status | ID | Title | Source |
| --- | --- | --- | --- |
| [implemented] | [TRUST-LIFECYCLE](#trust-lifecycle-trust-previews-applies-lists-refuses-home-and-prunes-stale-entries) | Trust previews, applies, lists, refuses HOME, and prunes stale entries | [`tests/claims/claim_trust_test.go`](../tests/claims/claim_trust_test.go) (`TestTrustLifecycleContracts`) |

## Dependencies

```mermaid
flowchart LR
  accTitle: Trust Dependencies
  accDescr: Local claim dependencies and direct external prerequisites.
  TRUST_LIFECYCLE["TRUST-LIFECYCLE"]
  subgraph ext_cli["CLI"]
    CLI_CONFIG(["CLI-CONFIG"])
  end
  TRUST_LIFECYCLE -.-> CLI_CONFIG
```

## TRUST-LIFECYCLE: Trust previews, applies, lists, refuses HOME, and prunes stale entries

`dot trust` respects `--dry-run` and `-n`, records trusted folders additively, lists entries via `list`/`ls`, refuses trusting the home directory, and removes stale entries on `prune`.

Steps:

- [x] accept: dry-run leaves files untouched while apply trusts and lists
- [x] reject: refuses trusting the home directory itself
- [x] accept: parent --dry-run keeps prune read-only while prune removes stale entries

Metadata:

- Status: [implemented]
- Source: [`tests/claims/claim_trust_test.go`](../tests/claims/claim_trust_test.go) (`TestTrustLifecycleContracts`)
- Requires: [CLI-CONFIG](cli.md#cli-config-config-loads-defaults-and-validates-dotyaml-strictly)
- Tags: `cli` `security` `storage`
