#!/usr/bin/env python3
"""Starter example: create or update a Google Sheet via gws sheets (RAW data, native Table, color scales, Sources tab)."""

from __future__ import annotations

import argparse
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path
from typing import Any

SHEET_ERRORS = frozenset({"#REF!", "#NAME?", "#VALUE!", "#DIV/0!", "#N/A", "#NUM!", "#ERROR!"})
DRIVE_ID_RE = re.compile(r"^[A-Za-z0-9_-]{4,128}$")
PRIMARY_BG = {"red": 23 / 255, "green": 78 / 255, "blue": 166 / 255}
WHITE_FG = {"red": 1.0, "green": 1.0, "blue": 1.0}
SELECTION_BG = {"red": 210 / 255, "green": 227 / 255, "blue": 252 / 255}


def _parse_gws_json(raw: str, cmd_label: str) -> dict[str, Any]:
    text = raw.strip()
    if not text:
        raise RuntimeError("gws did not return a JSON object.")
    decoder = json.JSONDecoder()
    for pos, ch in enumerate(text):
        if (pos == 0 or text[pos - 1] == "\n") and ch == "{":
            try:
                parsed, end = decoder.raw_decode(text, pos)
            except json.JSONDecodeError:
                break
            if end == len(text) and isinstance(parsed, dict):
                if "error" in parsed:
                    detail = json.dumps(parsed["error"], ensure_ascii=False)[:300]
                    raise RuntimeError(f"gws {cmd_label} API error: {detail}")
                return parsed
            break
    raise RuntimeError("gws did not return a JSON object.")


def _run_gws(args: list[str], *, cwd: Path) -> dict[str, Any]:
    gws = shutil.which("gws")
    if not gws:
        raise RuntimeError("gws binary not found on PATH; run `dot login workspace`.")
    proc = subprocess.run(  # noqa: S603 - fixed gws binary and JSON-serialized arguments, shell=False
        [gws, *args, "--format", "json"],
        cwd=cwd,
        stdin=subprocess.DEVNULL,
        capture_output=True,
        text=True,
        check=False,
        timeout=120,
    )
    cmd_label = " ".join(args[:3])
    if proc.returncode != 0:
        detail = " ".join((proc.stderr or proc.stdout).split())[-300:]
        raise RuntimeError(f"gws {cmd_label} failed: {detail}")
    return _parse_gws_json(proc.stdout, cmd_label)


def _move_to_folder(file_id: str, folder_id: str, *, cwd: Path) -> None:
    meta = _run_gws(
        [
            "drive",
            "files",
            "get",
            "--params",
            json.dumps({"fileId": file_id, "fields": "parents", "supportsAllDrives": True}),
        ],
        cwd=cwd,
    )
    params: dict[str, Any] = {"fileId": file_id, "addParents": folder_id, "supportsAllDrives": True}
    previous_parents = [str(p) for p in (meta.get("parents") or []) if str(p) != folder_id]
    if previous_parents:
        params["removeParents"] = ",".join(previous_parents)
    _run_gws(["drive", "files", "update", "--params", json.dumps(params)], cwd=cwd)


def col_label(col_count: int) -> str:
    """Convert a 1-based column index to an A1 column label (1 -> A, 27 -> AA)."""
    if col_count < 1:
        raise ValueError("col_count must be >= 1.")
    chars: list[str] = []
    n = col_count
    while n > 0:
        n, rem = divmod(n - 1, 26)
        chars.append(chr(ord("A") + rem))
    return "".join(reversed(chars))


def find_formula_errors(rows: list[list[Any]]) -> list[str]:
    """Return R#C# locations for any Google Sheets error token in read-back values."""
    errors: list[str] = []
    for row_idx, row in enumerate(rows, start=1):
        for col_idx, cell in enumerate(row, start=1):
            if isinstance(cell, str) and cell.strip() in SHEET_ERRORS:
                errors.append(f"R{row_idx}C{col_idx}:{cell.strip()}")
    return errors


def _cell_line_len(cell: Any) -> int:
    if cell is None:
        return 0
    return max((len(line) for line in str(cell).splitlines()), default=0)


