#!/usr/bin/env python3
"""Combine saved gws JSON/NDJSON pages, retaining pagination completeness."""

from __future__ import annotations

import argparse
import json
import sys
from collections.abc import Sequence
from pathlib import Path
from typing import Any

MAX_INPUT_BYTES = 50 * 1024 * 1024


def _read_bounded_input(source: str) -> str:
    limit = MAX_INPUT_BYTES + 1
    if source == "-":
        raw = bytes(sys.stdin.buffer.read(limit))
    else:
        path = Path(source)
        if path.is_symlink():
            raise ValueError("Refusing symlinked input file.")
        with path.open("rb") as handle:
            raw = handle.read(limit)
    if len(raw) > MAX_INPUT_BYTES:
        raise ValueError(f"Input exceeds {MAX_INPUT_BYTES} bytes limit.")
    return raw.decode("utf-8")


def _validate_page(page: object, field: str) -> dict[str, Any]:
    if not isinstance(page, dict) or "error" in page:
        raise ValueError("Expected successful page objects; check the original gws exit status/error.")
    items = page.get(field, [])  # Google omits empty repeated fields.
    if not isinstance(items, list):
        raise TypeError("The requested top-level items field must contain an array.")
    next_page_token = page.get("nextPageToken")
    if next_page_token is not None and not isinstance(next_page_token, str):
        raise TypeError("nextPageToken must be a string or null.")
    incomplete_flag = page.get("incompleteSearch")
    if incomplete_flag is not None and not isinstance(incomplete_flag, bool):
        raise TypeError("incompleteSearch must be a boolean or null.")
    return page


def collect(text: str, field: str, *, allow_incomplete: bool = False) -> dict[str, Any]:
    """Decode JSON values, not Unicode-aware lines (content can contain U+2028)."""
    if not field.strip():
        raise ValueError("--items must be a non-empty key name.")
    decoder = json.JSONDecoder()
    pages: list[dict[str, Any]] = []
    offset = 0
    while offset < len(text):
        if text[offset] in " \t\r\n":
            offset += 1
            continue
        try:
            raw_page, offset = decoder.raw_decode(text, offset)
        except json.JSONDecodeError as error:
            raise ValueError(f"Invalid JSON near character {error.pos}; retain only gws stdout.") from error
        page = _validate_page(raw_page, field)
        if pages and not pages[-1].get("nextPageToken"):
            raise ValueError("Page after a terminal page; do not concatenate separate queries.")
        pages.append(page)
    if not pages:
        raise ValueError("No pages found; an empty stream is not a successful empty result.")
    token = pages[-1].get("nextPageToken") or None
    incomplete_search = any(page.get("incompleteSearch", False) for page in pages)
    complete = not token and not incomplete_search
    if not complete and not allow_incomplete:
        raise ValueError(
            "Results are incomplete; narrow/refine the query or use --allow-incomplete for a labeled sample."
        )
    return {
        "items": [item for page in pages for item in page.get(field, [])],
        "pageCount": len(pages),
        "complete": complete,
        "nextPageToken": token,
        "incompleteSearch": incomplete_search,
    }


def main(argv: Sequence[str] | None = None) -> int:
    """Parse CLI arguments and merge paginated gws JSON/NDJSON output."""
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    if sys.version_info >= (3, 14):
        parser.suggest_on_error = True
    parser.add_argument("input", help="Saved JSON/NDJSON file, or - for stdin")
    parser.add_argument("--items", required=True, help="Top-level array key, e.g. files, messages, spaces, items")
    parser.add_argument("--allow-incomplete", action="store_true", help="Emit partial data with complete=false")
    args = parser.parse_args(argv)
    if not args.items.strip():
        parser.error("--items must be a non-empty key name.")
    try:
        text = _read_bounded_input(args.input)
        result = collect(text, args.items, allow_incomplete=args.allow_incomplete)
    except UnicodeDecodeError:
        sys.stderr.write("pages: Input is not valid UTF-8; retain only UTF-8 gws stdout.\n")
        return 1
    except (OSError, ValueError, TypeError, RecursionError) as error:
        sys.stderr.write(f"pages: {error}\n")
        return 1
    sys.stdout.write(json.dumps(result, ensure_ascii=False) + "\n")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
