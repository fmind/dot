# External CLI Frameworks (Click, Typer, & Cyclopts)

Reach for an external CLI library only when deep command trees outgrow stdlib `argparse`, while [CLI defaults](../GUIDE.md#defaults-for-new-clis) still govern streams, exits, and JSON.

| Framework                | Footprint | Startup | Maintainer Health | When to Use                                                                    |
| :----------------------- | :-------- | :------ | :---------------- | :----------------------------------------------------------------------------- |
| **`argparse`** (default) | Zero deps | Fast    | CPython stdlib    | Scripts, agent CLIs, toolboxes `< ~8` commands                                 |
| **`click`**              | Minimal   | Fast    | Pallets org       | Deep command groups when zero transitive bloat matters                         |
| **`typer`**              | Heavy     | Slow    | FastAPI org       | Existing Typer repos or org-backed typed CLI trees (pulls `pydantic` + `rich`) |
| **`cyclopts`**           | Moderate  | Slow    | Solo author       | Existing Cyclopts repos only (bus factor 1)                                    |

## Gotchas When Using External Frameworks

- **Click**: Compose groups with `@click.group()` and read separate `result.stdout` and `result.stderr` in `CliRunner()` tests since `mix_stderr` was removed.
- **Typer**: Dropped Click and requires Pydantic plus Rich, so add `@app.callback()` with `rich_markup_mode=None, pretty_exceptions_enable=False` to keep piped and `NO_COLOR` streams clean.
- **Cyclopts error formatting**: Use `App(help_format="plaintext", help_formatter="plain", version=..., print_error=False, exit_on_error=False)` and catch `CycloptsError` to emit plain stderr with `SystemExit(2)`.
- **Cyclopts groups and flags**: Add `@app.default` raising `SystemExit(2)` for bare groups and pass `Parameter(negative="")` on flags like `--no-color`.
- Test with `app(["subcmd", "--flag"], result_action="return_value")`.

## Documentation

- [Click](https://click.palletsprojects.com/)
- [Typer](https://typer.tiangolo.com/)
- [Cyclopts](https://cyclopts.readthedocs.io/en/stable/)
