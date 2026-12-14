# Scoped Secret Injection

Black-box verification of `with-secret` environment injection, presence checks, and fail-closed guards.

| Total | Implemented | Todo | Skipped | Broken |
| ----: | ----------: | ---: | ------: | -----: |
|     2 |           2 |    0 |       0 |      0 |

## Overview

| Status        | Claim                                                                                                                                                                                                                                                                                   | Source                                                                    |
| ------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------- |
| [implemented] | [SEC-INJECT: `with-secret` injects a `0600` file or env secret into the child process only and checks presence without leaking values](#sec-inject-with-secret-injects-a-0600-file-or-env-secret-into-the-child-process-only-and-checks-presence-without-leaking-values)                | [`tests/claims/test_with_secret.py`](../tests/claims/test_with_secret.py) |
| [implemented] | [SEC-REFUSE: `with-secret` fails closed on invalid names, retired tokens, loose permissions, symlinks, malformed payloads, and headless `--set`](#sec-refuse-with-secret-fails-closed-on-invalid-names-retired-tokens-loose-permissions-symlinks-malformed-payloads-and-headless---set) | [`tests/claims/test_with_secret.py`](../tests/claims/test_with_secret.py) |

## SEC-INJECT: `with-secret` injects a `0600` file or env secret into the child process only and checks presence without leaking values

Status: [implemented]

Steps:

- [x] Run child command with file-backed secret injected into env only, never argv
- [x] Verify --check reports file and env readiness without printing secret values

Records:

- Injected secret into child env and verified redacted presence check
- `file_secret`: `***`
- `env_secret`: `***`
- `check_exit_code`: `0`

Metadata:

- Source: [`tests/claims/test_with_secret.py`](../tests/claims/test_with_secret.py)
- Tags: `cli` `secrets` `security`

## SEC-REFUSE: `with-secret` fails closed on invalid names, retired tokens, loose permissions, symlinks, malformed payloads, and headless `--set`

Status: [implemented]

| case                    | err_fragment                          | expected_code | Status        |
| ----------------------- | ------------------------------------- | ------------- | ------------- |
| `empty_env_no_fallback` | `no personal fallback`                | `1`           | [implemented] |
| `headless_set`          | `interactive terminal required`       | `1`           | [implemented] |
| `invalid_name`          | `uppercase environment variable name` | `2`           | [implemented] |
| `loose_dir_mode`        | `chmod 700`                           | `1`           | [implemented] |
| `loose_file_mode`       | `chmod 600`                           | `1`           | [implemented] |
| `multiline_payload`     | `line break`                          | `1`           | [implemented] |
| `retired_pypi_token`    | `Trusted Publishing`                  | `2`           | [implemented] |
| `symlink_secret`        | `chmod 600`                           | `1`           | [implemented] |

Records:

- Refused unsafe secret invocation without leaking value
- `secret`: `***`

Metadata:

- Source: [`tests/claims/test_with_secret.py`](../tests/claims/test_with_secret.py)
- Tags: `cli` `secrets` `security`
