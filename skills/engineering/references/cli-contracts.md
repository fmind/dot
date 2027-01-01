---
name: cli-contracts
description: "Design language-agnostic CLI contracts: help, streams, exit codes, NO_COLOR/TTY, machine JSON, secrets, config precedence, and safety."
---

# CLI Contracts

Define a stable human and machine CLI contract before choosing flags or libraries.

Apply the full contract below to published multi-command CLIs, keeping standalone scripts minimal while preserving safe help, version, consent, escaping, and redaction.

## Commands and help

- **Command shape**: Use explicit subcommands for multi-action toolboxes and a single command for one job.
- **Side-effect-free help and version**: Make `-h`, `--help`, and `--version` run without credentials, network, or side effects, exiting `0` on help and `2` on bad args.
- **Subcommand epilogs**: Keep root `--help` concise with exit codes, noting mutating behavior, `[env: FOO]` defaults, `--json` schema, and examples on subcommands.

## Streams, exits, and JSON

- **Clean stream split**: Write requested data to stdout and send progress plus redacted recovery errors (cause and next command) to stderr.
- **Safe verbosity**: Never let `-v` or debug flags dump raw tracebacks, auth headers, or secrets to external streams.
- **Standard exit codes**: Exit `0` on success, `1` on runtime failure, `2` on usage errors, `130` on `SIGINT`, and `143` on `SIGTERM`, closing cleanly on `SIGPIPE`.
- **Pipe conventions**: Support `-` for stdin and stdout when streaming files or payloads.
- **No auto-JSON**: Keep plain text default everywhere and require explicit `--json`, never auto-flipping format on non-TTY pipes or agent env vars.
- **JSON formatting**: Emit one schema-stable JSON object on stdout, pretty on interactive TTYs and compact on pipes or `TERM=dumb`.
- **JSON failures**: Keep stdout empty on pre-report failures and emit `{"error_code", "message", "hint"}` on stderr whenever `--json` has been parsed (before invalid flags or on semantic errors), without hand-rolling shadow argv prescanners to support `--json` after malformed flags.
- **Streaming NDJSON**: Expose `--jsonl` with one compact object per line for logs or large lists so callers can pipe to `head` and stop on `SIGPIPE`.
- **Additive sorted JSON**: Sort list and map outputs stably and wrap payloads in top-level objects so fields like `truncated` or `warnings` remain additive.
- **Bounded output**: Cap list, search, and log commands with `--limit`, emitting `truncated` and `total` in JSON or a one-line text footer.
- **Error taxonomy**: Standardize snake_case `error_code` values (`usage_error`, `auth_required`, `not_found`, `conflict`, `timeout`, `io_error`, `runtime_error`).
- **Machine branching**: Agents can branch on `error_code` instead of parsing stderr prose.

## Secrets, config, and TTY safety

- **Secret input**: Accept secrets from secret stores, protected files, hidden TTY prompts, or stdin, never CLI flags or argv.
- **Config precedence and XDG**: Resolve flags over `<APP>_*` env over project config over user config over defaults with lazy validation under XDG directories.
- **Independent TTY checks**: Detect stdout and stderr TTY separately, disabling decoration, spinners, pagers, and prompts on non-TTY streams.
- **Color controls (when emitting ANSI color)**: Support `--no-color`, `NO_COLOR`, and `TERM=dumb` as the baseline, adding `--color=auto|always|never`, `FORCE_COLOR`, or `CLICOLOR*` only when styling warrants them.
- **Safe interactivity**: Escape untrusted markup, expose flags for required inputs, and never prompt on non-TTY stdin with `--no-input`.
- **Mutating safety**: Require confirmation or `--yes` for destructive, irreversible, or remote high-impact actions, and `-n`/`--dry-run` (structured planned actions under `--json`) for batch, destructive, or remote mutations.
- **Bounded timeouts**: Expose `--timeout` with a safe default, propagate cancellation, and fail closed with `error_code` `timeout` instead of hanging.
- **Help snapshots**: Snapshot multi-command `--help` under `NO_COLOR=1` and `COLUMNS=80` to catch UX drift.
