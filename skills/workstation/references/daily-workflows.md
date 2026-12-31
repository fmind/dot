---
name: daily-workflows
description: "Run dot daily workflows, context budgets, disk headroom checks, JSON errors, exit codes, and CLI traps."
---

# Daily Workflows, Context Budgets & Headroom

Installed `dot --help` owns exact subcommands, flags, and JSON fields.

Examples are local reads or previews unless marked authorized.

## Configuration and streams

- **Precedence**: `--config`, `DOT_CONFIG_PATH`, `~/.config/dot.yaml`, falling back to built-ins when the default is missing.
- **Config fail-closed**: Broken symlinks, unknown keys, or missing explicit paths fail closed.
- **Commands ignoring `dot.yaml`**: Config-free subcommands (`doctor`, `context`, `trust list`, `trust prune`) ignore `--config` and `DOT_CONFIG_PATH`, and explicit paths on `pull`, `status`, and `trust` ignore `dot.yaml`.
- **Streams & exit codes**: Data on stdout, progress/errors on stderr (`NO_COLOR` and `--no-color` disable ANSI styling), exiting `0` ok/`EPIPE`, `1` error/incomplete, `2` usage, `130` `SIGINT`, `143` `SIGTERM`.
- **JSON & quiet modes**: `-j`/`--json` emits empty stdout and stderr `{"error_code","message","hint"?}` on failures, while `-q`/`--quiet` emits only actionable findings with 0-byte stdout on clean text pass.

## Non-obvious command traps

- **`doctor`**: Checks workstation `sync` (chezmoi status, skill links, and Git SSH signing) and `agents` (host discovery, global context budget, and trust hygiene).
- **`trust`**: Refuses `$HOME` and ancestors, manages trusted GitHub owners across harnesses, and stays separate from `mise trust`.
- **`privacy`**: Scans working trees or `--staged` diffs for unapproved emails, SSH comments, hostname, unapproved Git config emails, and `privacy.deny_tokens` before pushing to public repos.
- **Completions**: `carapace` serves live Fish completions, while `dot completion` emits standard shell completion scripts.

```bash
dot doctor --json
dot config --json && dot privacy --staged -q
dot context --project . --check
dot status --fetch --json && dot trust list
# authorized mutations:
dot pull . && dot trust all ~/.local/share/chezmoi
```

## Context budgets

Measure startup discovery costs for `AGENTS.md`, skills, and subagents (`ceil(characters / 4)` tokens). Run `dot context --help` for flags.

### Budget limits & rules

- **Hard limits (strictly exclusive)**: `AGENTS.md` plus skill discovery must stay `< 5,000` tokens (`5000` fails), and subagent index entries must stay `< 2,000` tokens (`2000` fails).
- **Advisory warnings**: Primary global `AGENTS.md` above `1,500` tokens, primary local `AGENTS.md` above `1,200` tokens or `50` lines, and combined startup above `7,000` tokens warn without failing `--check`.
- **Project & source scope**: `--project <root>` defaults to `.` and checks `.agents/agents/`, `.github/agents/`, and `.pi/agents/` for shadowing, while `--source <dot-checkout>` inspects source `dot_agents/` and `skills/` without expanding host `~/` includes.
- **Flag trap**: `--quiet --details` exits `2`, so use `--details` without `-q` to inspect per-entry `DISC_TOK` and `BODY_TOK`.
- **Included and skipped paths**: Counts present confined inline `@[label](path)` includes from `AGENTS.md` (project-relative under `--project`, within `~/.agents` globally, skipping absent optional files) and skips `_*.md` partials, `synced/`, and resource subdirectories (`assets/`, `references/`, `scripts/`, `templates/`).
- **Fail-closed checks and exclusions**: Fails closed on invalid `.agents/agents.json`, broken symlinks, escaping inline includes, or duplicate `name` entries, while excluding host/plugin catalogs, ancestor `AGENTS.md`, guide loads, and runtime output.

## Disk headroom & cache hygiene

- **Stop thresholds**: Treat `< 20 GiB` free disk as a warning and `< 10 GiB` free disk or `< 1 GiB` available RAM as a hard stop before large builds, images, or models.
- **Preview caches read-only**: Check `mise ls --prunable` and `mise prune --dry-run` (candidates can still back unvisited repos), and note `uv cache prune` has no `--dry-run` (stop and restart a lock-holding service rather than passing `--force`).
- **Antigravity thread cleanup**: Periodically preview old conversation cleanup via [workstation-hosts](../../agent-harnesses/references/workstation-hosts.md#antigravity-agy) because Antigravity does not auto-prune old threads.