def column_pixel_widths(rows: list[list[Any]], *, filtered: bool = False) -> list[int]:
    """Compute explicit pixel widths padded for filter/Table dropdowns so headers never clip."""
    col_count = len(rows[0])
    pad = 44 if filtered else 28
    widths: list[int] = []
    for col_idx in range(col_count):
        max_len = max(_cell_line_len(row[col_idx]) for row in rows)
        widths.append(max(110, min(320, max_len * 8 + pad)))
    return widths


def _safe_table_name(raw_name: str) -> str:
    safe_name = re.sub(r"[^A-Za-z0-9_]", "_", raw_name).strip("_") or "DataTable"
    if safe_name[0].isdigit():
        safe_name = f"T_{safe_name}"
    return safe_name[:50]


def _fetch_sheets_meta(spreadsheet_id: str, *, cwd: Path) -> list[dict[str, Any]]:
    meta = _run_gws(
        [
            "sheets",
            "spreadsheets",
            "get",
            "--params",
            json.dumps(
                {
                    "spreadsheetId": spreadsheet_id,
                    "fields": "sheets(properties(sheetId,title),tables(tableId,name,range))",
                }
            ),
        ],
        cwd=cwd,
    )
    return [sheet for sheet in (meta.get("sheets") or []) if isinstance(sheet, dict)]


def _find_sheet_entry(sheets: list[dict[str, Any]], sheet_name: str) -> tuple[int, list[dict[str, Any]]] | None:
    for sheet in sheets:
        props = sheet.get("properties")
        if isinstance(props, dict) and props.get("title") == sheet_name:
            tables = [t for t in (sheet.get("tables") or []) if isinstance(t, dict)]
            return int(props["sheetId"]), tables
    return None


def _add_sheet(spreadsheet_id: str, title: str, *, cwd: Path) -> int:
    res = _run_gws(
        [
            "sheets",
            "spreadsheets",
            "batchUpdate",
            "--params",
            json.dumps({"spreadsheetId": spreadsheet_id}),
            "--json",
            json.dumps({"requests": [{"addSheet": {"properties": {"title": title}}}]}),
        ],
        cwd=cwd,
    )
    replies = res.get("replies")
    if isinstance(replies, list) and replies and isinstance(replies[0], dict):
        added = replies[0].get("addSheet")
        if isinstance(added, dict) and isinstance(added.get("properties"), dict):
            return int(added["properties"]["sheetId"])
    raise RuntimeError(f"Failed to create missing sheet tab {title!r}.")


def build_format_requests(
    sheet_id: int,
    rows: list[list[Any]],
    *,
    as_table: bool = False,
    table_name: str = "DataTable",
    existing_table_id: str | None = None,
    color_scale_ranges: list[dict[str, int]] | None = None,
) -> list[dict[str, Any]]:
    row_count = len(rows)
    col_count = len(rows[0])
    requests: list[dict[str, Any]] = [
        {
            "updateSheetProperties": {
                "properties": {"sheetId": sheet_id, "gridProperties": {"frozenRowCount": 1}},
                "fields": "gridProperties.frozenRowCount",
            }
        },
        {
            "repeatCell": {
                "range": {
                    "sheetId": sheet_id,
                    "startRowIndex": 0,
                    "endRowIndex": 1,
                    "startColumnIndex": 0,
                    "endColumnIndex": col_count,
                },
                "cell": {
                    "userEnteredFormat": {
                        "backgroundColor": PRIMARY_BG,
                        "textFormat": {"bold": True, "fontSize": 10, "foregroundColor": WHITE_FG},
                        "verticalAlignment": "MIDDLE",
                    }
                },
                "fields": "userEnteredFormat(backgroundColor,textFormat,verticalAlignment)",
            }
        },
    ]
    if as_table:
        table_spec: dict[str, Any] = {
            "name": _safe_table_name(table_name),
            "range": {
                "sheetId": sheet_id,
                "startRowIndex": 0,
                "endRowIndex": row_count,
                "startColumnIndex": 0,
                "endColumnIndex": col_count,
            },
            "columnProperties": [
                {"columnIndex": idx, "columnName": str(header).strip()} for idx, header in enumerate(rows[0])
            ],
        }
        if existing_table_id:
            table_spec["tableId"] = existing_table_id
            requests.append({"updateTable": {"table": table_spec, "fields": "name,range,columnProperties"}})
        else:
            requests.append({"addTable": {"table": table_spec}})
    requests.extend(
        {
            "updateDimensionProperties": {
                "range": {
                    "sheetId": sheet_id,
                    "dimension": "COLUMNS",
                    "startIndex": idx,
                    "endIndex": idx + 1,
                },
                "properties": {"pixelSize": width},
                "fields": "pixelSize",
            }
        }
        for idx, width in enumerate(column_pixel_widths(rows, filtered=as_table))
    )
    requests.extend(
        {
            "addConditionalFormatRule": {
                "index": idx,
                "rule": {
                    "ranges": [
                        {
                            "sheetId": sheet_id,
                            "startRowIndex": rule["start_row"],
                            "endRowIndex": rule["end_row"],
                            "startColumnIndex": rule["start_col"],
                            "endColumnIndex": rule["end_col"],
                        }
                    ],
                    "gradientRule": {
                        "minpoint": {"color": WHITE_FG, "type": "MIN"},
                        "maxpoint": {"color": SELECTION_BG, "type": "MAX"},
                    },
                },
            }
        }
        for idx, rule in enumerate(color_scale_ranges or [])
    )
    return requests


