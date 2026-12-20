# CLI & Configuration Contracts

Top-level CLI entry behavior, completion protocol, and configuration precedence boundaries.

| Total | Implemented | Todo | Skipped | Broken |
| ----: | ----------: | ---: | ------: | -----: |
|     2 |           2 |    0 |       0 |      0 |

## Overview

| Status        | Claim                                                                                                                                                                                                                                                                                                   | Source                                                                        |
| ------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------- |
| [implemented] | [CLI-CONFIG: Explicit `--config` and `DOT_CONFIG_PATH` override `~/.config/dot.yaml`, invalid schemas fail closed, and config-free commands stay runnable](#cli-config-explicit---config-and-dot_config_path-override-configdotyaml-invalid-schemas-fail-closed-and-config-free-commands-stay-runnable) | [`tests/claims/test_cli_contracts.py`](../tests/claims/test_cli_contracts.py) |
| [implemented] | [CLI-ENTRY: The `dot` CLI prints version, help, Fish completion candidates, and honors `--no-color` consistently](#cli-entry-the-dot-cli-prints-version-help-fish-completion-candidates-and-honors---no-color-consistently)                                                                             | [`tests/claims/test_cli_contracts.py`](../tests/claims/test_cli_contracts.py) |

## CLI-CONFIG: Explicit `--config` and `DOT_CONFIG_PATH` override `~/.config/dot.yaml`, invalid schemas fail closed, and config-free commands stay runnable

Status: [implemented]

Steps:

- [x] Confirm config-free commands keep working even when `~/.config/dot.yaml` has an invalid schema
- [x] Verify config-backed commands fail closed on invalid schema, unknown keys, or missing explicit config
- [x] Confirm explicit `--config` overrides `DOT_CONFIG_PATH` and `~/.config/dot.yaml`

Records:

- Verified precedence and fail-closed config validation
- `config_free_commands`: `["context", "doctor --headroom", "privacy", "sync"]`
- `invalid_exit_code`: `1`

Metadata:

- Source: [`tests/claims/test_cli_contracts.py`](../tests/claims/test_cli_contracts.py)
- Tags: `cli` `config` `security`

## CLI-ENTRY: The `dot` CLI prints version, help, Fish completion candidates, and honors `--no-color` consistently

Status: [implemented]

Steps:

- [x] Check `--version` and root help output on stdout with zero stderr
- [x] Verify `_DOT_COMPLETE` returns command and flag candidates
- [x] Confirm `--no-color` strips ANSI escapes even when `FORCE_COLOR` is set

Records:

- Verified entry points, completions, and color override
- `subcommands`: `["context", "doctor", "login", "privacy", "pull", "status", "sync", "trust"]`

Metadata:

- Source: [`tests/claims/test_cli_contracts.py`](../tests/claims/test_cli_contracts.py)
- Tags: `cli` `contracts`
