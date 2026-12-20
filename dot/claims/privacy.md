# Workstation Privacy Guard

Black-box verification of `dot privacy` working-tree, staged-index, commit-history, and fail-closed checks.

| Total | Implemented | Todo | Skipped | Broken |
| ----: | ----------: | ---: | ------: | -----: |
|     2 |           2 |    0 |       0 |      0 |

## Overview

| Status        | Claim                                                                                                                                                                                                                                                                                           | Source                                                            |
| ------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------- |
| [implemented] | [PRIV-FAILCLOSED: `dot privacy` exits 1 on missing directories, `--staged` outside Git, malformed YAML, and missing explicit `--config`](#priv-failclosed-dot-privacy-exits-1-on-missing-directories---staged-outside-git-malformed-yaml-and-missing-explicit---config)                         | [`tests/claims/test_privacy.py`](../tests/claims/test_privacy.py) |
| [implemented] | [PRIV-SCAN: `dot privacy` passes clean repositories and flags unapproved emails, local workstation tokens, staged blobs, and commit-history leaks](#priv-scan-dot-privacy-passes-clean-repositories-and-flags-unapproved-emails-local-workstation-tokens-staged-blobs-and-commit-history-leaks) | [`tests/claims/test_privacy.py`](../tests/claims/test_privacy.py) |

## PRIV-FAILCLOSED: `dot privacy` exits 1 on missing directories, `--staged` outside Git, malformed YAML, and missing explicit `--config`

Status: [implemented]

Steps:

- [x] Report failure for missing target directory and --staged outside Git
- [x] Fail closed on malformed config YAML or missing explicit --config path

Records:

- Verified fail-closed privacy error paths
- `exit_code`: `1`

Metadata:

- Source: [`tests/claims/test_privacy.py`](../tests/claims/test_privacy.py)
- Tags: `cli` `privacy` `security`

## PRIV-SCAN: `dot privacy` passes clean repositories and flags unapproved emails, local workstation tokens, staged blobs, and commit-history leaks

Status: [implemented]

Steps:

- [x] Confirm a clean repository passes with dot.privacy/v1 JSON
- [x] Flag an unapproved email and local workstation token in working-tree files
- [x] Verify --staged catches leaks in staged blobs while ignoring unstaged working-tree edits
- [x] Verify commit-history scan catches a leaked workstation token in a commit message

Records:

- Verified clean pass, working-tree, staged blob, and commit-history findings
- `schema`: `dot.privacy/v1`

Metadata:

- Source: [`tests/claims/test_privacy.py`](../tests/claims/test_privacy.py)
- Tags: `cli` `privacy` `security`
