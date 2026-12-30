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
- **Explicit path overrides**: Explicit paths on `pull` and `status` ignore implicit `dot.yaml`.
- **Streams**: Data on stdout, progress/errors on stderr (`--color=always` rejects `--no-color`).
- **Exit codes**: `0` ok/`EPIPE`, `1` error/incomplete, `2` usage, `130` `SIGINT`, `143` `SIGTERM`.
- **JSON mode**: `-j`/`--json` emits empty stdout and stderr `{"error_code","message","hint"?}` on failures.
- **Quiet mode**: `-q`/`--quiet` emits only actionable findings, with 0-byte stdout on clean text pass.

## Non-obvious command traps

- **`doctor`**: Checks workstation `secrets` (file permissions and Git SSH signing), `sync` (chezmoi status and skill links), and `agents` (host discovery, global context budget, and trust hygiene).
- **`trust`**: Refuses `$HOME` and ancestors, manages trusted GitHub owners across harnesses, and stays separate from `mise trust`.
- **`privacy`**: Scans working trees or `--staged` diffs for private identifiers, local paths, and configured patterns before pushing to public repos.
- **`harness`**: Launches `agy`, `copilot`, or `pi` with clean global mise shims and non-interactive defaults.
- **Completions**: `carapace` serves live Fish completions, with `dot_config/carapace/specs/` bridging first-party `urfave/cli` CLIs.

## Core commands

```bash
dot doctor --json
dot config --json && dot privacy --staged -q
dot context --project . --check
dot status --fetch --json && dot trust list
# authorized mutations:
dot pull . && dot trust all ~/.local/share/chezmoi
```
