---
name: cli-contracts
description: "Design language-agnostic CLI contracts: help, streams, exit codes, NO_COLOR/TTY, machine JSON, secrets, config precedence, and safety."
---

# CLI Contracts

Define a stable human and machine CLI contract in any language before choosing flags or libraries.

Apply the full contract below to published multi-command CLIs, keep small standalone scripts minimal, and always preserve side-effect-free help and version, consent, markup escaping, and error redaction.

## Commands and Help

- **Command shape**: Use explicit subcommands for multi-action toolboxes and a single command for one job.
- **Side-effect-free help and version**: Make `-h`, `--help`, and `--version` work with zero credentials, network, or side effects, exiting `0` on help and `2` on bad args or bare command groups.
- **Subcommand epilogs**: Keep root `--help` concise with exit codes, and document read-only vs mutating behavior, `[env: FOO]` defaults, `--json` schema, and 2 to 3 examples on subcommands.

## Streams, Exits, and JSON

- **Clean stream split**: Write requested data to stdout and send progress plus redacted recovery errors with cause and next command to stderr.
- **Safe verbosity**: Never let `-v` or debug flags dump raw tracebacks, auth headers, or secrets on external streams.
- **Standard exit codes**: Exit `0` on success, `1` on runtime failure, `2` on usage errors, `130` on `SIGINT`, and `143` on `SIGTERM`, closing cleanly on broken pipes.
- **Pipe conventions**: Support `-` for stdin and stdout when streaming files or payloads.
- **Machine JSON contract**: Keep plain text as the default everywhere and require explicit `--json`, never auto-flipping format on non-TTY pipes or ambient agent env vars.
- **JSON formatting**: Emit one schema-stable JSON object on stdout, pretty on interactive TTYs and compact on pipes or `TERM=dumb`.
- **JSON failures**: Keep stdout empty on pre-report failures and emit a JSON error envelope (`error_code`, `message`, optional `hint`) on stderr when `--json` is active.
- **Streaming NDJSON**: Reserve single-object `--json` for bounded probes and expose `--jsonl` with one compact JSON object per line for streaming, log, or large list commands.
- **Clean streaming stops**: Callers can then pipe to `head` and stop cleanly on `SIGPIPE`.
- **Deterministic additive JSON**: Sort list and map outputs stably and wrap JSON payloads in top-level objects rather than bare arrays so fields like `truncated` or `warnings` can be added without breaking callers.
- **Bounded output**: Cap list, search, and log commands by default with `--limit`, emitting `truncated` and `total` metadata in JSON and a one-line footer in text so large outputs never flood agent context windows.
- **Structured error taxonomy**: Standardize snake_case `error_code` values including `usage_error`, `auth_required`, `not_found`, `conflict`, `timeout`, `io_error`, and `runtime_error`.
- **Branch without parsing prose**: Agents can then branch on failure cause using `error_code`.

## Secrets, Config, and TTY Safety

- **Secret input**: Accept secrets from secret stores, protected files, hidden TTY prompts, or stdin, never CLI flags or argv.
- **Config precedence and XDG**: Resolve flags over `<APP>_*` env over project config over user config over defaults with lazy validation, storing user state under XDG directories.
- **Separate TTY and color checks**: Detect stdout and stderr TTY independently.
- **Color flags**: Honor optional `--color=auto|always|never` where explicit `always` overrides `NO_COLOR` and non-TTY while `--no-color` aliases `never`.
- **Color env vars**: Respect `NO_COLOR`, `FORCE_COLOR` or `CLICOLOR_FORCE`, `CLICOLOR=0`, and `TERM=dumb`.
- **Non-TTY behavior**: Disable decoration, spinners, pagers, and prompts on non-TTY streams without silently flipping text output to JSON.
- **Safe interactivity**: Escape untrusted markup, expose flags for required inputs, and never prompt on non-TTY stdin with `--no-input` support.
- **Mutating action safety**: Require `-n`/`--dry-run` emitting structured planned actions under `--json` plus confirmation or `--yes` on destructive or mutating actions.
- **Bounded timeouts**: Expose `--timeout` with a safe default and propagate cancellation on network or subprocess CLIs, failing closed with `error_code` `timeout` instead of hanging headless callers.
- **Help contract snapshots**: Snapshot multi-command `--help` output under `NO_COLOR=1` and `COLUMNS=80` to catch accidental UX drift.

## Documentation

- [Command Line Interface Guidelines](https://clig.dev)
- [NO_COLOR standard](https://no-color.org/)
- [python/argparse](../../python/references/argparse/GUIDE.md)
- [go/cli](../../go/references/cli/GUIDE.md)
