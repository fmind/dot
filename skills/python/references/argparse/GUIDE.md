---
name: argparse
description: "Design CLI contracts (streams, exits, JSON) and build stdlib argparse CLIs."
---

# CLI Contracts & Python CLIs

Define a stable human + machine CLI contract in any language, and default to stdlib `argparse` (0 deps, ~40 ms cold startup). Reach for [external CLI frameworks](references/cli-frameworks.md) (`click` or `typer`) only when deeply nested typed command trees truly outgrow stdlib. [foundation](../foundation/GUIDE.md) owns packaging.

## Defaults for New CLIs

Apply the full contract below (epilogs, XDG, `NO_COLOR`, `--dry-run`, help snapshots) to published multi-command CLIs, and keep small standalone scripts minimal (clean subcommands, exit codes, stdout/stderr separation, and `--json` when requested). Preserve existing public contracts. Side-effect-free help/version, consent, markup escaping, and error redaction apply universally:

- **Shape, help, & version**: explicit subcommands for toolboxes, single command for one focused job. `-h`/`--help` and eager `--version` work without credentials, network, config, or side effects (`0` on explicit help, and `2` + stderr usage on invalid args or bare command groups). Keep root `--help` concise with exit codes. Put read-only vs mutating notes, env defaults (`[env: FOO]`), `--json` schema names, and 2-3 examples in subcommand `epilog`.
- **Streams, exits, & JSON**: send data to stdout, and write progress, diagnostics, and redacted recovery errors (cause + next command) to stderr (`-v`/`--verbose` emits stderr progress only, never tracebacks or secrets). Stick to universal exit codes (`0` ok, `1` failure, `2` usage, `130` `SIGINT`, `143` `SIGTERM`), exit cleanly on `BrokenPipeError`, and classify richer errors via `error_code` inside `--json`. Emit one schema-stable JSON object on stdout (pretty on TTY, compact on pipes, and empty stdout + stderr error + non-zero exit on failure), and support `-` for stdin/stdout where natural.
- **Secrets, config, & XDG**: pass secrets via stores, protected files, hidden TTY prompts, or stdin (never CLI args). Precedence: flags > `<APP>_*` env > project config > user config > defaults (validated lazily per command). Store state under XDG dirs (`XDG_CONFIG_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`), and add `platformdirs` only when cross-platform paths outgrow a small helper.
- **TTY, color, & safety**: detect stdout/stderr TTY separately, honor `NO_COLOR`/`TERM=dumb`/`--no-color`, disable spinners/pagers on pipes, escape untrusted markup, expose flags for required inputs, never prompt on non-TTY stdin (`--no-input`), and require `-n`/`--dry-run` plus confirmation or `--yes` on destructive actions.

## Workflow

1. **Bootstrap**: follow [bootstrap](references/bootstrap.md) for packaged CLIs, or [script](../script/GUIDE.md) for single-file scripts.
1. **Isolate `Namespace` at the boundary**: build parsers in `build_parser()`, bind subparsers via `set_defaults(handler=...)`, and unpack `args` into typed handlers (`lambda args: greet(name=args.name)` checks arity and keyword names under `ty`, or construct a typed dataclass at the boundary when strict value-type verification matters). Pass `allow_abbrev=False` and `suggest_on_error=True` (`3.14+`, guarded via `if hasattr(parser, "suggest_on_error"):` on `3.10-3.13`).
1. **Fail invalid input with exit `2`**: use `choices`, `type`, `nargs`, `required`, and `parser.error(...)` (exits `2` with stderr usage, never `1`).
1. **Test streams & snapshot `--help`**: test `main([...])` in-process with `capsys` across exits `0`/`1`/`2`/`130`, side-effect-free help/version, piped/`NO_COLOR`, `--json` schemas, and error redaction, plus one `python -m <package>` smoke test. For multi-command CLIs, snapshot `--help` under `NO_COLOR=1` and `COLUMNS=80` against a golden file.

## Gotchas

- **Subparsers & repeated root flags**: `add_parser(name, help=...)` fills parent summaries (omit `help` to hide internal commands). `add_subparsers(title="commands", metavar="COMMAND", required=True)` avoids `{a,b,c}` noise and exits `2` on bare groups. When repeating a root flag like `--no-color` on subcommands, pass `default=argparse.SUPPRESS` on the subcommand so it never clobbers the root value. Otherwise, never reuse a root option's `dest`.
- **Env defaults & colors**: build parsers inside `main()` reading `os.environ.get("APP_CONFIG") or None`. Python `3.14+` colors TTY help/errors (`NO_COLOR`, `FORCE_COLOR`, `PYTHON_COLORS`): set `NO_COLOR=1` and strip forcing vars in tests.
- **Tables, completions, & startup**: use [formatting & Fish completions](references/completions.md) (zero-dependency table + dynamic completions without `argcomplete` or `rich`). Add `rich`/`textual` (markup/emoji disabled on untrusted text) only for interactive human TUIs, never agent CLIs. Profile startup via `uv run python -X importtime -c 'import <package>'` and defer heavy SDKs in handlers or `__lazy_modules__` (`3.15+`).

## Documentation

- [argparse](https://docs.python.org/3/library/argparse.html) · [Command Line Interface Guidelines](https://clig.dev) · [NO_COLOR](https://no-color.org/) · [External CLI frameworks](references/cli-frameworks.md) · [Completions & tables](references/completions.md)
