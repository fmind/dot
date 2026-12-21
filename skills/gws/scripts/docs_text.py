#!/usr/bin/env python3
"""Extract labeled text sections from saved Docs JSON, including nested tabs."""

import argparse
import json
import sys
from pathlib import Path
from typing import Any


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


def _paragraph_run_text(run: dict[str, Any]) -> str:
    if "textRun" in run:
        text_run = run["textRun"] or {}
        content = text_run.get("content")
        raw = content if isinstance(content, str) else ""
        return _annotate_suggestion(text_run, raw)
    if "inlineObjectElement" in run:
        return _annotate_suggestion(run["inlineObjectElement"] or {}, "[inline object]")
    if "person" in run:
        person_el = run["person"] or {}
        person = person_el.get("personProperties") or {}
        return _annotate_suggestion(person_el, chip("person", person.get("name") or person.get("email")))
    if "richLink" in run:
        link_el = run["richLink"] or {}
        link = link_el.get("richLinkProperties") or {}
        return _annotate_suggestion(link_el, chip("link", link.get("title") or link.get("uri")))
    if "dateElement" in run:
        date_el = run["dateElement"] or {}
        date = date_el.get("dateElementProperties") or {}
        return _annotate_suggestion(date_el, chip("date", date.get("displayText")))
    if "dropdown" in run:
        dropdown_el = run["dropdown"] or {}
        dropdown = dropdown_el.get("dropdownProperties") or {}
        return _annotate_suggestion(dropdown_el, chip("dropdown", dropdown.get("displayValue")))
    if "footnoteReference" in run:
        footnote = run["footnoteReference"] or {}
        return _annotate_suggestion(footnote, chip("footnote", footnote.get("footnoteNumber")))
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


def main() -> int:
    parser_kwargs: dict[str, Any] = {"suggest_on_error": True} if sys.version_info >= (3, 14) else {}
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False, **parser_kwargs)
    parser.add_argument("input", help="Saved documents.get JSON file, or - for stdin")
    args = parser.parse_args()
    try:
        text = sys.stdin.read() if args.input == "-" else Path(args.input).read_text(encoding="utf-8")
        try:
            document = json.loads(text)
        except json.JSONDecodeError as error:
            raise InputError(f"Invalid JSON near character {error.pos}.") from error
        result = extract(document)
    except InputError as error:
        sys.stderr.write(f"docs_text: {error}\n")
        return 1
    # Other errors can quote the input (a UnicodeDecodeError names its bytes), so print only their type.
    except (OSError, ValueError, KeyError, TypeError, AttributeError, RecursionError) as error:
        sys.stderr.write(
            f"docs_text: Invalid or unreadable Docs input ({type(error).__name__}); fetch full tab content.\n"
        )
        return 1
    sys.stdout.write(json.dumps(result, ensure_ascii=False) + "\n")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
