---
name: daily-workflows
description: "Run dot daily workflows, resolve config, JSON errors, exit codes, and non-obvious CLI traps."
---

# Daily Workflows & Contracts

Installed `dot --help` owns exact flags and JSON fields. Examples are local reads or previews unless marked authorized.

## Configuration and streams

- **Precedence**: `--config`, `DOT_CONFIG_PATH`, `~/.config/dot.yaml`. Missing default uses built-ins, while broken symlinks or missing explicit paths fail.
- **Strict schema**: Unknown keys fail closed (`auth`, `pull`, `trust`, `privacy`, `review`, `allowed_tokens`, `review.{model,effort,timeout}`).
- **`dot privacy` validation**: Strictly validates `dot.yaml`, `dot.*.yaml`, and explicit `-c` (`1` on error).
- **Commands ignoring `dot.yaml`**: `--help`, `--version`, `check diff`, `check mise`, `check skill`, `completion`, `context`, `secret`, `sync`, and `tool` (`2` on `-c`).
- **Explicit paths**: On `pull`, `status`, and `check repo`, explicit paths ignore implicit `dot.yaml` while still validating `-c`.
- **Streams & exits**: Data on stdout, progress/errors on stderr (`--color=always` rejects `--no-color`).
- **Exit codes**: `0` ok/`EPIPE`, `1` error/incomplete, `2` usage, `130` `SIGINT`, `143` `SIGTERM`.
- **JSON errors**: `-j`/`--json` emits empty stdout and stderr `{"error_code","message","hint"?}` on failures.
- **Error codes**: `usage_error`, `not_found`, `conflict`, `timeout`, `not_git_work_tree`, `io_error`, and `runtime_error`.
- **Always-JSON commands**: `tool github baseline` and `tool gws {chat-body,docs-text,mail-draft}` always emit JSON (`-j` is a no-op).
- **Optional JSON commands**: `drive-upload`, `tool go covcheck`, `tool mise upgrade`, and `check mise` accept `-j`.

## Non-obvious command traps

- **`check diff`**: `--staged` rejects `--base` (`2`). Scans diffs and untracked tests for skips, suppressions, and weakened gates.
- **`check mise`**: Warns on unfixed `mise.lock` advisories and fails on fixable ones (`--dir`, `--global`).
- **`config`**: `-q` omits `.policy` without `--check`, or shows failing files with `--check`. `init` returns `conflict` (`1`) without `--force`.
- **`context`**: `--quiet --details` exits `2`. See [context](context.md).
- **`doctor`**: `--details` requires `--headroom` and no `--quiet` (`2`), while `--headroom` rejects `--fix`/`--deep`.
- **`doctor --only`**: Accepts `auth`, `secrets`, `sync`, `systemd`, `docker`, `resources`, `tools`, `install`, and `agents`.
- **`review`**: Rejects `--effort` with suffixed `--model`, `--base` in `factcheck`, and invalid `--allow-repo-mcp` (`2`).
- **`review --fail-on`**: `block` or `revise` exits `1` when met. See [headless-review](../../agent-harnesses/references/headless-review.md).
- **`secret`**: Subcommands `check`, `delete` (`rm`), `exec`, `list` (`ls`), `set` (rejects `UV_PUBLISH_TOKEN`).
- **`sync`**: Rejects `--diff --json` and `--dry-run --check|--diff`. `chezmoi apply` runs `run_onchange_after_*` hooks, and `sync completions` writes Fish completions.
- **`trust`**: Refuses `$HOME` and ancestors, `check` rejects `all` (`2`), and `list` (`ls`) exits `1` on forbidden.
- **Trust scoping**: Registers `trust.agy_projects` as `local-<slug>`, separate from `mise trust`.

## Core commands

```bash
dot doctor --json && dot doctor --headroom --details   # mise run doctor chains chezmoi + mise; witr --json for stuck ports
dot check repo -q && dot check diff --staged -q && dot check mise --global
dot check skill <dir>                                  # static audit per code-security/skill-security-review
dot config --check -q && dot config init --dry-run
dot review --base origin/main --agent code --agent security --fail-on block --json
dot status --fetch --json && dot privacy --staged -q && dot pull --dry-run -q
dot sync --dry-run --json && dot trust list && dot trust prune --dry-run
# authorized mutations:
dot pull . && dot trust all ~/.local/share/chezmoi
```

## Skill helpers and completions

- **`dot tool <domain> <action>`**: `github` (`baseline`), `go` (`covcheck`), `gws` (`chat-body`, `docs-text`, `drive-upload`, `mail-draft`), and `mise` (`upgrade`).
- **`dot completion fish`**: Emits declarative `complete -c dot` rules, and `dot sync completions` writes active Fish completions.
