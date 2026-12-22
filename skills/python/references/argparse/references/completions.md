# Zero-Dependency Fish Completions & Compact Tables

Generate live tab completions from `argparse` without `argcomplete`, private-attribute access, or drifting static files, plus an optional aligned table helper without `rich`.

## Dynamic Fish Completions (`CommandTree` Composition)

- **Record public command metadata**: Store subcommands and `argparse.Action` objects in `CommandNode(parser, summary, actions, children)` instead of touching private `parser._actions` so strict `ty` stays green.
- **Walk completion state**: Implement `complete(tree: CommandNode, argv: Sequence[str]) -> list[tuple[str, str]]` to handle pending option values, `--` stops, `--flag=prefix`, flags with normalized help, and positional `choices`.

### Wire Into `main()` & Fish

Check `is not None` (never truthiness: Fish sends `""` after a trailing space) and append `current` to `raw_argv` before parsing:

```python
if (current := os.environ.get("_<SLUG_UPPER>_COMPLETE")) is not None:
    for value, description in complete(tree, [*raw_argv, current]):
        sys.stdout.write(f"{value}\t{description}\n" if description else f"{value}\n")
    return
```

Install `~/.config/fish/completions/<slug>.fish` (validate in CI with `fish --no-config --no-execute`):

```fish
function __<slug>_complete
    set -g __<slug>_candidates (_<SLUG_UPPER>_COMPLETE="$(commandline --cut-at-cursor --current-token)" <slug> (commandline --cut-at-cursor --current-process --tokens-expanded)[2..])
    set -q __<slug>_candidates[1]
end
complete --command <slug> --no-files --condition __<slug>_complete --arguments '(printf "%s\n" $__<slug>_candidates)'
```

## Optional Compact Table Helper (Zero Deps)

- **Helper signature**: Pair `use_color` and `style` from `init-cli.py` with a ~15-line `write_table(output, headers, rows, right=(), no_color=False)` helper in `formatting.py`.
- **Width calculation**: Compute column widths from unstyled text via `max(len(row[i]))` so ANSI escapes never skew alignment.
- **Alignment and spacing**: Right-align columns listed in `right`, left-align others, omit trailing padding on the last column, and join columns with two spaces.
