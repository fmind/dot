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
- **Explicit path overrides**: Explicit paths on `pull`, `status`, and `check` ignore implicit `dot.yaml`.
- **Streams**: Data on stdout, progress/errors on stderr (`--color=always` rejects `--no-color`).
- **Exit codes**: `0` ok/`EPIPE`, `1` error/incomplete, `2` usage, `130` `SIGINT`, `143` `SIGTERM`.
- **JSON mode**: `-j`/`--json` emits empty stdout and stderr `{"error_code","message","hint"?}` on failures.
- **Quiet mode**: `-q`/`--quiet` emits only actionable findings, with 0-byte stdout on clean text pass.

## Non-obvious command traps

- **`check`**: Exits `1` on broken locks, missing baselines, `dot` coupling, or drift, and warns (`0`) on pin lag.
- **`review`**: Supports `--harness agy|pi|copilot` (`factcheck` requires `agy`).
- Rejects `--effort` with suffixed `--model`, `--base` in `factcheck`, and invalid `--allow-repo-mcp` (`2`). See [headless-review](../../subagent/references/headless-review.md).
- **`trust`**: Refuses `$HOME` and ancestors, registers `trust.agy_projects` as `local-<slug>`, and stays separate from `mise trust`.
- **`dot gws <action>`**: Compiled first-party helpers (`dot gws drive-upload`, `dot gws docs-text`).
- **Completions**: `carapace` serves live Fish completions, with `dot_config/carapace/specs/` bridging first-party `urfave/cli` CLIs.

## Core commands

```bash
dot doctor --json && dot doctor --headroom
dot check -q
dot config --check -q && dot privacy --staged -q
dot review --base origin/main --agent code --agent security --fail-on block --json
dot status --fetch --json && dot trust list
# authorized mutations:
dot pull . && dot trust all ~/.local/share/chezmoi
```
