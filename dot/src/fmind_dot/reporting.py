"""Readable text reports and stable machine-readable output."""

import json
import os
import re
import shutil
from collections.abc import Callable, Collection, Generator, Sequence
from contextlib import contextmanager
from pathlib import Path
from typing import IO, Any

_ANSI_SGR = re.compile(r"\x1b\[[0-9;]*m")
_STYLES: dict[str, str] = {
    "bold": "1",
    "dim": "2",
    "header": "1;34",
    "pass": "1;32",
    "warn": "1;33",
    "fail": "1;31",
    "skip": "2",
    "accent": "36",
}


def _clip_ansi(line: str, width: int) -> str:
    """Clamp one ANSI-styled line to `width` visible columns without splitting SGR escapes."""
    if width < 4 or len(_ANSI_SGR.sub("", line)) <= width:
        return line
    out: list[str] = []
    vis = pos = 0
    limit = width - 1
    had_ansi = False
    for match in _ANSI_SGR.finditer(line):
        seg = line[pos : match.start()]
        if vis + len(seg) >= limit:
            out.append(seg[: max(0, limit - vis)])
            break
        out.append(seg)
        vis += len(seg)
        out.append(match.group(0))
        had_ansi = True
        pos = match.end()
    else:
        out.append(line[pos : pos + max(0, limit - vis)])
    out.append("…")
    if had_ansi:
        out.append("\x1b[0m")
    return "".join(out)


def is_tty(stream: object) -> bool:
    """Return True when stream is an interactive terminal without raising on closed/custom streams."""
    isatty = getattr(stream, "isatty", None)
    if not callable(isatty):
        return False
    try:
        return bool(isatty())
    except OSError, ValueError:
        return False


@contextmanager
def status_line(stream: IO[str], message: str, *, no_color: bool = False) -> Generator[None]:
    """Show a transient dim progress line on interactive stderr, cleared cleanly before results print."""
    active = is_tty(stream) and os.environ.get("TERM") != "dumb"
    if not active:
        yield
        return
    text = style(message, "dim", enabled=use_color(stream, no_color=no_color))
    stream.write(f"\r{text}")
    stream.flush()
    try:
        yield
    finally:
        stream.write("\r\x1b[K")
        stream.flush()


def use_color(output: IO[str], *, no_color: bool = False) -> bool:
    """Enable ANSI styling for interactive terminals, respecting --no-color, NO_COLOR, FORCE_COLOR, and TERM=dumb."""
    if no_color or os.environ.get("NO_COLOR"):
        return False
    if os.environ.get("FORCE_COLOR") not in (None, "", "0") or os.environ.get("CLICOLOR_FORCE") not in (None, "", "0"):
        return True
    if os.environ.get("TERM") == "dumb":
        return False
    return is_tty(output)


def style(text: str, tone: str, *, enabled: bool = True) -> str:
    """Wrap text in a standard ANSI SGR style when enabled."""
    if not enabled or not text or (code := _STYLES.get(tone)) is None:
        return text
    return f"\x1b[{code}m{text}\x1b[0m"


def _format_cell(cell: str, width: int, *, right: bool, last: bool, tone: str, color: bool) -> str:
    styled = style(cell, tone, enabled=color)
    if last and not right:
        return styled
    pad = " " * (width - len(cell))
    return f"{pad}{styled}" if right else f"{styled}{pad}"


def write_table(
    output: IO[str],
    headers: Sequence[str],
    rows: Sequence[Sequence[str]],
    *,
    right: Collection[int] = (),
    cell_style: Callable[[int, int, str], str] | None = None,
    no_color: bool = False,
    clip: bool = False,
) -> None:
    """Render a compact df-style aligned table with two-space column gaps and optional TTY styling."""
    right_cols = set(right)
    is_tty_out = is_tty(output)
    color = use_color(output, no_color=no_color)
    max_width = shutil.get_terminal_size((120, 24)).columns if (clip and is_tty_out) else 0
    grid = [tuple(headers), *(tuple(row) for row in rows)]
    widths = [max(len(row[i]) for row in grid) for i in range(len(headers))]
    last = len(headers) - 1

    def _emit(line: str) -> None:
        output.write((_clip_ansi(line, max_width) if max_width >= 40 else line) + "\n")

    head_parts = [
        _format_cell(cell, widths[i], right=i in right_cols, last=i == last, tone="header", color=color)
        for i, cell in enumerate(grid[0])
    ]
    _emit("  ".join(head_parts).rstrip())
    for row_idx, row in enumerate(grid[1:]):
        parts = [
            _format_cell(
                cell,
                widths[i],
                right=i in right_cols,
                last=i == last,
                tone=cell_style(row_idx, i, cell) if cell_style else "",
                color=color,
            )
            for i, cell in enumerate(row)
        ]
        _emit("  ".join(parts).rstrip())


def display_path(value: str) -> str:
    """Abbreviate a path under the home directory with ``~`` for human output."""
    path, home = Path(value), Path.home()
    for candidate in (home, home.resolve()):
        if path.is_relative_to(candidate):
            return str(Path("~") / path.relative_to(candidate))
    return value


def write_json(output: IO[str], document: object) -> None:
    """Emit one UTF-8 JSON document so every --json command shares a format.

    Terminals get indentation for reading; pipes and agents get compact separators, which cut
    a third of the bytes (and tokens) without changing the document.
    """
    compact = not is_tty(output)
    separators = (",", ":") if compact else None
    output.write(json.dumps(document, indent=None if compact else 2, separators=separators, ensure_ascii=False) + "\n")


def diagnostic_report(scope: str, checks: list[dict[str, Any]]) -> dict[str, Any]:
    """Wrap workstation diagnostics in the dot.diagnostics/v1 schema."""
    return {
        "schema": "dot.diagnostics/v1",
        "scope": scope,
        "passed": all(check["status"] != "fail" for check in checks),
        "checks": checks,
    }
