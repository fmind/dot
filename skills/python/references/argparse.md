---
name: argparse
description: "Build stdlib argparse CLIs (plus click/typer deltas) honoring shared CLI contracts."
---

# Python CLIs (`argparse`, `click`, `typer`)

Apply [engineering/cli-contracts](../../engineering/references/cli-contracts.md) for help, streams, exits, `NO_COLOR`, JSON, and safety.

Default to stdlib `argparse` (`0` deps, fast startup), preserving `click` or `typer` on existing customer CLIs.

## Starter & `argparse` defaults

- **Entry point**: Wire `<slug> = "<package>:main"` under `[project.scripts]`, expose `main(argv: Sequence[str] | None = None) -> int` in `src/<package>/__init__.py`, and invoke `raise SystemExit(main())` in `__main__.py`.
- **Isolate `Namespace`**: Build parsers inside `build_parser()`, bind subparsers via `set_defaults(handler=...)`, and unpack `args` into typed handlers.
- **Exit `2` parsing**: Pass `allow_abbrev=False` and `add_subparsers(title="commands", metavar="COMMAND", required=True)`.
- **Pipe & timeout safety**: Exit cleanly on `BrokenPipeError` and catch `TimeoutError` before `OSError`.
- **Subcommand root flags**: Pass `default=argparse.SUPPRESS` on repeated subcommand root flags so they never clobber root values.
- **Tests**: Test `main([...])` via `capsys` across exits `0`/`1`/`2`/`130`, `--json`, redaction, and `python -m <package> --version`.
- **Color test env**: Set `NO_COLOR=1` and strip `FORCE_COLOR`/`CLICOLOR*`/`PYTHON_COLORS` in tests.
- **Startup latency**: Defer heavy SDKs with `lazy import` (Python 3.15+, or in-function imports on older runtimes) and profile via `uv run python -X importtime -c 'import <package>'`.

## External CLI frameworks (client / deep trees)

| Framework | Footprint / Start | Gotchas / When to Use                                                                                             |
| :-------- | :---------------- | :---------------------------------------------------------------------------------------------------------------- |
| `click`   | Minimal / fast    | Deep command groups. Read separate `result.stdout`/`stderr` in `CliRunner()`.                                     |
| `typer`   | Heavy / slow      | Existing typed customer trees. Set `rich_markup_mode=None, pretty_exceptions_enable=False` on `typer.Typer(...)`. |
