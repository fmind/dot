# Zero-Dependency Dynamic Fish Completions

Generate live tab completions directly from an `argparse` parser tree without `argcomplete` or static completion files that drift when flags change.

## Pattern

1. **Expose the tree**: either wrap `ArgumentParser` with `children` and `arguments` (like `fmind/dot`'s `command.py`), or walk standard `parser._actions` (`_SubParsersAction.choices` for subcommands, `option_strings` for flags, `choices` for option/positional values).
1. **Resolve candidates on a hidden env hook**: check `_<SLUG>_COMPLETE` at the start of `main()` before parsing. Emit `<value>\t<description>\n` lines on stdout and return `0` without loading config or heavy imports.
1. **Keep completion rules faithful**:
   - Stop completing options after `--`.
   - When the previous token is a value-taking flag (`nargs != 0`), emit only its `choices` (or nothing for free-form paths/strings).
   - For `--flag=<prefix>`, emit `f"{flag}={choice}"` for matching choices.
   - For tokens starting with `-`, emit option flags with single-line help descriptions.
   - Otherwise emit subcommand names (before the first positional) plus active positional `choices`.

```python
COMPLETE_VAR = "_<SLUG_UPPER>_COMPLETE"

def complete(root: argparse.ArgumentParser, words: list[str]) -> list[tuple[str, str]]:
    *done, current = words or [""]
    parser, pending, pos = root, None, 0
    for word in done:
        if pending is not None:
            pending = None
        elif word == "--":
            return []
        elif word.startswith("-") and "=" not in word:
            opt = next((a for a in parser._actions if word in a.option_strings), None)
            pending = opt if opt is not None and opt.nargs != 0 else None
        else:
            subs = next((a.choices for a in parser._actions if isinstance(a, argparse._SubParsersAction)), {})
            if word in subs and pos == 0:
                parser = subs[word]
            else:
                pos += 1
    # Match pending.choices, --flag=prefix, -flags, or subcommands/positionals against `current`.
    ...
```

## Fish Hook

Install `~/.config/fish/completions/<slug>.fish` (or emit it via `<slug> completions fish`):

```fish
function __<slug>_complete
    set -g __<slug>_candidates (_<SLUG_UPPER>_COMPLETE="$(commandline --cut-at-cursor --current-token)" <slug> (commandline --cut-at-cursor --current-process --tokens-expanded)[2..])
    set -q __<slug>_candidates[1]
end
complete --command <slug> --no-files --condition __<slug>_complete --arguments '(printf "%s\n" $__<slug>_candidates)'
```

## Verification

- Unit-test `complete()` across root subcommands, `--` flag prefixes, `--flag=`, value choices, and `--` stop-parsing.
- Validate the Fish snippet in CI with `fish --no-config --no-execute`.
