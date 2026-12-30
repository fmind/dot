#!/usr/bin/env -S uv run --quiet --no-project --script
# /// script
# requires-python = ">=3.15"
# dependencies = []
# ///
"""Extract labeled text sections from saved Google Docs documents.get JSON."""

import argparse
import contextlib
import json
import os
import sys
from collections.abc import Mapping, Sequence
from pathlib import Path
from typing import Any

MAX_INPUT_BYTES = 50 * 1024 * 1024


class DocsError(ValueError):
    """Structured extraction error."""


def _annotate_suggestion(meta: Mapping[str, Any], text: str) -> str:
    if not text:
        return text
    if meta.get("suggestedInsertionIds"):
        text = f"[ins: {text}]"
    if meta.get("suggestedDeletionIds"):
        text = f"[del: {text}]"
    return text


def _chip(kind: str, label: str) -> str:
    return f"[{kind}: {label}]" if label else f"[{kind}]"


def _prop_label(item: Mapping[str, Any], prop_key: str, *fields: str) -> str:
    props = item.get(prop_key)
    if not isinstance(props, Mapping):
        return ""
    for field in fields:
        if val := props.get(field):
            return str(val)
    return ""


def _paragraph_run_text(run: Mapping[str, Any]) -> str:
    if isinstance(tr := run.get("textRun"), Mapping):
        content = tr.get("content")
        return _annotate_suggestion(tr, content if isinstance(content, str) else "")
    if isinstance(ioe := run.get("inlineObjectElement"), Mapping):
        return _annotate_suggestion(ioe, "[inline object]")
    if isinstance(fn := run.get("footnoteReference"), Mapping):
        return _annotate_suggestion(fn, _chip("footnote", str(fn.get("footnoteNumber") or "")))
    for key, kind, prop_key, fields in (
        ("person", "person", "personProperties", ("name", "email")),
        ("richLink", "link", "richLinkProperties", ("title", "uri")),
        ("dateElement", "date", "dateElementProperties", ("displayText",)),
        ("dropdown", "dropdown", "dropdownProperties", ("displayValue",)),
    ):
        if isinstance(item := run.get(key), Mapping):
            return _annotate_suggestion(item, _chip(kind, _prop_label(item, prop_key, *fields)))
    return ""


def _table_text(table: Mapping[str, Any]) -> str:
    rows: list[str] = []
    for row in table.get("tableRows") or []:
        if not isinstance(row, Mapping):
            continue
        cells = [
            _structural_text(cell.get("content")).rstrip("\n")
            for cell in (row.get("tableCells") or [])
            if isinstance(cell, Mapping)
        ]
        rows.append("\t".join(cells) + "\n")
    return "".join(rows)


def _structural_text(elements: Any) -> str:
    if not isinstance(elements, list):
        return ""
    parts: list[str] = []
    for elem in elements:
        if not isinstance(elem, Mapping):
            continue
        if isinstance(para := elem.get("paragraph"), Mapping):
            parts.extend(
                piece
                for run in (para.get("elements") or [])
                if isinstance(run, Mapping) and (piece := _paragraph_run_text(run))
            )
        elif isinstance(table := elem.get("table"), Mapping):
            parts.append(_table_text(table))
        elif isinstance(toc := elem.get("tableOfContents"), Mapping):
            parts.append(_structural_text(toc.get("content")))
    return "".join(parts)


def _add_sections(
    sections: list[dict[str, str | None]],
    container: Mapping[str, Any],
    tab_id: str | None,
    tab_title: str | None,
) -> None:
    body = container.get("body")
    if not isinstance(body, Mapping):
        msg = "body missing; fetch document content without a metadata-only field mask"
        raise DocsError(msg)
    sections.append(
        {
            "tabId": tab_id,
            "tabTitle": tab_title,
            "kind": "body",
            "id": "body",
            "text": _structural_text(body.get("content")),
        },
    )
    for kind in ("headers", "footers", "footnotes"):
        group = container.get(kind)
        if not isinstance(group, Mapping):
            continue
        for item_id in sorted(group):
            entry = group[item_id]
            content = entry.get("content") if isinstance(entry, Mapping) else None
            sections.append(
                {
                    "tabId": tab_id,
                    "tabTitle": tab_title,
                    "kind": kind,
                    "id": str(item_id),
                    "text": _structural_text(content),
                },
            )


