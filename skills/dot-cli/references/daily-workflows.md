---
name: daily-workflows
description: "Run dot daily workflows, resolve config, JSON errors, exit codes, and non-obvious CLI traps."
---

# Daily Workflows & Contracts

Installed `dot --help` owns exact subcommands, flags, and JSON fields. Examples are local reads or previews unless marked authorized.

## Configuration and streams

- **Precedence**: `--config`, `DOT_CONFIG_PATH`, `~/.config/dot.yaml`, falling back to built-ins when the default is missing.
- **Config fail-closed**: Broken symlinks, unknown keys, or missing explicit paths fail closed.
- **Commands ignoring `dot.yaml`**: Subcommands without `--config` in `dot <cmd> --help` exit `2` on `-c`.
- **Explicit path overrides**: Explicit paths on `pull`, `status`, and `check repo` ignore implicit `dot.yaml`.
- **Streams**: Data on stdout, progress/errors on stderr (`--color=always` rejects `--no-color`).
- **Exit codes**: `0` ok/`EPIPE`, `1` error/incomplete, `2` usage, `130` `SIGINT`, `143` `SIGTERM`.
- **JSON mode**: `-j`/`--json` emits empty stdout and stderr `{"error_code","message","hint"?}` on failures.
- **Quiet mode**: `-q`/`--quiet` emits only actionable findings, with 0-byte stdout on clean text pass.

## Non-obvious command traps

- **`check repo`**: Exits `1` on broken locks, missing baselines, `dot` coupling, or drift, and warns (`0`) on pin lag.
- **`review`**: Supports `--harness agy|pi|copilot` (`factcheck` requires `agy`, `copilot` rejects `none`/`max` effort).
- Rejects `--effort` with suffixed `--model`, `--base` in `factcheck`, and invalid `--allow-repo-mcp` (`2`). See [headless-review](../../subagent/references/headless-review.md).
- **`secret` (retiring)**: Standardize new secrets on [fnox](../../mise/references/fnox.md). Legacy `dot secret exec` requires `--` before the command (`dot secret --help`).
- **`trust`**: Refuses `$HOME` and ancestors, registers `trust.agy_projects` as `local-<slug>`, and stays separate from `mise trust`.
- **`dot tool <domain> <action>`**: Compiled first-party helpers (`dot tool gws drive-upload`, `dot tool gws docs-text`).
- Inspect available helpers via `dot tool --help`.
- **Completions**: `dot completion fish` emits declarative Fish rules, and `dot sync completions` writes active completions.

## Core commands

```bash
dot doctor --json && dot doctor --headroom
dot check repo -q
dot config --check -q && dot privacy --staged -q
dot review --base origin/main --agent code --agent security --fail-on block --json
dot status --fetch --json && dot sync --dry-run --json && dot trust list
# authorized mutations:
dot pull . && dot trust all ~/.local/share/chezmoi
```
