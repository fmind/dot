#!/usr/bin/env python3
"""Extract labeled text sections from saved Docs JSON, including nested tabs."""

from __future__ import annotations

import argparse
import json
import sys
from collections.abc import Sequence
from pathlib import Path
from typing import Any

MAX_INPUT_BYTES = 50 * 1024 * 1024


class InputError(ValueError):
    """A recovery message that is safe to print: fixed text or a character offset, never document content."""


def chip(kind: str, label: str | None) -> str:
    """Label a smart chip like the inline-object placeholder, keeping its displayed text."""
    return f"[{kind}: {label}]" if label else f"[{kind}]"


def _annotate_suggestion(element: dict[str, Any], text: str) -> str:
    if not text:
        return text
    if element.get("suggestedInsertionIds"):
        text = f"[ins: {text}]"
    if element.get("suggestedDeletionIds"):
        text = f"[del: {text}]"
    return text


_CHIP_EXTRACTORS: dict[str, tuple[str, str, tuple[str, ...]]] = {
    "person": ("person", "personProperties", ("name", "email")),
    "richLink": ("link", "richLinkProperties", ("title", "uri")),
    "dateElement": ("date", "dateElementProperties", ("displayText",)),
    "dropdown": ("dropdown", "dropdownProperties", ("displayValue",)),
    "footnoteReference": ("footnote", "", ("footnoteNumber",)),
}


def _paragraph_run_text(run: dict[str, Any]) -> str:
    if "textRun" in run:
        text_run = run["textRun"] or {}
        content = text_run.get("content")
        raw = content if isinstance(content, str) else ""
        return _annotate_suggestion(text_run, raw)
    if "inlineObjectElement" in run:
        return _annotate_suggestion(run["inlineObjectElement"] or {}, "[inline object]")
    for key, (kind, props_key, fields) in _CHIP_EXTRACTORS.items():
        if key in run:
            element = run[key] or {}
            source = (element.get(props_key) or {}) if props_key else element
            label = next((source.get(f) for f in fields if source.get(f)), None)
            return _annotate_suggestion(element, chip(kind, label))
    return ""


def structural_text(elements: list[dict[str, Any]]) -> str:
    """Walk document structure without collecting suggested/repeated metadata text."""
    result: list[str] = []
    for element in elements:
        if "paragraph" in element:
            runs = (element["paragraph"] or {}).get("elements") or []
            result.extend(piece for run in runs if (piece := _paragraph_run_text(run)))
        elif "table" in element:
            for row in (element["table"] or {}).get("tableRows") or []:
                cells = [
                    structural_text(cell.get("content") or []).rstrip("\n") for cell in (row.get("tableCells") or [])
                ]
                result.append("\t".join(cells) + "\n")
        elif "tableOfContents" in element:
            result.append(structural_text((element["tableOfContents"] or {}).get("content") or []))
    return "".join(result)


def extract(document: Any) -> dict[str, Any]:
    """Extract labeled body, header, footer, and footnote sections from a Docs JSON object."""
    if not isinstance(document, dict) or "error" in document:
        raise InputError("Expected a successful documents.get object.")
    sections: list[dict[str, Any]] = []

    def add_sections(content: dict[str, Any], tab_id: str | None, title: str | None) -> None:
        if "body" not in content or not isinstance(content["body"], dict):
            raise InputError("Body missing; fetch document content without a metadata-only field mask.")
        groups: list[tuple[str, str, dict[str, Any]]] = [("body", "body", content["body"])]
        for kind in ("headers", "footers", "footnotes"):
            groups.extend((kind, key, value) for key, value in (content.get(kind) or {}).items())
        for kind, section_id, section in groups:
            sections.append(
                {
                    "tabId": tab_id,
                    "tabTitle": title,
                    "kind": kind,
                    "id": section_id,
                    "text": structural_text((section or {}).get("content") or []),
                }
            )

    def visit(tabs: list[dict[str, Any]]) -> None:
        for tab in tabs:
            properties = tab["tabProperties"]
            add_sections(tab["documentTab"], properties["tabId"], properties.get("title"))
            visit(tab.get("childTabs") or [])

    if document.get("tabs"):
        visit(document["tabs"])
    elif "body" in document:
        add_sections(document, None, None)
    else:
        raise InputError("No body or tabs; fetch documents.get with includeTabsContent=true.")
    return {
        "documentId": document.get("documentId"),
        "title": document.get("title"),
        "suggestionsViewMode": document.get("suggestionsViewMode"),
        "coverage": "text-only; legacy body covers only the first tab"
        if not document.get("tabs")
        else "text-only; returned tabs",
        "sections": sections,
    }


def _read_bounded_input(source: str) -> str:
    limit = MAX_INPUT_BYTES + 1
    if source == "-":
        raw = bytes(sys.stdin.buffer.read(limit))
    else:
        path = Path(source)
        if path.is_symlink():
            raise InputError("Refusing symlinked input file.")
        with path.open("rb") as handle:
            raw = handle.read(limit)
    if len(raw) > MAX_INPUT_BYTES:
        raise InputError(f"Input exceeds {MAX_INPUT_BYTES} bytes limit.")
    return raw.decode("utf-8")


def main(argv: Sequence[str] | None = None) -> int:
    """Parse CLI arguments and extract structured text from a saved documents.get JSON file."""
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    if sys.version_info >= (3, 14):
        parser.suggest_on_error = True
    parser.add_argument("input", help="Saved documents.get JSON file, or - for stdin")
    args = parser.parse_args(argv)
    try:
        try:
            text = _read_bounded_input(args.input)
        except OSError as error:
            sys.stderr.write(f"docs_text: Unreadable input file ({type(error).__name__}): {args.input}\n")
            return 1
        try:
            document = json.loads(text)
        except json.JSONDecodeError as error:
            raise InputError(f"Invalid JSON near character {error.pos}.") from error
        result = extract(document)
    except InputError as error:
        sys.stderr.write(f"docs_text: {error}\n")
        return 1
    # Other errors can quote the input (a UnicodeDecodeError names its bytes), so print only their type.
    except (ValueError, KeyError, TypeError, AttributeError, RecursionError) as error:
        sys.stderr.write(
            f"docs_text: Invalid or unreadable Docs input ({type(error).__name__}); fetch full tab content.\n"
        )
        return 1
    sys.stdout.write(json.dumps(result, ensure_ascii=False) + "\n")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