def _validate_rows(value: Any, field: str) -> list[list[Any]]:
    if (
        not isinstance(value, list)
        or not value
        or not all(isinstance(row, list) and len(row) == len(value[0]) for row in value)
        or not value[0]
    ):
        raise ValueError(f"Spec must include non-empty rectangular {field!r}.")
    return value


def _validate_table_headers(headers: list[Any]) -> None:
    seen: set[str] = set()
    for header in headers:
        text = "" if header is None else str(header).strip()
        if not text:
            raise ValueError("Native Google Sheets table requires non-empty column headers in rows[0].")
        key = text.casefold()
        if key in seen:
            raise ValueError(f"Native Google Sheets table requires unique column headers; duplicate {text!r}.")
        seen.add(key)


def _validate_formulas(raw_formulas: Any) -> list[dict[str, Any]]:
    if raw_formulas is None:
        return []
    if not isinstance(raw_formulas, list):
        raise ValueError("'formulas' must be a list of {'range', 'values': [[...]]} entries.")
    normalized: list[dict[str, Any]] = []
    for entry in raw_formulas:
        if not isinstance(entry, dict) or not isinstance(entry.get("range"), str) or not entry["range"].strip():
            raise ValueError("'formulas' must be a list of {'range', 'values': [[...]]} entries.")
        values = entry.get("values")
        if (
            not isinstance(values, list)
            or not values
            or not all(isinstance(row, list) and row and len(row) == len(values[0]) for row in values)
        ):
            raise ValueError("'formulas' must be a list of {'range', 'values': [[...]]} entries.")
        normalized.append({"range": entry["range"].strip(), "values": values})
    return normalized


def _validate_color_scales(value: Any, row_count: int, col_count: int) -> list[dict[str, int]]:
    if value is None:
        return []
    if not isinstance(value, list):
        raise ValueError("'color_scale_ranges' must be a list of range objects.")
    parsed: list[dict[str, int]] = []
    for entry in value:
        if not isinstance(entry, dict):
            raise ValueError("Each color scale entry must be a JSON object.")
        keys = ("start_row", "end_row", "start_col", "end_col")
        if any(not isinstance(entry.get(k), int) or isinstance(entry.get(k), bool) for k in keys):
            raise ValueError("Color scale ranges require integer start_row, end_row, start_col, end_col.")
        sr, er, sc, ec = (entry[k] for k in keys)
        if not (1 <= sr < er <= row_count and 0 <= sc < ec <= col_count):
            raise ValueError(f"Color scale range out of bounds (start_row must be >= 1 below header): {entry!r}")
        parsed.append({"start_row": sr, "end_row": er, "start_col": sc, "end_col": ec})
    return parsed


