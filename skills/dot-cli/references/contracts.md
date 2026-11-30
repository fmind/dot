---
name: contracts
description: "Resolve configuration, JSON output, and exit codes."
---

# Dot Contracts

Config precedence: `--config` → `DOT_CONFIG_PATH` → `~/.config/dot.yaml` (missing default uses built-ins; explicit missing path fails). Defaults use `schema_version: 3` (`audit`, `auth`, `pull`, `trust`, `privacy`), backed by bundled `policy.yaml` scope catalogs and machine-local `privacy.allowed_tokens`.

- **`audit` & `auth` overrides**: `audit` tunes profile (`fmind` or `generic`), advisory smell thresholds, and per-rule severities (`ignore`, `warn`, `fail`). `auth.workspace.extra_scopes` extends bundled Workspace scopes up to 50 total; native CLIs own credentials.
- **Strict validation**: unknown or retired keys fail closed with their key path. `--help`, `context`, and `doctor --headroom` ignore config and still work when `dot.yaml` is malformed.

Stdout carries requested data; stderr carries progress, prompts, and errors. Exit codes: `0` success, `1` operational failure or incomplete result, `2` usage error, `130` interruption. JSON reports use a versioned `schema` envelope (indented on TTY, compact when piped) and never turn pre-report failures into empty success.

## JSON selectors

| Command              | Schema               | Data selector                                                                                                                                                                                                                                                       |
| -------------------- | -------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `dot audit --json`   | `dot.audit/v2`       | `.profile`, `.repos[]` (`name`, `path`, `status`, `agents_tokens`, `metrics`, `findings`; `-q` keeps repos with findings), `.ok`.                                                                                                                                   |
| `dot doctor --json`  | `dot.diagnostics/v1` | `.checks[]` (`name`, `status`, `group`, optional `condition`, `path`, `details`; `-q` keeps `fail`/`warn`), `.passed`.                                                                                                                                              |
| `dot pull --json`    | `dot.pull/v1`        | `.repositories[]`; `.complete` records success.                                                                                                                                                                                                                     |
| `dot status --json`  | `dot.status/v1`      | `.repositories[]` (`needs_attention`), top-level `complete`, `needs_attention`, `remote_state` (`fetched` on `--fetch`).                                                                                                                                            |
| `dot context --json` | `dot.context/v6`     | `.budgets.{global,local}`, `.subagent_budgets.{global,local}`, `.totals`, `.duplicates`, `.duplicate_subagents`, `.passed` (`-q` emits only `schema`, `passed`, `budgets`, `subagent_budgets`, `duplicates`, `duplicate_subagents`; `--quiet --details` exits `2`). |
| `dot privacy --json` | `dot.privacy/v1`     | `.targets[]` (`path`, `passed`, `findings`; `-q` keeps failing targets), `.passed`.                                                                                                                                                                                 |

`dot login <provider> --check` prints `provider: ready | login needed | unknown (...)` and exits `1` unless all are ready.
