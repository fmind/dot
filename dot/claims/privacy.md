# Privacy

Working-tree and staged Git privacy scanning against configured tokens and unapproved emails.

| Total | Implemented | Todo | Skipped | Broken |
| ----: | ----------: | ---: | ------: | -----: |
|     1 |           1 |    0 |       0 |      0 |

## Overview

| Status | ID | Title | Source |
| --- | --- | --- | --- |
| [implemented] | [PRIV-SCAN](#priv-scan-privacy-scan-flags-denied-tokens-and-staged-leaks) | Privacy scan flags denied tokens and staged leaks | [`tests/claims/claim_privacy_test.go`](../tests/claims/claim_privacy_test.go) (`TestPrivacyScanContracts`) |

## Dependencies

```mermaid
flowchart LR
  accTitle: Privacy Dependencies
  accDescr: Local claim dependencies and direct external prerequisites.
  PRIV_SCAN["PRIV-SCAN"]
  subgraph ext_cli["CLI"]
    CLI_CONFIG(["CLI-CONFIG"])
  end
  PRIV_SCAN -.-> CLI_CONFIG
```

## PRIV-SCAN: Privacy scan flags denied tokens and staged leaks

`dot privacy` accepts clean repositories, rejects working-tree files containing configured `deny_tokens` or unapproved emails, catches leaks in staged Git blobs via `--staged`, and skips lockfiles.

Steps:

- [x] accept: passes clean repository and skips lockfiles
- [x] reject: rejects configured deny_tokens in working tree and staged blobs
- [x] reject: rejects unapproved email addresses in scanned files

Metadata:

- Status: [implemented]
- Source: [`tests/claims/claim_privacy_test.go`](../tests/claims/claim_privacy_test.go) (`TestPrivacyScanContracts`)
- Requires: [CLI-CONFIG](cli.md#cli-config-config-loads-defaults-and-validates-dotyaml-strictly)
- Tags: `cli` `privacy` `security`
