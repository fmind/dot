# Declarative Config & Skill Sync

Black-box verification of `dot sync` JSON/JSONC merging, managed shell blocks, skill links, and fail-closed checks.

| Total | Implemented | Todo | Skipped | Broken |
| ----: | ----------: | ---: | ------: | -----: |
|     2 |           2 |    0 |       0 |      0 |

## Overview

| Status        | Claim                                                                                                                                                                                                                                                                 | Source                                                      |
| ------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------- |
| [implemented] | [SYNC-MERGE: `dot sync` previews drift read-only, preserves host settings during merge, installs skill links, and converges to clean](#sync-merge-dot-sync-previews-drift-read-only-preserves-host-settings-during-merge-installs-skill-links-and-converges-to-clean) | [`tests/claims/test_sync.py`](../tests/claims/test_sync.py) |
| [implemented] | [SYNC-REFUSE: `dot sync` rejects conflicting flags (exit 2), path-escaping specs, symlinked targets, and foreign skill links](#sync-refuse-dot-sync-rejects-conflicting-flags-exit-2-path-escaping-specs-symlinked-targets-and-foreign-skill-links)                   | [`tests/claims/test_sync.py`](../tests/claims/test_sync.py) |

## SYNC-MERGE: `dot sync` previews drift read-only, preserves host settings during merge, installs skill links, and converges to clean

Status: [implemented]

Steps:

- [x] Verify --check and --diff report drift without modifying host files
- [x] Apply sync and confirm merged JSON, shell block preservation, and skill symlinks
- [x] Verify subsequent --check passes cleanly with zero drift

Records:

- Verified read-only preview, merge preservation, and convergence
- `schema`: `dot.sync/v1`
- `converged`: `true`

Metadata:

- Source: [`tests/claims/test_sync.py`](../tests/claims/test_sync.py)
- Tags: `cli` `sync`

## SYNC-REFUSE: `dot sync` rejects conflicting flags (exit 2), path-escaping specs, symlinked targets, and foreign skill links

Status: [implemented]

Steps:

- [x] Reject --diff combined with --json or --quiet with exit code 2
- [x] Reject specs whose target escapes HOME
- [x] Refuse overwriting a symlinked config target
- [x] Refuse overwriting a foreign skill symlink

Records:

- Verified fail-closed sync rejections
- `flag_conflict_exit`: `2`
- `boundary_refusal_exit`: `1`

Metadata:

- Source: [`tests/claims/test_sync.py`](../tests/claims/test_sync.py)
- Tags: `cli` `security` `sync`
