---
name: argparse
description: "Design CLI contracts (streams, exits, JSON) and build stdlib argparse CLIs."
---

# CLI Contracts & Python CLIs

Define a stable human and machine CLI contract in any language, defaulting to stdlib `argparse` (0 deps, ~40 ms cold startup).

Reach for [external CLI frameworks](references/cli-frameworks.md) (`click` or `typer`) only when deeply nested typed command trees truly outgrow stdlib, while [foundation](../foundation/GUIDE.md) owns packaging.

## Defaults for New CLIs

Apply the full contract below (epilogs, XDG, `NO_COLOR`, `--dry-run`, help snapshots) to published multi-command CLIs, and keep small standalone scripts minimal (clean subcommands, exit codes, stdout/stderr separation, and `--json` when requested).

Preserve existing public contracts, and always apply side-effect-free help and version, consent, markup escaping, and error redaction.

### Commands and help

- **Command shape**: Use explicit subcommands for toolboxes and a single command for one job.
- **Side-effect-free help and version**: Make `-h`/`--help` and `--version` work with zero credentials, network, or side effects (`0` on help, `2` plus stderr usage on bad args or bare groups).
- **Subcommand epilogs**: Keep root `--help` concise with exit codes, and put read-only vs mutating notes, `[env: FOO]` defaults, `--json` schemas, and 2 to 3 examples in subcommand `epilog`.

### Streams, exits, and JSON

- **Streams**: Send data to stdout, and send progress and redacted recovery errors (cause plus next command) to stderr (`-v` never emits tracebacks or secrets).
- **Exit codes and pipes**: Use standard exits (`0` ok, `1` failure, `2` usage, `130` `SIGINT`, `143` `SIGTERM`), exit cleanly on `BrokenPipeError`, and support `-` for stdin and stdout.
- **Machine JSON**: Emit one schema-stable JSON object on stdout (pretty on TTY, compact on pipes), classify errors via `error_code`, and leave stdout empty with a stderr error on pre-report failure.

### Secrets, config, and TTY safety

- **Secret input**: Pass secrets via stores, protected files, hidden TTY prompts, or stdin (never CLI args).
- **Config precedence and XDG**: Apply flags > `<APP>_*` env > project config > user config > defaults (validated lazily), and store state in XDG dirs (`platformdirs` only when needed).
- **TTY, color, and non-interactive safety**: Detect stdout and stderr TTY separately, honor `NO_COLOR`/`TERM=dumb`/`--no-color`, disable spinners and pagers on pipes, escape untrusted markup, expose flags for required inputs, never prompt on non-TTY stdin (`--no-input`), and require `-n`/`--dry-run` plus confirmation or `--yes` on destructive actions.

## Workflow

### 1. Bootstrap the package or script

- Follow [bootstrap](references/bootstrap.md) for packaged CLIs, or [script](../script/GUIDE.md) for single-file scripts.

### 2. Isolate `Namespace` at the boundary

- Build parsers in `build_parser()`, bind subparsers via `set_defaults(handler=...)`, and unpack `args` into typed handlers or a typed dataclass.
- Pass `allow_abbrev=False` (Python `3.15+` enables `suggest_on_error=True` by default; on `3.14` set it explicitly, while `3.10`-`3.13` raises `TypeError` on the kwarg).

### 3. Fail invalid input with exit `2`

- Validate arguments via `choices`, `type`, `nargs`, `required`, and `parser.error(...)` so bad input exits `2` with stderr usage rather than `1`.

### 4. Test streams and snapshot `--help`

- Test `main([...])` in-process with `capsys` across exits `0`, `1`, `2`, and `130`, help and version, piped/`NO_COLOR`, `--json`, and error redaction, plus one `python -m <package>` smoke test.
- Snapshot multi-command `--help` under `NO_COLOR=1` and `COLUMNS=80`.

## Gotchas

### Parsers and flags

- **Subparsers**: `add_parser(name, help=...)` fills parent summaries (omit `help` to hide internal commands), and `add_subparsers(title="commands", metavar="COMMAND", required=True)` exits `2` on bare groups.
- **Repeated root flags**: Pass `default=argparse.SUPPRESS` when repeating a root flag like `--no-color` on subcommands so it never clobbers the root value.
- **Env defaults**: Build parsers inside `main()` reading `os.environ.get("APP_CONFIG") or None`.

### Output and startup

- **TTY colors in tests**: Python `3.14+` colors TTY help and errors (`NO_COLOR`, `FORCE_COLOR`, `PYTHON_COLORS`), so set `NO_COLOR=1` and strip forcing vars in tests.
- **Tables and completions**: Use [formatting & Fish completions](references/completions.md) (zero-dep tables and dynamic completions without `argcomplete` or `rich`), reserving `rich` or `textual` (markup disabled on untrusted text) strictly for interactive human TUIs.
- **Startup latency**: Profile with `uv run python -X importtime -c 'import <package>'` and defer heavy SDKs or cold subcommands with PEP 810 `lazy import` (`3.15+`) or `__lazy_modules__` (`3.14`/`3.15`).

## Documentation

- [argparse](https://docs.python.org/3/library/argparse.html)
- [Command Line Interface Guidelines](https://clig.dev)
- [NO_COLOR](https://no-color.org/)
- [External CLI frameworks](references/cli-frameworks.md)
- [Completions and tables](references/completions.md)