def _visit_tabs(sections: list[dict[str, str | None]], tabs: Sequence[Any]) -> None:
    for tab in tabs:
        if not isinstance(tab, Mapping):
            msg = 'invalid Docs field "tabs" entry (expected object)'
            raise DocsError(msg)
        props = tab.get("tabProperties")
        if not isinstance(props, Mapping):
            msg = 'missing or invalid Docs field "tabProperties"; fetch full tab content'
            raise DocsError(msg)
        tab_id = props.get("tabId")
        if not isinstance(tab_id, str):
            msg = 'missing or invalid Docs field "tabProperties.tabId"; fetch full tab content'
            raise DocsError(msg)
        raw_title = props.get("title")
        tab_title = raw_title if isinstance(raw_title, str) else None
        doc_tab = tab.get("documentTab")
        if not isinstance(doc_tab, Mapping):
            msg = 'missing or invalid Docs field "documentTab"; fetch full tab content'
            raise DocsError(msg)
        _add_sections(sections, doc_tab, tab_id, tab_title)
        if isinstance(children := tab.get("childTabs"), list) and children:
            _visit_tabs(sections, children)


def extract_docs_text(doc: Any) -> dict[str, Any]:
    """Extract labeled body, header, footer, and footnote sections from a Docs JSON object."""
    if not isinstance(doc, Mapping) or doc.get("error") is not None:
        msg = "expected a successful documents.get object"
        raise DocsError(msg)
    sections: list[dict[str, str | None]] = []
    tabs = doc.get("tabs")
    if isinstance(tabs, list) and tabs:
        coverage = "text-only; returned tabs"
        _visit_tabs(sections, tabs)
    elif "body" in doc:
        coverage = "text-only; legacy body covers only the first tab"
        _add_sections(sections, doc, None, None)
    else:
        msg = "no body or tabs; fetch documents.get with includeTabsContent=true"
        raise DocsError(msg)
    return {
        "documentId": doc.get("documentId") if isinstance(doc.get("documentId"), str) else None,
        "title": doc.get("title") if isinstance(doc.get("title"), str) else None,
        "suggestionsViewMode": (
            doc.get("suggestionsViewMode") if isinstance(doc.get("suggestionsViewMode"), str) else None
        ),
        "coverage": coverage,
        "sections": sections,
    }


def _read_bounded(source: str) -> bytes:
    if source == "-":
        data = sys.stdin.buffer.read(MAX_INPUT_BYTES + 1)
        if len(data) > MAX_INPUT_BYTES:
            msg = f"input exceeds {MAX_INPUT_BYTES} bytes limit"
            raise DocsError(msg)
        return bytes(data)
    path = Path(source)
    if path.is_symlink():
        msg = f"refusing symlink input: {source}"
        raise DocsError(msg)
    if not path.is_file():
        msg = f"input file not found: {source}"
        raise DocsError(msg)
    if path.stat().st_size > MAX_INPUT_BYTES:
        msg = f"input exceeds {MAX_INPUT_BYTES} bytes limit"
        raise DocsError(msg)
    return path.read_bytes()


def main(argv: Sequence[str] | None = None) -> int:
    """Parse arguments, extract document sections, and emit deterministic JSON."""
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("input", metavar="INPUT", help="Saved documents.get JSON path, or '-' for stdin")
    try:
        args = parser.parse_args(argv)
        raw = _read_bounded(args.input)
        doc = json.loads(raw.decode("utf-8"))
        report = extract_docs_text(doc)
        sys.stdout.write(json.dumps(report, indent=2, ensure_ascii=False) + "\n")
        sys.stdout.flush()
    except BrokenPipeError:
        if sys.stdout is not None and sys.stdout is sys.__stdout__:
            with contextlib.suppress(OSError, ValueError), Path(os.devnull).open("wb") as devnull:
                os.dup2(devnull.fileno(), sys.stdout.fileno())
        return 0
    except KeyboardInterrupt:
        return 130
    except (DocsError, UnicodeDecodeError, json.JSONDecodeError, OSError) as err:
        sys.stderr.write(json.dumps({"error_code": "runtime_error", "message": str(err)}) + "\n")
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
