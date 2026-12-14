# Repository Operations & Harness Trust

Black-box verification of `dot status`, `dot pull`, and `dot trust` against real local Git repositories and harness configs.

| Total | Implemented | Todo | Skipped | Broken |
| ----: | ----------: | ---: | ------: | -----: |
|     2 |           2 |    0 |       0 |      0 |

## Overview

| Status        | Claim                                                                                                                                                                                                                                                                                                       | Source                                                                  |
| ------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------- |
| [implemented] | [REPO-SYNC: `dot status` reports drift (`dot.status/v1`), and `dot pull` fast-forwards clean behind repos while leaving dirty and diverged repos untouched](#repo-sync-dot-status-reports-drift-dotstatusv1-and-dot-pull-fast-forwards-clean-behind-repos-while-leaving-dirty-and-diverged-repos-untouched) | [`tests/claims/test_repository.py`](../tests/claims/test_repository.py) |
| [implemented] | [TRUST-BOUNDARY: `dot trust` updates installed harnesses idempotently, filters `trust all` by allowlisted GitHub owners, and refuses `$HOME`](#trust-boundary-dot-trust-updates-installed-harnesses-idempotently-filters-trust-all-by-allowlisted-github-owners-and-refuses-home)                           | [`tests/claims/test_repository.py`](../tests/claims/test_repository.py) |

## REPO-SYNC: `dot status` reports drift (`dot.status/v1`), and `dot pull` fast-forwards clean behind repos while leaving dirty and diverged repos untouched

Status: [implemented]

Steps:

- [x] Inspect fetched status across all three repos
- [x] Run dot pull and confirm clean repo fast-forwards while dirty skips and diverged reports error

Records:

- Verified status inspection, fast-forward pull, dirty skip, and divergence guard
- `status_schema`: `dot.status/v1`
- `pull_schema`: `dot.pull/v1`

Metadata:

- Source: [`tests/claims/test_repository.py`](../tests/claims/test_repository.py)
- Tags: `cli` `repository`

## TRUST-BOUNDARY: `dot trust` updates installed harnesses idempotently, filters `trust all` by allowlisted GitHub owners, and refuses `$HOME`

Status: [implemented]

Steps:

- [x] Run dot trust all and confirm only allowlisted owner repo is trusted across all three harnesses
- [x] Verify repeated trust is idempotent and trusting HOME is refused

Records:

- Verified multi-harness trust, origin allowlist, idempotency, and HOME refusal
- `harnesses`: `["agy", "copilot", "pi"]`

Metadata:

- Source: [`tests/claims/test_repository.py`](../tests/claims/test_repository.py)
- Tags: `cli` `security` `trust`
