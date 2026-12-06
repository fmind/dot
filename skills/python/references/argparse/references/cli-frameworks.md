# External CLI Frameworks (Click, Typer, & Cyclopts)

Default to stdlib `argparse` (`0` deps, `~40 ms` startup). Reach for an external CLI library only when deep command trees or reusable option groups genuinely outgrow stdlib ([CLI defaults](../GUIDE.md#defaults-for-new-clis) still govern streams, exits, and JSON):

| Framework                | Deps / Disk | Cold Exec (`--help` / run) | Maintainer Health         | When to Use                                                                    |
| :----------------------- | :---------- | :------------------------- | :------------------------ | :----------------------------------------------------------------------------- |
| **`argparse`** (default) | 0 / 0 MiB   | 33 ms / 50 ms              | CPython stdlib            | Scripts, agent CLIs, toolboxes `< ~8` commands                                 |
| **`click>=8.5`**         | 1 / 0.7 MiB | ~55 ms                     | Pallets org (1.15B DL/mo) | Deep command groups when zero transitive bloat matters                         |
| **`typer>=0.29`**        | 12 / 15 MiB | 225 ms / 228 ms            | FastAPI org (313M DL/mo)  | Existing Typer repos or org-backed typed CLI trees (pulls `pydantic` + `rich`) |
| **`cyclopts>=5.5`**      | 8 / 10 MiB  | 298 ms / 141 ms            | Solo author (95M DL/mo)   | Existing Cyclopts repos only (bus factor 1, `485 ms` import)                   |

## Gotchas When Using External Frameworks

- **Click**: compose groups with `@click.group()` and `CliRunner()` in tests (`mix_stderr=False` is removed in Click 8.2+, so capture stdout/stderr cleanly via `result.output` / `result.stderr`).
- **Typer (`0.29+`)**: dropped Click and now requires `pydantic` + `rich`. Always add `@app.callback()` (keeps subcommand structure consistent) and pass `rich_markup_mode=None, pretty_exceptions_enable=False` so Rich panels never corrupt piped or `NO_COLOR` streams.
- **Cyclopts (existing repos)**: `App(help_format="plaintext")` does **not** disable Rich box panels (`╭─ Error ─`). For clean agent/piped streams, configure `App(help_format="plaintext", help_formatter="plain", version=..., print_error=False, exit_on_error=False)`, catch `CycloptsError` to emit plain stderr + `SystemExit(2)`, add `@app.default` raising `SystemExit(2)` for bare groups (default exits `0`), and pass `Parameter(negative="")` on boolean flags like `--no-color` (avoids `--no-no-color`). Test via `app(["subcmd", "--flag"], result_action="return_value")`.

Docs: [Click](https://click.palletsprojects.com/) · [Typer](https://typer.tiangolo.com/) · [Cyclopts](https://cyclopts.readthedocs.io/en/stable/).
