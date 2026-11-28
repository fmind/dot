# Zero-Dependency Fish Completions & Compact Tables

Generate live tab completions from `argparse` without `argcomplete`, `SLF001` private-attribute access, or drifting static files, plus an optional aligned table helper without `rich`.

## Dynamic Fish Completions (`CommandTree` Composition)

Record subcommands and registered `argparse.Action` objects in a tiny wrapper tree instead of touching private `parser._actions` or `argparse._SubParsersAction` (passes Ruff `SLF001` and strict `ty` with zero ignores):

```python
import argparse
from dataclasses import dataclass, field

COMPLETE_VAR = "_<SLUG_UPPER>_COMPLETE"


@dataclass
class CommandNode:
    parser: argparse.ArgumentParser
    summary: str = ""
    actions: list[argparse.Action] = field(default_factory=list)
    children: dict[str, "CommandNode"] = field(default_factory=dict)

    def track(self, action: argparse.Action) -> argparse.Action:
        self.actions.append(action)
        return action

    def add_child(self, name: str, parser: argparse.ArgumentParser, summary: str = "") -> "CommandNode":
        node = CommandNode(parser=parser, summary=summary)
        self.children[name] = node
        return node


def complete(root: CommandNode, words: list[str]) -> list[tuple[str, str]]:
    *done, current = words or [""]
    node, pending, pos = root, None, 0
    for word in done:
        if pending is not None:
            pending = None
        elif word == "--":
            return []
        elif word.startswith("-") and word != "-" and "=" not in word:
            opt = next((a for a in node.actions if word in a.option_strings), None)
            pending = opt if opt is not None and opt.nargs != 0 else None
        elif word in node.children and pos == 0:
            node = node.children[word]
        else:
            pos += 1
    if pending is not None:
        found = [(str(c), "") for c in pending.choices or ()]
    elif current.startswith("--") and "=" in current:
        flag, prefix = current.split("=", 1)
        opt = next((a for a in node.actions if flag in a.option_strings and a.nargs != 0), None)
        return [(f"{flag}={c}", "") for c in (opt.choices if opt else None) or () if str(c).startswith(prefix)]
    elif current.startswith("-"):
        found = [(f, " ".join((a.help or "").split())) for a in node.actions for f in a.option_strings]
    else:
        found = [(n, c.summary) for n, c in node.children.items()] if pos == 0 else []
        positionals = [a for a in node.actions if not a.option_strings]
        active = positionals[pos] if pos < len(positionals) else None
        if active is not None:
            found += [(str(c), "") for c in active.choices or ()]
    return [(val, desc) for val, desc in found if val.startswith(current)]
```

### Wire Into `main()` & Fish

Check `is not None` (never truthiness: Fish sends `""` after a trailing space) and append `current` to `raw_argv` before parsing:

```python
if (current := os.environ.get(COMPLETE_VAR)) is not None:
    for value, description in complete(tree, [*raw_argv, current]):
        sys.stdout.write(f"{value}\t{description}\n" if description else f"{value}\n")
    return
```

Emit or install `~/.config/fish/completions/<slug>.fish` (validate in CI with `fish --no-config --no-execute`):

```fish
function __<slug>_complete
    set -g __<slug>_candidates (_<SLUG_UPPER>_COMPLETE="$(commandline --cut-at-cursor --current-token)" <slug> (commandline --cut-at-cursor --current-process --tokens-expanded)[2..])
    set -q __<slug>_candidates[1]
end
complete --command <slug> --no-files --condition __<slug>_complete --arguments '(printf "%s\n" $__<slug>_candidates)'
```

## Optional Compact Table Helper (Zero Deps)

Add to `formatting.py` when a CLI renders tabular reports (pairs with `use_color` and `style` from `init-cli.py`):

```python
def write_table(
    output: IO[str],
    headers: Sequence[str],
    rows: Sequence[Sequence[str]],
    *,
    right: Collection[int] = (),
    no_color: bool = False,
) -> None:
    right_cols, color = set(right), use_color(output, no_color=no_color)
    grid = [tuple(headers), *(tuple(row) for row in rows)]
    widths = [max(len(row[i]) for row in grid) for i in range(len(headers))]
    last = len(headers) - 1

    def _cell(text: str, col: int, tone: str) -> str:
        styled = style(text, tone, enabled=color)
        if col == last and col not in right_cols:
            return styled
        pad = " " * (widths[col] - len(text))
        return f"{pad}{styled}" if col in right_cols else f"{styled}{pad}"

    output.write("  ".join(_cell(h, i, "header") for i, h in enumerate(grid[0])).rstrip() + "\n")
    for row in grid[1:]:
        output.write("  ".join(_cell(c, i, "") for i, c in enumerate(row)).rstrip() + "\n")
```
