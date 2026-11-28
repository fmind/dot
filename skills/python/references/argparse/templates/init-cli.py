"""<description>."""

from __future__ import annotations

import argparse
import json
import os
import sys
from collections.abc import Callable, Collection, Sequence
from pathlib import Path
from typing import IO, TYPE_CHECKING, Any

if TYPE_CHECKING:
    __version__: str

_STYLES: dict[str, str] = {
    "bold": "1",
    "dim": "2",
    "header": "1;34",
    "pass": "1;32",
    "warn": "1;33",
    "fail": "1;31",
    "accent": "36",
}


def __getattr__(name: str) -> str:
    """Resolve package version lazily so normal startup skips importlib.metadata."""
    if name == "__version__":
        from importlib.metadata import version

        return version("<slug>")
    raise AttributeError(f"module {__name__!r} has no attribute {name!r}")


class CLIError(Exception):
    """Operational failure carrying a safe, redacted recovery message."""


class _VersionAction(argparse.Action):
    """Print package version lazily without paying metadata cost on every command."""

    def __init__(self, option_strings: Sequence[str], dest: str = argparse.SUPPRESS, **kwargs: Any) -> None:
        super().__init__(option_strings=option_strings, dest=dest, default=argparse.SUPPRESS, nargs=0, **kwargs)

    def __call__(
        self,
        parser: argparse.ArgumentParser,
        namespace: argparse.Namespace,
        values: str | Sequence[Any] | None,
        option_string: str | None = None,
    ) -> None:
        del namespace, values, option_string
        sys.stdout.write(f"{__getattr__('__version__')}\n")
        parser.exit()


def use_color(output: IO[str], *, no_color: bool = False) -> bool:
    """Enable ANSI styling for interactive terminals, respecting --no-color, NO_COLOR, FORCE_COLOR, and TERM=dumb."""
    if no_color or os.environ.get("NO_COLOR"):
        return False
    if os.environ.get("FORCE_COLOR") not in (None, "", "0") or os.environ.get("CLICOLOR_FORCE") not in (None, "", "0"):
        return True
    if os.environ.get("TERM") == "dumb":
        return False
    return bool(hasattr(output, "isatty") and output.isatty())


def style(text: str, tone: str, *, enabled: bool = True) -> str:
    """Wrap text in a standard ANSI SGR style when enabled."""
    if not enabled or not text or (code := _STYLES.get(tone)) is None:
        return text
    return f"\x1b[{code}m{text}\x1b[0m"


def write_json(output: IO[str], document: object) -> None:
    """Emit pretty UTF-8 JSON on interactive terminals and compact single-line JSON on pipes."""
    compact = not (hasattr(output, "isatty") and output.isatty())
    separators = (",", ":") if compact else None
    output.write(json.dumps(document, indent=None if compact else 2, separators=separators, ensure_ascii=False) + "\n")


def write_table(
    output: IO[str],
    headers: Sequence[str],
    rows: Sequence[Sequence[str]],
    *,
    right: Collection[int] = (),
    cell_style: Callable[[int, int, str], str] | None = None,
    no_color: bool = False,
) -> None:
    """Render a compact df-style aligned table with two-space column gaps and optional TTY styling."""
    right_cols = set(right)
    color = use_color(output, no_color=no_color)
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
    for row_idx, row in enumerate(grid[1:]):
        parts = [_cell(cell, i, cell_style(row_idx, i, cell) if cell_style else "") for i, cell in enumerate(row)]
        output.write("  ".join(parts).rstrip() + "\n")


def _non_empty_name(value: str) -> str:
    """Reject blank names at parse time so argparse exits 2 with a clear message."""
    if not value.strip():
        raise argparse.ArgumentTypeError("must not be empty")
    return value


def greet(name: str = "world", *, as_json: bool = False, no_color: bool = False) -> None:
    """Print a greeting in plain text or machine-readable JSON."""
    if not name.strip():
        raise ValueError("name must not be empty")
    message = f"Hello, {name}!"
    if as_json:
        write_json(sys.stdout, {"greeting": message})
        return
    color = use_color(sys.stdout, no_color=no_color)
    sys.stdout.write(f"Hello, {style(name, 'bold', enabled=color)}!\n")


def build_parser() -> argparse.ArgumentParser:
    """Define every command in one place; help and usage errors derive from it."""
    parser = argparse.ArgumentParser(
        prog="<slug>", description="<description>.", allow_abbrev=False, suggest_on_error=True
    )
    parser.add_argument("--version", action=_VersionAction, help="Print the version and exit")
    parser.add_argument("--no-color", dest="no_color", action="store_true", help="Disable ANSI color output")
    commands = parser.add_subparsers(title="commands", metavar="COMMAND", required=True)
    command = commands.add_parser(
        "greet", help="Print a greeting", description="Print a greeting.", allow_abbrev=False, suggest_on_error=True
    )
    command.add_argument("--name", default="world", type=_non_empty_name, metavar="NAME", help="Name to greet")
    command.add_argument("--json", action="store_true", dest="as_json", help="Emit JSON output on stdout")
    command.add_argument(
        "--no-color",
        dest="no_color",
        action="store_true",
        default=argparse.SUPPRESS,
        help="Disable ANSI color output",
    )
    command.set_defaults(handler=lambda args: greet(name=args.name, as_json=args.as_json, no_color=args.no_color))
    return parser


def main(argv: Sequence[str] | None = None) -> None:
    """Entry point invoked by the `<slug>` console script or `uv run`."""
    raw_argv = list(sys.argv[1:] if argv is None else argv)
    args = build_parser().parse_args(raw_argv)
    try:
        args.handler(args)
        sys.stdout.flush()
    except BrokenPipeError:
        if sys.stdout is not None and sys.stdout is sys.__stdout__:
            with Path(os.devnull).open("wb") as devnull:
                os.dup2(devnull.fileno(), sys.stdout.fileno())
        return
    except KeyboardInterrupt as error:
        raise SystemExit(130) from error
    except CLIError as error:
        prefix = style("Error:", "fail", enabled=use_color(sys.stderr, no_color="--no-color" in raw_argv))
        sys.stderr.write(f"{prefix} {error}\n")
        raise SystemExit(1) from error
    except OSError as error:
        prefix = style("Error:", "fail", enabled=use_color(sys.stderr, no_color="--no-color" in raw_argv))
        sys.stderr.write(f"{prefix} {type(error).__name__}. Check permissions or paths and retry.\n")
        raise SystemExit(1) from error