def _build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        description=__doc__,
        allow_abbrev=False,
    )
    if hasattr(parser, "suggest_on_error"):
        parser.suggest_on_error = True
    parser.add_argument(
        "spec",
        type=Path,
        help=(
            "JSON file with {'title', 'sheet', 'rows': [[...]], 'formulas'?, 'locale'?, "
            "'table'?, 'color_scale_ranges'?, 'sources'?: [[...]]}."
        ),
    )
    parser.add_argument("--spreadsheet-id", default=None, help="Existing spreadsheet ID to update.")
    parser.add_argument("--drive-folder", default=None, help="Target Drive folder ID when creating a new spreadsheet.")
    parser.add_argument("--dry-run", action="store_true", help="Validate spec and print payload without writing.")
    return parser


def _validate_drive_id(value: Any, label: str) -> str:
    if not isinstance(value, str) or not DRIVE_ID_RE.fullmatch(value.strip()):
        raise ValueError(f"Invalid {label}: {value!r}")
    return value.strip()


def _require_str(value: Any, field: str) -> str:
    if not isinstance(value, str) or not value.strip():
        raise ValueError(f"Spec field {field!r} must be a non-empty string.")
    return value.strip()


def _quote_range(sheet_name: str, row_count: int, col_count: int) -> str:
    quoted_sheet = "'" + sheet_name.replace("'", "''") + "'"
    return f"{quoted_sheet}!A1:{col_label(col_count)}{row_count}"


def _match_existing_table_id(tables: list[dict[str, Any]], table_name: str) -> str | None:
    target = _safe_table_name(table_name)
    for tbl in tables:
        if tbl.get("name") == target and isinstance(tbl.get("tableId"), str):
            return tbl["tableId"]
    for tbl in tables:
        rng = tbl.get("range")
        if (
            isinstance(rng, dict)
            and rng.get("startRowIndex", 0) == 0
            and rng.get("startColumnIndex", 0) == 0
            and isinstance(tbl.get("tableId"), str)
        ):
            return tbl["tableId"]
    return None


def _parse_sheet_spec(spec_path: Path) -> dict[str, Any]:
    spec = json.loads(spec_path.read_text(encoding="utf-8"))
    if not isinstance(spec, dict):
        raise ValueError("Spec must be a JSON object.")
    title = _require_str(spec.get("title"), "title")
    sheet_name = _require_str(spec.get("sheet", "Summary"), "sheet")
    locale = _require_str(spec.get("locale", "en_US"), "locale")
    rows = _validate_rows(spec.get("rows"), "rows")
    as_table = spec.get("table", False)
    if not isinstance(as_table, bool):
        raise ValueError("'table' must be a boolean.")
    if as_table:
        _validate_table_headers(rows[0])
    raw_sources = spec.get("sources")
    sources_rows = _validate_rows(raw_sources, "sources") if raw_sources is not None else None
    if sources_rows is not None and sheet_name.casefold() == "sources":
        raise ValueError("Primary 'sheet' cannot be named 'Sources' when 'sources' rows are also supplied.")
    formulas = _validate_formulas(spec.get("formulas"))
    col_count = len(rows[0])
    color_scales = _validate_color_scales(spec.get("color_scale_ranges"), len(rows), col_count)
    return {
        "title": title,
        "sheet_name": sheet_name,
        "locale": locale,
        "rows": rows,
        "as_table": as_table,
        "sources_rows": sources_rows,
        "formulas": formulas,
        "col_count": col_count,
        "color_scales": color_scales,
        "write_range": _quote_range(sheet_name, len(rows), col_count),
        "sources_range": _quote_range("Sources", len(sources_rows), len(sources_rows[0]))
        if sources_rows is not None
        else None,
    }


