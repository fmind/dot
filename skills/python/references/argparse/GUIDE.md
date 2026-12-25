---
name: argparse
description: "Design CLI contracts (streams, exits, JSON) and build stdlib argparse CLIs."
---

# CLI Contracts & Python CLIs

Define a stable human and machine CLI contract using stdlib `argparse` (`0` deps, fast cold startup).

Use [external CLI frameworks](references/cli-frameworks.md) only when deeply nested typed command trees outgrow stdlib, while [foundation](../foundation/GUIDE.md) owns packaging.

## Defaults for New CLIs

Apply [engineering/cli-contracts](../../../engineering/references/cli-contracts.md) for help, streams, exits, `NO_COLOR`/TTY, machine JSON, secrets, config precedence, and safety.

- **Python specifics**: Exit cleanly on `BrokenPipeError` and route bad input through `parser.error(...)` for exit `2`.
- Catch `TimeoutError` before `OSError` to emit `error_code` `timeout` under `--json`, and set `NO_COLOR=1` in tests because modern Python colors TTY help and errors.
- **Keep CLI modules lean**: Use `argparse` with `allow_abbrev=False` for standard CLIs and preserve side-effect-free help and version.

## Workflow

### 1. Bootstrap the package or script

- **Single-file scripts**: Use [script](../script/GUIDE.md).
- **Starter code**: Layer onto [foundation](../foundation/GUIDE.md) using [init-cli.py](templates/init-cli.py) at `src/<package>/__init__.py` and [main.py.template](templates/main.py.template) at `src/<package>/__main__.py`.
- **Default shape**: Keep [init-cli.py](templates/init-cli.py) lean with lazy `--version`, `--color`, `--no-color`, `use_color`/`style`/`write_json`/`write_json_error`, and exit `2` on bare `<slug>`.
- **No pre-parse scanning**: Stdlib `argparse` owns exit `2` usage errors while `--json` envelopes cover post-parse failures.
- **Optional helpers**: Drop subparsers for single-command tools, add [completions](references/completions.md) only when needed, and split `formatting.py` past ~200 lines.
- **Entry point and tests**: Wire `<slug> = "<package>:main"` under `[project.scripts]`, add `patch = ["subprocess"]` only with `pytest-cov`, and copy [test_smoke.py.template](templates/test_smoke.py.template) and [test_cli.py.template](templates/test_cli.py.template).
- **Acceptance specs**: Add `pytest-claims` specs under `tests/claims/` per [testing/acceptance](../testing/references/acceptance.md) past tiny utilities.
- **Qualify**: Document tasks in `AGENTS.md`, pass repo gates, install the wheel in a fresh venv, and check `<slug>`, `python -m <package>`, `--help`, `--version`, and exit `2`.

```bash
uv run <slug> greet
```

### 2. Isolate `Namespace` at the boundary

- Build parsers in `build_parser()`, bind subparsers via `set_defaults(handler=...)`, and unpack `args` into typed handlers or a typed dataclass.
- Pass `allow_abbrev=False`, noting `suggest_on_error=True` defaults on in modern Python and needs explicit opt-in or omission on older minors.

### 3. Fail invalid input with exit `2`

- Validate arguments via `choices`, `type`, `nargs`, `required`, and `parser.error(...)` so bad input exits `2` with stderr usage rather than `1`.

### 4. Test streams and snapshot `--help`

- Test `main([...])` in-process with `capsys` across exits `0`, `1`, `2`, and `130`, help and version, and piped/`NO_COLOR`/`CLICOLOR=0`.
- Cover `--json` including structured stderr error envelopes for post-parse failures, error redaction, and one `python -m <package>` smoke test.
- Snapshot multi-command `--help` under `NO_COLOR=1` and `COLUMNS=80`.

## Gotchas

### Parsers and flags

- **Subparsers**: `add_parser(name, help=...)` fills parent summaries, omitting `help` hides internal commands, and `add_subparsers(title="commands", metavar="COMMAND", required=True)` exits `2` on bare groups.
- **Repeated root flags**: Pass `default=argparse.SUPPRESS` when repeating a root flag like `--no-color` on subcommands so it never clobbers the root value.
- **Env defaults**: Build parsers inside `main()` reading `os.environ.get("APP_CONFIG") or None`.

### Output and startup

- **TTY colors in tests**: Set `NO_COLOR=1` and strip `FORCE_COLOR`, `CLICOLOR_FORCE`, `CLICOLOR`, and `PYTHON_COLORS` in tests.
- **Tables and completions**: Use [formatting & Fish completions](references/completions.md) without `argcomplete` or `rich`, reserving Rich or Textual with markup disabled on untrusted text for interactive human TUIs.
- **Startup latency**: Defer heavy SDKs or cold subcommands with PEP 810 `lazy import`, or `__lazy_modules__` on older minors.

```bash
# profile package import time:
uv run python -X importtime -c 'import <package>'
```

## Documentation

- [engineering/cli-contracts](../../../engineering/references/cli-contracts.md)
- [argparse](https://docs.python.org/3/library/argparse.html)
- [Command Line Interface Guidelines](https://clig.dev)
- [NO_COLOR](https://no-color.org/)
- [External CLI frameworks](references/cli-frameworks.md)
- [Completions and tables](references/completions.md)
