#!/usr/bin/env python3
"""Build a numbered, self-contained contact sheet of visual variants on light and dark surfaces."""

from __future__ import annotations

import argparse
import base64
import html
import math
import os
import re
import signal
import subprocess
import sys
import tempfile
from collections.abc import Sequence
from pathlib import Path
from types import MappingProxyType

sys.dont_write_bytecode = True
_SHARED_SCRIPTS = str(Path(__file__).resolve().parents[3] / "scripts")
if _SHARED_SCRIPTS not in sys.path:
    sys.path.insert(0, _SHARED_SCRIPTS)
from _chrome import raise_sigterm  # noqa: E402
from _chrome import screenshot as chrome_screenshot  # noqa: E402

MIME_TYPES = MappingProxyType(
    {
        ".svg": "image/svg+xml",
        ".png": "image/png",
        ".jpg": "image/jpeg",
        ".jpeg": "image/jpeg",
        ".webp": "image/webp",
        ".gif": "image/gif",
    }
)
KINDS = frozenset(MIME_TYPES)
LIMIT = 15 * 1024 * 1024  # Keep the sheet small enough to send or open anywhere.
NUMBER = re.compile(r"^v(\d+)", re.IGNORECASE)
COLUMNS = 3
STYLE = """
* { box-sizing: border-box; }
body { margin: 0; padding: 24px; background: #F1F3F4; color: #202124;
  font-family: "Google Sans", Roboto, "Segoe UI", Helvetica, Arial, sans-serif; }
h1 { margin: 0 0 16px; font-size: 20px; }
.grid { display: grid; grid-template-columns: repeat(COLUMNS, minmax(0, 1fr)); gap: 16px; }
figure { margin: 0; background: #FFFFFF; border: 1px solid #9AA0A6; border-radius: 12px; overflow: hidden; }
.pair { display: grid; grid-template-columns: 1fr 1fr; }
.pair div { height: 180px; display: flex; align-items: center; justify-content: center; padding: 12px; }
.light { background: #FFFFFF; } .dark { background: #202124; }
img { max-width: 100%; max-height: 100%; object-fit: contain; }
figcaption { padding: 8px 12px; font-size: 14px; border-top: 1px solid #9AA0A6; }
b { color: #174EA6; margin-right: 8px; }
"""


def _variant_sort_key(path: Path) -> tuple[int, int, str]:
    match = NUMBER.match(path.stem)
    return (0, int(match.group(1)), path.name) if match else (1, 0, path.name)


def variants(folder: Path) -> list[tuple[str, Path]]:
    """Return (label, path) pairs: vNN prefixes sort numerically before others in name order."""
    files = sorted(
        (
            path
            for path in folder.iterdir()
            if not path.is_symlink() and path.is_file() and path.suffix.lower() in KINDS and path.stem != "gallery"
        ),
        key=_variant_sort_key,
    )
    if not files:
        raise ValueError(f"no {', '.join(sorted(KINDS))} files in {folder}")
    labels = []
    for index, path in enumerate(files, 1):
        match = NUMBER.match(path.stem)
        labels.append((f"v{int(match.group(1)):02d}" if match else f"#{index}", path))
    return labels


def sheet(folder: Path, title: str, items: Sequence[tuple[str, Path]] | None = None) -> str:
    """Render a self-contained HTML contact sheet embedding each variant on light and dark backgrounds."""
    if items is None:
        items = variants(folder)
    # Each image is embedded twice as base64 (4/3 each), so the page is at least 8/3 of the inputs:
    # fail before reading them when even that floor is over the limit.
    total = sum(path.stat().st_size for _, path in items)
    if total * 8 // 3 > LIMIT:
        raise ValueError(
            f"variants total {total} bytes and embed as at least {total * 8 // 3} bytes, "
            f"over the {LIMIT}-byte sheet limit; split the folder"
        )
    figures = []
    for label, path in items:
        kind = MIME_TYPES[path.suffix.lower()]
        source = f"data:{kind};base64,{base64.b64encode(path.read_bytes()).decode()}"
        image = f'<img src="{source}" alt="{html.escape(path.name)}">'
        figures.append(
            f'<figure><div class="pair"><div class="light">{image}</div><div class="dark">{image}</div></div>'
            f"<figcaption><b>{label}</b>{html.escape(path.name)}</figcaption></figure>"
        )
    page = (
        f'<!doctype html><html lang="en"><head><meta charset="utf-8"><title>{html.escape(title)}</title>'
        f"<style>{STYLE.replace('COLUMNS', str(COLUMNS))}</style></head>"
        f'<body><h1>{html.escape(title)}</h1><div class="grid">{"".join(figures)}</div></body></html>\n'
    )
    size = len(page.encode())  # the limit applies to the file written, not its inputs
    if size > LIMIT:
        raise ValueError(f"sheet is {size} bytes, over the {LIMIT}-byte limit; split the folder")
    return page


def screenshot(page: Path, count: int) -> Path:
    """Screenshot the sheet with headless Chrome, scripts and network blocked; a failed run keeps the old PNG."""
    height = 128 + math.ceil(count / COLUMNS) * 260
    return chrome_screenshot(page, page.with_suffix(".png"), 1440, height)


def _write_atomic_text(dest: Path, text: str) -> None:
    fd, tmp_name = tempfile.mkstemp(prefix=f".{dest.name}.", suffix=".tmp", dir=str(dest.parent))
    tmp_path = Path(tmp_name)
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as handle:
            os.fchmod(handle.fileno(), 0o600)
            handle.write(text)
            handle.flush()
            os.fsync(handle.fileno())
        tmp_path.replace(dest)
    except BaseException:
        tmp_path.unlink(missing_ok=True)
        raise


def main(argv: Sequence[str] | None = None) -> int:
    """Parse CLI arguments, write gallery.html atomically, and optionally render gallery.png."""
    signal.signal(signal.SIGTERM, raise_sigterm)
    parser = argparse.ArgumentParser(
        description=__doc__,
        allow_abbrev=False,
    )
    if sys.version_info >= (3, 14):
        parser.suggest_on_error = True
    parser.add_argument("folder", type=Path, help="folder holding the variant files")
    parser.add_argument("--title", default="Variants", help="sheet heading")
    parser.add_argument("--png", action="store_true", help="also screenshot the sheet with Chrome or Chromium")
    args = parser.parse_args(argv)
    try:
        items = variants(args.folder)
        page = args.folder / "gallery.html"
        _write_atomic_text(page, sheet(args.folder, args.title, items))
        sys.stdout.write(f"Wrote {page} with {len(items)} variants.\n")
        if args.png:
            sys.stdout.write(f"Wrote {screenshot(page, len(items))}.\n")
    except (TypeError, ValueError, RuntimeError, OSError, subprocess.TimeoutExpired) as error:
        sys.stderr.write(f"Gallery error: {error}\n")
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