def _ensure_spreadsheet(
    parsed: dict[str, Any],
    *,
    spreadsheet_id: str | None,
    drive_folder: str | None,
    cwd: Path,
) -> tuple[str, int, int | None, str | None]:
    sheet_name, sources_rows, as_table = parsed["sheet_name"], parsed["sources_rows"], parsed["as_table"]
    if spreadsheet_id:
        existing_sheets = _fetch_sheets_meta(spreadsheet_id, cwd=cwd)
        primary_entry = _find_sheet_entry(existing_sheets, sheet_name)
        if primary_entry is None:
            raise ValueError(f"Sheet tab {sheet_name!r} not found in spreadsheet {spreadsheet_id}.")
        sheet_id, primary_tables = primary_entry
        existing_table_id = _match_existing_table_id(primary_tables, sheet_name) if as_table else None
        sources_sheet_id: int | None = None
        if sources_rows is not None:
            sources_entry = _find_sheet_entry(existing_sheets, "Sources")
            sources_sheet_id = (
                sources_entry[0] if sources_entry is not None else _add_sheet(spreadsheet_id, "Sources", cwd=cwd)
            )
        return spreadsheet_id, sheet_id, sources_sheet_id, existing_table_id
    create_sheets: list[dict[str, Any]] = [{"properties": {"sheetId": 0, "title": sheet_name}}]
    if sources_rows is not None:
        create_sheets.append({"properties": {"sheetId": 1, "title": "Sources"}})
    created = _run_gws(
        [
            "sheets",
            "spreadsheets",
            "create",
            "--json",
            json.dumps({"properties": {"title": parsed["title"], "locale": parsed["locale"]}, "sheets": create_sheets}),
        ],
        cwd=cwd,
    )
    new_id = _validate_drive_id(created.get("spreadsheetId"), "API spreadsheetId")
    created_sheets = created.get("sheets")
    if (
        not isinstance(created_sheets, list)
        or len(created_sheets) < len(create_sheets)
        or not all(
            isinstance(e, dict) and isinstance(e.get("properties"), dict) for e in created_sheets[: len(create_sheets)]
        )
    ):
        raise RuntimeError("Create response missing sheet metadata.")
    sheet_id = int(created_sheets[0]["properties"]["sheetId"])
    sources_sheet_id = int(created_sheets[1]["properties"]["sheetId"]) if sources_rows is not None else None
    if drive_folder:
        _move_to_folder(new_id, drive_folder, cwd=cwd)
    return new_id, sheet_id, sources_sheet_id, None


def _write_and_verify_sheet(
    parsed: dict[str, Any],
    *,
    spreadsheet_id: str,
    sheet_id: int,
    sources_sheet_id: int | None,
    existing_table_id: str | None,
    cwd: Path,
) -> int:
    rows, sources_rows, formulas = parsed["rows"], parsed["sources_rows"], parsed["formulas"]
    write_range, sources_range = parsed["write_range"], parsed["sources_range"]
    # Write data cells with RAW to prevent formula injection from untrusted text.
    raw_data: list[dict[str, Any]] = [{"range": write_range, "values": rows}]
    if sources_rows is not None and sources_range is not None:
        raw_data.append({"range": sources_range, "values": sources_rows})
    _run_gws(
        [
            "sheets",
            "spreadsheets",
            "values",
            "batchUpdate",
            "--params",
            json.dumps({"spreadsheetId": spreadsheet_id}),
            "--json",
            json.dumps({"valueInputOption": "RAW", "data": raw_data}),
        ],
        cwd=cwd,
    )
    if formulas:
        _run_gws(
            [
                "sheets",
                "spreadsheets",
                "values",
                "batchUpdate",
                "--params",
                json.dumps({"spreadsheetId": spreadsheet_id}),
                "--json",
                json.dumps({"valueInputOption": "USER_ENTERED", "data": formulas}),
            ],
            cwd=cwd,
        )
    format_reqs = build_format_requests(
        sheet_id,
        rows,
        as_table=parsed["as_table"],
        table_name=parsed["sheet_name"],
        existing_table_id=existing_table_id,
        color_scale_ranges=parsed["color_scales"],
    )
    if sources_rows is not None and sources_sheet_id is not None:
        format_reqs.extend(build_format_requests(sources_sheet_id, sources_rows))
    _run_gws(
        [
            "sheets",
            "spreadsheets",
            "batchUpdate",
            "--params",
            json.dumps({"spreadsheetId": spreadsheet_id}),
            "--json",
            json.dumps({"requests": format_reqs}),
        ],
        cwd=cwd,
    )
    verify_ranges = list(
        dict.fromkeys([write_range, *(f["range"] for f in formulas), *([sources_range] if sources_range else [])])
    )
    read_back = _run_gws(
        [
            "sheets",
            "spreadsheets",
            "values",
            "batchGet",
            "--params",
            json.dumps(
                {"spreadsheetId": spreadsheet_id, "ranges": verify_ranges, "valueRenderOption": "FORMATTED_VALUE"}
            ),
        ],
        cwd=cwd,
    )
    value_ranges = read_back.get("valueRanges")
    if not isinstance(value_ranges, list) or len(value_ranges) != len(verify_ranges):
        got = len(value_ranges) if isinstance(value_ranges, list) else "invalid"
        raise RuntimeError(f"Read-back returned {got} valueRanges, expected {len(verify_ranges)}.")
    all_rows = [
        r for vr in value_ranges if isinstance(vr, dict) for r in (vr.get("values") or []) if isinstance(r, list)
    ]
    if errors := find_formula_errors(all_rows):
        raise RuntimeError(f"Read-back detected spreadsheet formula errors: {', '.join(errors)}")
    primary_rows = (
        [r for r in (value_ranges[0].get("values") or []) if isinstance(r, list)]
        if isinstance(value_ranges[0], dict)
        else []
    )
    if len(primary_rows) != len(rows):
        raise RuntimeError(f"Read-back row count mismatch: expected {len(rows)}, got {len(primary_rows)}.")
    if sources_rows is not None and sources_range is not None:
        src_vr = value_ranges[verify_ranges.index(sources_range)]
        returned_src = (
            [r for r in (src_vr.get("values") or []) if isinstance(r, list)] if isinstance(src_vr, dict) else []
        )
        if len(returned_src) != len(sources_rows):
            raise RuntimeError(
                f"Read-back Sources row count mismatch: expected {len(sources_rows)}, got {len(returned_src)}."
            )
    return len(primary_rows)


