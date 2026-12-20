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
- **Machine JSON contract**: Emit one schema-stable JSON object on stdout, pretty on TTY and compact on pipes, with `error_code` on structured errors and empty stdout on pre-report failures.

## Secrets, Config, and TTY Safety

- **Secret input**: Accept secrets from secret stores, protected files, hidden TTY prompts, or stdin, never CLI flags or argv.
- **Config precedence and XDG**: Resolve flags over `<APP>_*` env over project config over user config over defaults with lazy validation, storing user state under XDG directories.
- **Separate TTY and color checks**: Detect stdout and stderr TTY independently, honor `NO_COLOR`, `TERM=dumb`, and `--no-color`, and disable spinners and pagers on pipes.
- **Safe interactivity**: Escape untrusted markup, expose flags for required inputs, never prompt on non-TTY stdin with `--no-input` support, and require `-n`/`--dry-run` plus confirmation or `--yes` on destructive actions.
- **Help contract snapshots**: Snapshot multi-command `--help` output under `NO_COLOR=1` and `COLUMNS=80` to catch accidental UX drift.

## Documentation

- [Command Line Interface Guidelines](https://clig.dev)
- [NO_COLOR standard](https://no-color.org/)
- Companion guides: [python/argparse](../../python/references/argparse/GUIDE.md), [go/cli](../../go/references/cli/GUIDE.md).
