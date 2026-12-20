---
name: contracts
description: "Resolve configuration, JSON output, and exit codes."
---

# Dot Contracts

Config precedence: `--config` → `DOT_CONFIG_PATH` → `~/.config/dot.yaml` (a missing default uses built-ins, while an explicit missing path fails). Defaults use `schema_version: 3` (`auth`, `pull`, `trust`, `privacy`), backed by bundled `policy.py` scope catalogs and machine-local `privacy.allowed_tokens`.

- **`auth` overrides**: `auth.workspace.extra_scopes` extends bundled Workspace scopes up to 50 total. Native CLIs own credentials.
- **Strict validation**: unknown or retired keys fail closed with their key path. `--help`, `context`, `doctor --headroom`, and `sync` ignore `dot.yaml` completely.
- **`privacy` config loading**: `dot privacy` skips strict `dot.yaml` schema validation but still reads `dot.yaml` (and explicit `--config`) as a YAML mapping for workstation tokens, failing closed (exit `1`) on malformed YAML or a missing explicit `--config`.

Stdout carries requested data, and stderr carries progress, prompts, and errors. Exit codes: `0` success, `1` operational failure or incomplete result, `2` usage error, `130` interruption. JSON reports use a versioned `schema` envelope (indented on TTY, compact when piped) and never turn pre-report failures into empty success.

## JSON selectors

| Command              | Schema               | Data selector                                                                                                                                                                                                                                                          |
| -------------------- | -------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `dot doctor --json`  | `dot.diagnostics/v1` | `.checks[]` (`name`, `status`, `group`, optional `condition`, `path`, `details`), `.passed`. `-q` keeps `fail`/`warn`.                                                                                                                                                 |
| `dot pull --json`    | `dot.pull/v1`        | `.repositories[]`, `.complete` (records success).                                                                                                                                                                                                                      |
| `dot status --json`  | `dot.status/v1`      | `.repositories[]` (`needs_attention`), top-level `complete`, `needs_attention`, `remote_state` (`fetched` on `--fetch`).                                                                                                                                               |
| `dot context --json` | `dot.context/v6`     | `.budgets.{global,local}`, `.subagent_budgets.{global,local}`, `.totals`, `.duplicates`, `.duplicate_subagents`, `.passed`. `-q` emits only `schema`, `passed`, `budgets`, `subagent_budgets`, `duplicates`, `duplicate_subagents`, and `--quiet --details` exits `2`. |
| `dot privacy --json` | `dot.privacy/v1`     | `.targets[]` (`path`, `passed`, `findings`), `.passed`. `-q` keeps failing targets.                                                                                                                                                                                    |
| `dot sync --json`    | `dot.sync/v1`        | `.source`, `.changed`, `.results[]` (`spec`, `target`, `status`, optional `reason`). `-q` keeps `changed` specs, and `--diff` with `--json` or `--quiet` exits `2`.                                                                                                    |

`dot login <provider> --check` prints `provider: ready | login needed | unknown (...)` and exits `1` unless all are ready. `dot trust --check PATH` verifies trust read-only across installed harnesses and exits `1` if any harness lacks trust, uses a relative path, or no harness is installed (rejects `all` with exit `2`).
