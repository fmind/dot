# argparse CLI Bootstrap

Layer onto [foundation](../../foundation/GUIDE.md) for `argparse` packaged CLIs. Existing CLIs keep their layout and framework.

1. **Contract**: define behavior per [CLI defaults](../GUIDE.md#defaults-for-new-clis).
1. **Starter code**: copy [init-cli.py](../templates/init-cli.py) to `src/<package>/__init__.py` and [main.py.template](../templates/main.py.template) to `src/<package>/__main__.py`, replacing `<slug>`, `<package>`, and `<description>`.
   - Default shape includes `<slug> greet --name Ada`, lazy `--version` (`importlib.metadata`), `--no-color`, `use_color`/`style`/`write_json`, `-h`/`--help`, and exit `2` on bare `<slug>`.
   - Drop subparsers for single-command tools, and add [table & completion helpers](completions.md) only when needed, splitting formatting into `formatting.py` once a CLI grows past ~200 lines.
1. **Entry point**: add `[project.scripts]` `<slug> = "<package>:main"` in `pyproject.toml` (add `patch = ["subprocess"]` under `[tool.coverage.run]` only if you opt into `pytest-cov`).
1. **Tests & smoke check**: replace library tests with [test_smoke.py.template](../templates/test_smoke.py.template) and [test_cli.py.template](../templates/test_cli.py.template) (smoke-test via `uv run <slug> greet`), and add default `pytest-claims` black-box CLI acceptance specs under `tests/claims/` ([testing/acceptance](../../testing/references/acceptance.md)) once the CLI grows past a tiny utility.
1. **Qualify**: list tasks and top-level layout in `AGENTS.md`, pass the project gate, install the wheel in a fresh venv, and verify `<slug>`, `python -m <package>`, `--help`, `--version`, and exit `2` on invalid args outside the source tree.
