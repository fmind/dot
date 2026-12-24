---
name: contracts
description: "Resolve configuration, JSON output, and exit codes."
---

# Dot Contracts

Contracts for `dot` configuration, exit codes, and JSON envelopes.

## Configuration

- **Precedence**: `--config`, `DOT_CONFIG_PATH`, `~/.config/dot.yaml` (missing default uses built-ins, missing explicit path fails).
- **Schema (`schema_version: 3`)**: `auth`, `pull`, `trust`, and `privacy` (`policy.go` + local `privacy.allowed_tokens`). Unknown or retired keys fail closed.
- **Extra Workspace scopes**: `auth.workspace.extra_scopes` extends bundled scopes up to 50 total. Native CLIs own credentials.
- **Ignores `dot.yaml`**: `--help`, `--version`, `check diff`, `check skill`, `completion`, `context`, `doctor --headroom`, `review`, `secret`, `sync`, `tool`.
- **`check repo`**: Reads `dot.yaml` when no repository paths are passed, and ignores it when paths are explicit.
- **`dot privacy`**: Reads `~/.config/dot.yaml`, `~/.config/dot.*.yaml`, and `~/.config/git/config.*` leniently, exiting `1` on malformed YAML or missing explicit `--config`.

## Streams and Exit Codes

- **Streams**: Data on stdout, progress, prompts, and errors on stderr.
- **Exits**: `0` ok or `EPIPE`, `1` error or incomplete, `2` usage, `130` `SIGINT`, `143` `SIGTERM`.
- **JSON**: `-j`/`--json` emits one deterministic JSON object (indented on TTY, compact on pipe).
- **JSON errors**: On failure (always on `review`, `tool github baseline`, `tool gws {chat-body,docs-text,pages}`, and `tool mail draft`), stdout is empty and stderr emits `{"error_code","message","hint"?}`.
- **Error codes**: `usage_error`, `auth_required`, `not_found`, `conflict`, `timeout`, `not_git_work_tree`, `io_error`, `runtime_error`.

## JSON Selectors

| Command                  | Key selectors (`-q` filters actionable items)                                                                                               |
| ------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------- |
| `check diff`             | `.root`, `.base`, `.resolved_ref`, `.passed`, `.finding_count`, `.findings[]` (`path`, `kind`, `detail`).                                   |
| `check repo`             | `.source`, `.passed`, `.total`, `.drifted`, `.repositories[]` (`name`, `path`, `stack`, `passed`, `drifts[]`, `warnings[]`).                |
| `check skill`            | `.root`, `.files_scanned`, `.skipped_binary_or_large[]`, `.finding_count`, `.findings.{symlinks,executables_outside_scripts,...}`.          |
| `config`                 | `.path`, `.source`, `.config`.                                                                                                              |
| `context`                | `.budgets.{global,local}`, `.subagent_budgets.{global,local}`, `.totals`, `.duplicates`, `.duplicate_subagents`, `.warnings`, `.entries`.   |
| `doctor`                 | `.scope`, `.passed`, `.checks[]` (`name`, `status`, `group`, `condition?`, `path?`, `details?`), `.caches[]?` (`--headroom --details`).     |
| `login`                  | `.mode`, `.passed?`, `.providers[]` (`provider`, `status`/`error?`, `missing_scopes?`, `excess_scopes?`, `forbidden_scopes?`, `commands?`). |
| `privacy`                | `.targets[]` (`path`, `passed`, `findings`), `.passed`.                                                                                     |
| `pull`                   | `.passed`, `.repositories[]` (`path`, `branch`, `commits`, `ahead`, `dirty`, `no_upstream`, `error`, `skipped`).                            |
| `review`                 | Validated verdict JSON (or `{"verdict","agents":[...]}` on multi-`--agent`). Defaults to `gemini-helium` at `medium` effort.                |
| `secret`                 | `--check`/`--delete`/`--list`: `.mode`, `.passed`, `.secrets[]` (`name`, `status`, `source?`, `mode?`, `error?`).                           |
| `status`                 | `.repositories[]` (`needs_attention`), `.complete`, `.needs_attention`, `.remote_state`.                                                    |
| `sync`                   | `.mode`, `.changed`, `.passed`, `.results[]` (rejects `--diff --json`).                                                                     |
| `tool <domain> <action>` | `diagrams`, `finops`, `github`, `gws`, `html`, `mail`, `mise`, `proposal`. All accept `-j`/`--json`.                                        |
| `trust`                  | `.mode`, `.passed`, `.harnesses[]`, `.folders[]`, `.projects[]?`, `.skipped[]?`.                                                            |

## Special Semantics

- **`dot context`**: `--quiet --details` exits `2`.
- **`dot doctor`**: `--details` requires `--headroom` and rejects `--quiet` (`2`).
- **`dot review`**: Rejects `--effort` with effort-suffixed `--model` (`2`), `--base` in `factcheck` mode (`2`), and `--allow-repo-mcp` in `factcheck` mode or with non-built-in agents (`2`).
- **`dot trust --check PATH`**: Resolves relative paths, ignores relative harness entries, exits `1` if untrusted, and rejects `all` (`2`).
