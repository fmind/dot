---
name: argparse
description: "Design CLI contracts (streams, exits, JSON) and build stdlib argparse CLIs."
---

# CLI Contracts & Python CLIs

Define a stable human and machine CLI contract in any language, defaulting to stdlib `argparse` (0 deps, ~40 ms cold startup).

Reach for [external CLI frameworks](references/cli-frameworks.md) (`click` or `typer`) only when deeply nested typed command trees truly outgrow stdlib, while [foundation](../foundation/GUIDE.md) owns packaging.

## Defaults for New CLIs

Apply [engineering/cli-contracts](../../../engineering/references/cli-contracts.md) for help, streams, exits, `NO_COLOR`/TTY, machine JSON, secrets, config precedence, and safety.

- **Python specifics**: Exit cleanly on `BrokenPipeError`, route bad input through `parser.error(...)` for exit `2`, and set `NO_COLOR=1` in tests since Python `3.14+` colors TTY help and errors.
- **Keep CLI modules lean**: Use `argparse` (`allow_abbrev=False`, ~40 ms cold start) for standard CLIs, preserving existing public contracts and side-effect-free help and version.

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

- [engineering/cli-contracts](../../../engineering/references/cli-contracts.md)
- [argparse](https://docs.python.org/3/library/argparse.html)
- [Command Line Interface Guidelines](https://clig.dev)
- [NO_COLOR](https://no-color.org/)
- [External CLI frameworks](references/cli-frameworks.md)
- [Completions and tables](references/completions.md)
