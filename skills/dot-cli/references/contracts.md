---
name: contracts
description: "Resolve configuration, JSON output, and exit codes."
---

# Dot Contracts

Contracts for `dot` configuration resolution, exit codes, and versioned JSON envelopes.

## Configuration

### Precedence and schema

- **Lookup order**: `--config`, then `DOT_CONFIG_PATH`, then `~/.config/dot.yaml` (missing default uses built-ins, missing explicit path fails).
- **Schema defaults**: `schema_version: 3` covers `auth`, `pull`, `trust`, and `privacy` backed by `dot/internal/config/policy.go` and local `privacy.allowed_tokens`.
- **`auth` overrides**: `auth.workspace.extra_scopes` extends bundled Workspace scopes up to 50 total, while native CLIs own credentials.

### Validation and privacy config

- **Strict validation**: Unknown or retired keys fail closed with their key path.
- **Commands ignoring `dot.yaml`**: `--help`, `--version`, `check`, `completion`, `context`, `doctor --headroom`, `review`, `secret`, `sync`, and `tool` ignore `dot.yaml`.
- **`dot privacy` loading**: Reads `~/.config/dot.yaml` (or `--config`), `~/.config/dot.*.yaml`, and `~/.config/git/config.*` without strict schema checks, exiting `1` on malformed YAML or missing explicit `--config`.

## Streams and Exit Codes

- **Streams**: Stdout emits data, stderr emits progress, prompts, and errors.
- **Exit codes**: `0` ok or `EPIPE`, `1` error or incomplete, `2` usage, `130` `SIGINT`, `143` `SIGTERM`.
- **JSON output**: `-j`/`--json` emits one JSON object on stdout (indented on TTY, compact when piped) and never masks pre-report failures.
- **JSON error envelope**: With `--json` (always on `dot review` and `dot tool github baseline`), failures leave stdout empty and emit `{"error_code","message","hint"?}` on stderr (`usage_error`, `timeout`, `not_git_work_tree`, `runtime_error`).

## JSON Selectors

| Command                      | Selectors and notes                                                                                                                                                                            |
| ---------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `dot check skill --json`     | `.root`, `.files_scanned`, `.skipped_binary_or_large[]`, `.finding_count`, `.findings.{symlinks,executables_outside_scripts,orphan_pyc,unsafe_chars,risky_patterns,unscanned_or_truncated}`.   |
| `dot config --json`          | `.path`, `.source` (`file` or `defaults`), `.config`                                                                                                                                           |
| `dot doctor --json`          | `.scope`, `.passed`, `.checks[]` (`name`, `status`, `group`, optional `condition`, `path`, `details`). `-q` keeps `fail`/`warn`.                                                               |
| `dot login --json`           | With `--check` or `--dry-run`: `.mode` (`check` or `dry_run`), `.passed` (on `check`), `.providers[]` (`provider`, `status`/`error` or `commands`). `-q` keeps non-ready providers on `check`. |
| `dot pull --json`            | `.passed`, `.repositories[]` (`path`, `branch`, `commits`, `ahead`, `dirty`, `no_upstream`, `error`, `skipped`). `-q` keeps actionable repositories.                                           |
| `dot review`                 | Emits validated `structured_output` JSON (`verdict`, `summary`, `findings`, `deletions`, `unverified`) from `agy --json-schema`, and JSON error envelopes on stderr.                           |
| `dot status --json`          | `.repositories[]` (`needs_attention`), `complete`, `needs_attention`, `remote_state`. Supports `-q`.                                                                                           |
| `dot sync --json`            | Apply or `--check` (rejects `--diff --json`): `.mode` (`apply` or `check`), `.changed`, `.passed`, `.results[]`. `-q` keeps `changed` results.                                                 |
| `dot tool <domain> <action>` | Compiled skill helpers (`diagrams`, `finops`, `github`, `gws`, `html`, `mail`, `proposal`). See `--help` for schemas.                                                                          |
| `dot trust --json`           | Check, dry-run, or apply: `.mode` (`check`, `dry_run`, or `apply`), `.passed`, `.harnesses[]`, `.folders[]`, optional `.projects[]` and `.skipped[]`. `-q` omits `already_trusted`/`skipped`.  |
| `dot context --json`         | `.budgets.{global,local}`, `.subagent_budgets.{global,local}`, `.totals`, `.duplicates`, `.duplicate_subagents`, `.warnings`, `.passed`, `.entries` (`-q` trims `.entries` to `[]`).           |
| `dot privacy --json`         | `.targets[]` (`path`, `passed`, `findings`), `.passed`. `-q` keeps failing targets.                                                                                                            |
| `dot secret --json`          | With `--check` or `--list`: `.mode`, `.passed`, `.secrets[]` (`name`, `status`, optional `source`, `mode`, `error`).                                                                           |

### Special check semantics

- **`dot context`**: `--quiet --details` exits `2`.
- **`dot login <provider> --check`**: Prints `provider: ready | login needed | unknown (...)` and exits `1` unless every provider is ready.
- **`dot review`**: Rejects `--effort` combined with an effort-suffixed `--model` and exits `2` on invalid flags, `1` on preflight or abnormal `agy` verdicts, and `0` on valid verdicts.
- **`dot trust --check PATH`**: Resolves relative CLI paths, ignores relative entries stored inside harness files, exits `1` if any installed harness lacks trust or no harness is installed, and rejects `all` with exit `2`.
