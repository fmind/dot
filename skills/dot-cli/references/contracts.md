---
name: contracts
description: "Resolve configuration, JSON output, and exit codes."
---

# Dot Contracts

Contracts for `dot` configuration, exit codes, and JSON envelopes.

## Configuration

- **Precedence**: `--config`, `DOT_CONFIG_PATH`, `~/.config/dot.yaml`. Missing default uses built-ins, while a broken symlink or missing explicit path fails.
- **Schema**: `auth`, `pull`, `trust`, `privacy`, `review` (`policy.go`, `allowed_tokens`, `review.{model,effort,timeout}`). Unknown keys fail closed.
- **Extra Workspace scopes**: `auth.workspace.extra_scopes` adds up to 50 total scopes. Native CLIs own credentials.
- **Ignores `dot.yaml`**: `--help`, `--version`, `check diff`, `check mise`, `check skill`, `completion`, `context`, `secret`, `sync`, `tool` (`2` on `-c`).
- **`pull`, `status`, `check repo`**: Use `dot.yaml` without paths. Explicit paths ignore implicit `dot.yaml` but validate `-c`.
- **`dot privacy`**: Strictly validates `dot.yaml`, `dot.*.yaml`, and explicit `-c` before scanning (`1` on error).

## Streams and Exit Codes

- **Streams**: Data on stdout, progress, prompts, and errors on stderr.
- **Exits**: `0` ok/`EPIPE`, `1` error/incomplete, `2` usage, `130` `SIGINT`, `143` `SIGTERM`.
- **JSON**: `-j`/`--json` emits one deterministic JSON object (indented on TTY, compact on pipe).
- **Color**: Global `--color=auto|always|never` (`--color=always` rejects `--no-color`).
- **Timeouts**: `--timeout` overrides probe/repo limits on `doctor`, `login`, `status`, and `pull`.
- **JSON errors**: Empty stdout and stderr `{"error_code","message","hint"?}`.
- **Always-JSON errors**: `tool github baseline` and `tool gws {chat-body,docs-text,mail-draft}` emit JSON by default (`-j`/`--json` is a no-op).
- **Optional JSON errors**: `drive-upload`, `tool go covcheck`, `tool mise upgrade`, and `check mise` accept `-j`/`--json`.
- **Error codes**: `usage_error`, `not_found`, `conflict`, `timeout`, `not_git_work_tree`, `io_error`, `runtime_error`.

## JSON Selectors

| Command       | Key selectors (`-q` filters actionable items)                                                                                                          |
| ------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `check diff`  | `.root`, `.base`, `.resolved_ref`, `.passed`, `.finding_count`, `.findings[]?` (`--staged`, `-q` omits empty findings).                                |
| `check mise`  | `.passed`, `.targets[]`, `.fixable[]`, `.unfixed[]` (`--dir`, `--global`, `-q` omits unfixed).                                                         |
| `check repo`  | `.source`, `.passed`, `.total`, `.drifted`, `.repositories[]` (`stack`, `tier`, `drifts[]`, `warnings[]`, `--tier auto\|lean\|standard`).              |
| `check skill` | `.root`, `.files_scanned`, `.skipped_binary_or_large[]`, `.finding_count`, `.findings` (`-q` omits empty buckets, silent when clean in text).          |
| `config`      | Show (`show`): `.overrides[]`, `.config`, `.policy?` (`-q` omits `.policy`). `--check`: `.files[]`. `init`: `.created`, `.overwritten`.                |
| `context`     | `.budgets`, `.subagent_budgets`, `.totals`, `.duplicates`, `.duplicate_subagents`, `.warnings`, `.passed`, `.entries?` (`-q` trims JSON, `--details`). |
| `doctor`      | `.scope`, `.passed`, `.checks[]` (`name`, `status`, `group`, `details?`), `.caches[]?` (`--only`, `--only auth` probes logins).                        |
| `login`       | `--check`: `.mode`, `.passed`, `.providers[]`. `--dry-run`: `.mode`, `.providers[]` (`status`, `account?`, `project?`, `scopes`).                      |
| `privacy`     | `.targets[]` (`path`, `passed`, `findings`), `.passed`.                                                                                                |
| `pull`        | `.passed`, `.repositories[]` (`path`, `branch`, `commits?`, `ahead?`, `dirty?`, `no_upstream?`, `error?`, `skipped?`).                                 |
| `review`      | Text default. `-j`: verdict JSON (or `{"verdict","agents":[...]}`), `--fail-on`, `--dry-run`, `-q` (trims commands, deletions, unverified, evidence).  |
| `secret`      | Subcommands: `check`, `delete` (`rm`), `exec`, `list` (`ls`), `set`. JSON: `.mode`, `.passed`, `.secrets[]` (`name`, `status`, `source?`).             |
| `status`      | `.repositories[]` (`needs_attention`, `stashes?`), `.complete`, `.needs_attention`, `.remote_state`.                                                   |
| `sync`        | `.mode` (`apply\|check\|dry_run`), `.changed`, `.passed`, `.results[]` (rejects `--diff --json`, `--dry-run --check\|--diff`).                         |
| `tool`        | `github` (`baseline`), `go` (`covcheck`), `gws` (`chat-body`, `docs-text`, `drive-upload`, `mail-draft`), `mise` (`upgrade`).                          |
| `trust`       | Default apply/dry-run: `.mode`, `.passed`, `.harnesses[]`, `.folders[]`. Subcommands: `check`, `list` (`ls`), `prune` (`--dry-run`).                   |

## Special Semantics

- **`dot check diff`**: `--staged` rejects `--base` (`2`).
- **`dot config`**: `-q`/`--quiet` omits policy catalog without `--check`, or shows failing files with `--check`. `init` returns `conflict` (`1`) without `--force`.
- **`dot context`**: `--quiet --details` exits `2`.
- **`dot doctor`**: `--details` requires `--headroom`, no `--quiet` (`2`). `--only` takes `auth`, `secrets`, `sync`, `systemd`, `docker`, `resources`, `tools`, `install`, `agents`.
- **`dot review`**: Rejects `--effort` with suffixed `--model`, `--base` in `factcheck`, and invalid `--allow-repo-mcp` (`2`).
- **`dot review --fail-on`**: `block` or `revise` exits `1` when met.
- **`dot trust`**: `check` rejects `all` (`2`). `list` (`ls`) exits `1` on forbidden (`.entries[]`, `.projects[]`). `prune` (`--dry-run`) emits `.pruned[]`, `.pruned_projects[]`, `.manual_forbidden[]?`.
