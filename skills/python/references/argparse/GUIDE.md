---
name: argparse
description: "Design CLI contracts (streams, exits, JSON) and build stdlib argparse CLIs with Fish completions."
---

# CLI Contracts & Python CLIs

Apply [engineering/cli-contracts](../../../engineering/references/cli-contracts.md) for help, streams, exits, `NO_COLOR`, JSON, and safety.

Default to stdlib `argparse` (`0` deps, fast startup), using external frameworks only for deeply nested command trees.

## Bootstrap & Starter Layout

- Single-file scripts use [script](../script/GUIDE.md), and packages layer onto [foundation](../foundation/GUIDE.md).
- Wire `<slug> = "<package>:main"` under `[project.scripts]`.
- Copy [init-cli.py](templates/init-cli.py) to `src/<package>/__init__.py` and [main.py.template](templates/main.py.template) to `__main__.py`.
- Copy [test_smoke.py.template](templates/test_smoke.py.template) and [test_cli.py.template](templates/test_cli.py.template) to `tests/`.
- Keep `init-cli.py` lean (lazy `--version`, `--color`/`--no-color`, JSON helpers, exit `2` on bare `<slug>`).
- Split `formatting.py` past ~200 lines and add `pytest-claims` per [acceptance](../testing/acceptance.md) past tiny utilities.
- Add `patch = ["subprocess"]` only with `pytest-cov`.
- Qualify the wheel in a fresh venv checking `<slug>`, `python -m <package>`, `--help`, `--version`, and exit `2`.

## Parser, Streams & Testing

- **Isolate `Namespace`**: Build parsers inside `build_parser()` reading `os.environ.get("APP_CONFIG") or None` in `main()`.
- Bind subparsers via `set_defaults(handler=...)` and unpack `args` into typed handlers or dataclasses.
- **Exit `2` and pipe safety**: Pass `allow_abbrev=False` (`suggest_on_error=True` defaults on in modern Python).
- Validate via `choices`, `type`, `nargs`, `required`, and `parser.error(...)`, exiting cleanly on `BrokenPipeError`.
- Catch `TimeoutError` before `OSError` to emit `error_code: timeout` under `--json`.
- **Subparsers and root flags**: Pass `add_subparsers(title="commands", metavar="COMMAND", required=True)` so bare groups exit `2`.
- Pass `default=argparse.SUPPRESS` on repeated subcommand root flags so they never clobber the root value.
- **Test env and snapshots**: Call `main([...])` via `capsys` across exits `0`, `1`, `2`, `130`, `--json`, and redaction.
- Set `NO_COLOR=1` and strip `FORCE_COLOR`, `CLICOLOR_FORCE`, `CLICOLOR`, and `PYTHON_COLORS` because modern Python colors TTY help.
- Snapshot multi-command `--help` at `COLUMNS=80`.
- **Startup latency**: Defer heavy SDKs or cold subcommands via [lazy import](../language.md#modern-stdlib-and-syntax).
- Profile with `uv run python -X importtime -c 'import <package>'`.

## Dynamic Fish Completions & Compact Tables

- Avoid `argcomplete` and `rich`, storing public metadata in `CommandNode(parser, summary, actions, children)`.
- Skipping private `parser._actions` keeps strict `ty` green.
- Walk `complete(tree, argv)` handling pending values, `--`, `--flag=prefix`, flags, and positional `choices`.
- Check `is not None` (never truthiness: Fish sends `""` after a trailing space).
- Validate `~/.config/fish/completions/<slug>.fish` with `fish --no-config --no-execute`.

```python
if (current := os.environ.get("_<SLUG_UPPER>_COMPLETE")) is not None:
    for value, description in complete(tree, [*raw_argv, current]):
        sys.stdout.write(f"{value}\t{description}\n" if description else f"{value}\n")
    return
```

```fish
function __<slug>_complete
    set -g __<slug>_candidates (_<SLUG_UPPER>_COMPLETE="$(commandline --cut-at-cursor --current-token)" <slug> (commandline --cut-at-cursor --current-process --tokens-expanded)[2..])
    set -q __<slug>_candidates[1]
end
complete --command <slug> --no-files --condition __<slug>_complete --arguments '(printf "%s\n" $__<slug>_candidates)'
```

- **Tables**: Write a ~15-line `write_table(output, headers, rows, right=(), no_color=False)` in `formatting.py` using unstyled column widths.
- Join columns with two spaces, omit trailing padding on the last column, and reserve Rich/Textual (markup off) for interactive TUIs.

## External CLI Frameworks

| Framework  | Footprint / Start | Health      | Gotchas / When to Use                                                                                                                                                                                            |
| :--------- | :---------------- | :---------- | :--------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `click`    | Minimal / fast    | Pallets org | Deep groups. Read separate `result.stdout`/`stderr` in `CliRunner()` (`mix_stderr` removed).                                                                                                                     |
| `typer`    | Heavy / slow      | FastAPI org | Existing or org typed trees (pulls Pydantic + Rich). Set `rich_markup_mode=None, pretty_exceptions_enable=False` in `@app.callback()`.                                                                           |
| `cyclopts` | Moderate / slow   | Solo author | Existing repos only: `help_format="plaintext"`, `print_error=False, exit_on_error=False`, catch `CycloptsError` for exit `2`, `@app.default` exit `2`, `Parameter(negative="")`, `result_action="return_value"`. |