def main(argv: list[str] | None = None) -> int:
    args = _build_parser().parse_args(argv)
    try:
        spreadsheet_id = (
            _validate_drive_id(args.spreadsheet_id, "--spreadsheet-id") if args.spreadsheet_id is not None else None
        )
        drive_folder = None
        if args.drive_folder is not None:
            if spreadsheet_id is not None:
                raise ValueError("--drive-folder cannot be combined with --spreadsheet-id.")
            drive_folder = _validate_drive_id(args.drive_folder, "--drive-folder")
        parsed = _parse_sheet_spec(args.spec)
        if args.dry_run:
            plan: dict[str, Any] = {
                "ok": True,
                "dry_run": True,
                "title": parsed["title"],
                "sheet": parsed["sheet_name"],
                "range": parsed["write_range"],
                "row_count": len(parsed["rows"]),
                "col_count": parsed["col_count"],
                "data_value_input": "RAW",
                "formula_ranges": len(parsed["formulas"]),
                "native_table": parsed["as_table"],
                "color_scales": len(parsed["color_scales"]),
                "sources_tab": parsed["sources_rows"] is not None,
            }
            if drive_folder:
                plan["drive_folder"] = drive_folder
            sys.stdout.write(json.dumps(plan, indent=2) + "\n")
            return 0
        with tempfile.TemporaryDirectory(prefix="draft-sheets-") as tmp:
            tmp_dir = Path(tmp)
            # Sentinel stops gws from walking upward into /tmp/.env or $TMPDIR/.env.
            os.close(os.open(tmp_dir / ".env", os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600))
            spreadsheet_id, sheet_id, sources_sheet_id, existing_table_id = _ensure_spreadsheet(
                parsed, spreadsheet_id=spreadsheet_id, drive_folder=drive_folder, cwd=tmp_dir
            )
            rows_verified = _write_and_verify_sheet(
                parsed,
                spreadsheet_id=spreadsheet_id,
                sheet_id=sheet_id,
                sources_sheet_id=sources_sheet_id,
                existing_table_id=existing_table_id,
                cwd=tmp_dir,
            )
            payload = {
                "ok": True,
                "spreadsheetId": spreadsheet_id,
                "title": parsed["title"],
                "rows_verified": rows_verified,
                "url": f"https://docs.google.com/spreadsheets/d/{spreadsheet_id}/edit",
            }
            sys.stdout.write(json.dumps(payload, indent=2) + "\n")
    except (
        OSError,
        KeyError,
        RuntimeError,
        TypeError,
        ValueError,
        json.JSONDecodeError,
        subprocess.SubprocessError,
    ) as exc:
        sys.stderr.write(f"Error: {exc}\n")
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
