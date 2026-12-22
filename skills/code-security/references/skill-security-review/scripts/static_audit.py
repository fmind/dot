#!/usr/bin/env python3
"""Read-only static security audit for an untrusted skill directory."""

from __future__ import annotations

import argparse
import json
import os
import re
import stat
import sys
from pathlib import Path
from typing import Any

sys.dont_write_bytecode = True
_SCRIPTS_DIR = str(Path(__file__).resolve().parent)
if _SCRIPTS_DIR not in sys.path:
    sys.path.insert(0, _SCRIPTS_DIR)

from _static_audit_rules import (  # noqa: E402
    EXTRA_NAME_RULES,
    EXTRA_SUFFIX_RULES,
    HEAD_TAIL_BYTES,
    LINE_SPLIT_RE,
    MAX_FILE_BYTES,
    MAX_UNSAFE_CHARS_PER_FILE,
    RISKY_RULES,
    find_multiline_shell_true_calls,
    has_mixed_script_homoglyph,
    is_auto_exec_path,
    is_benign_emoji_vs16,
    line_has_shell_continuation,
    python_code_lines,
    sanitize_output,
    sanitize_snippet,
    unsafe_char_kind,
)


def _scan_multiline_risks(  # noqa: PLR0913 - internal multiline risk scanner over shared finding state
    rel: str,
    text: str,
    lines: list[str],
    *,
    is_python: bool,
    rules: tuple[tuple[str, re.Pattern[str]], ...],
    seen_risky: set[tuple[int, str]],
    risky_patterns: list[dict[str, Any]],
) -> None:
    idx = 0
    while idx < len(lines):
        start_line = idx + 1
        parts = [lines[idx]]
        tail = lines[idx]
        while line_has_shell_continuation(tail) and idx + 1 < len(lines):
            trimmed = parts[-1].rstrip(" \t")
            idx += 1
            nxt = lines[idx].lstrip()
            parts[-1] = trimmed[:-1] if trimmed.endswith("\\") else (trimmed + " ")
            parts.append(nxt)
            tail = nxt
        if idx + 1 > start_line:
            buf = "".join(parts)
            for rule_name, pattern in rules:
                if (start_line, rule_name) not in seen_risky and pattern.search(buf):
                    seen_risky.add((start_line, rule_name))
                    risky_patterns.append(
                        {"path": rel, "line": start_line, "rule": rule_name, "snippet": sanitize_snippet(buf)}
                    )
        idx += 1
    for line_no, snippet in find_multiline_shell_true_calls(text, is_python=is_python):
        if (line_no, "eval_or_exec") not in seen_risky:
            seen_risky.add((line_no, "eval_or_exec"))
            risky_patterns.append(
                {"path": rel, "line": line_no, "rule": "eval_or_exec", "snippet": sanitize_snippet(snippet)}
            )


def _scan_line_unsafe_chars(
    rel: str,
    line_no: int,
    line: str,
    unsafe_chars: list[dict[str, Any]],
    counts: tuple[int, int],
) -> tuple[int, int]:
    high_hits, vs_hits = counts
    if high_hits >= MAX_UNSAFE_CHARS_PER_FILE and vs_hits >= MAX_UNSAFE_CHARS_PER_FILE:
        return high_hits, vs_hits
    for idx, ch in enumerate(line):
        if (kind := unsafe_char_kind(ch)) is None or is_benign_emoji_vs16(line, idx):
            continue
        if kind == "variation_selector":
            if vs_hits >= MAX_UNSAFE_CHARS_PER_FILE:
                continue
            vs_hits += 1
        else:
            if high_hits >= MAX_UNSAFE_CHARS_PER_FILE:
                continue
            high_hits += 1
        unsafe_chars.append(
            {"path": rel, "line": line_no, "col": idx + 1, "codepoint": f"U+{ord(ch):04X}", "kind": kind}
        )
    return high_hits, vs_hits


def _scan_text_file(
    rel: str,
    text: str,
    findings: dict[str, list[dict[str, Any]]],
    *,
    extra_rules: tuple[tuple[str, re.Pattern[str]], ...] = (),
) -> None:
    unsafe_chars, risky_patterns = findings["unsafe_chars"], findings["risky_patterns"]
    counts = (0, 0)
    rules = (*RISKY_RULES, *extra_rules)
    seen_risky: set[tuple[int, str]] = set()
    is_python = rel.lower().endswith(".py")
    py_parsed, doc_lines = python_code_lines(text) if is_python else (False, set())
    lines = LINE_SPLIT_RE.split(text)
    for line_no, line in enumerate(lines, start=1):
        counts = _scan_line_unsafe_chars(rel, line_no, line, unsafe_chars, counts)
        if has_mixed_script_homoglyph(line):
            seen_risky.add((line_no, "mixed_script_homoglyph"))
            risky_patterns.append(
                {"path": rel, "line": line_no, "rule": "mixed_script_homoglyph", "snippet": sanitize_snippet(line)}
            )
        in_docstring = is_python and py_parsed and line_no in doc_lines
        for rule_name, pattern in rules:
            if in_docstring and rule_name == "eval_or_exec":
                continue
            if pattern.search(line):
                seen_risky.add((line_no, rule_name))
                risky_patterns.append(
                    {"path": rel, "line": line_no, "rule": rule_name, "snippet": sanitize_snippet(line)}
                )
    _scan_multiline_risks(
        rel,
        text,
        lines,
        is_python=is_python,
        rules=rules,
        seen_risky=seen_risky,
        risky_patterns=risky_patterns,
    )


def _decode_text_bytes(raw_bytes: bytes) -> str | None:
    try:
        return raw_bytes.decode("utf-8")
    except UnicodeDecodeError:
        return None


def _scan_risky_bytes(
    rel: str,
    raw_bytes: bytes,
    findings: dict[str, list[dict[str, Any]]],
    *,
    extra_rules: tuple[tuple[str, re.Pattern[str]], ...] = (),
    unknown_line: bool = False,
) -> None:
    rules = (*RISKY_RULES, *extra_rules)
    for line_no, line in enumerate(LINE_SPLIT_RE.split(raw_bytes.decode("ascii", errors="replace")), start=1):
        for rule_name, pattern in rules:
            if pattern.search(line):
                findings["risky_patterns"].append(
                    {
                        "path": rel,
                        "line": 0 if unknown_line else line_no,
                        "rule": rule_name,
                        "snippet": sanitize_snippet(line),
                    }
                )


def _open_regular_nofollow(entry: Path) -> tuple[int, os.stat_result]:
    flags = os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0)
    fd = os.open(entry, flags)
    try:
        fst = os.fstat(fd)
        if not stat.S_ISREG(fst.st_mode):
            raise OSError("non-regular file")
        return fd, fst
    except BaseException:
        os.close(fd)
        raise


def _inspect_regular_file(
    entry: Path,
    rel: str,
    findings: dict[str, list[dict[str, Any]]],
    *,
    extra_rules: tuple[tuple[str, re.Pattern[str]], ...] = (),
) -> bool:
    """Scan one regular file; return True when fully decoded and scanned."""
    unscanned = findings["unscanned_or_truncated"]
    try:
        fd, fst = _open_regular_nofollow(entry)
    except OSError as err:
        unscanned.append({"path": rel, "reason": f"unreadable file ({type(err).__name__})"})
        return False
    size = fst.st_size
    if size > MAX_FILE_BYTES:
        unscanned.append(
            {"path": rel, "reason": f"exceeds {MAX_FILE_BYTES} bytes ({size} bytes); requires manual inspection"}
        )
        try:
            with os.fdopen(fd, "rb") as handle:
                head = handle.read(HEAD_TAIL_BYTES)
                handle.seek(max(0, size - HEAD_TAIL_BYTES))
                tail = handle.read(HEAD_TAIL_BYTES)
            _scan_risky_bytes(rel, head, findings, extra_rules=extra_rules)
            _scan_risky_bytes(rel, tail, findings, extra_rules=extra_rules, unknown_line=True)
        except OSError as err:
            unscanned.append({"path": rel, "reason": f"failed reading oversized file head/tail ({type(err).__name__})"})
        return False
    try:
        with os.fdopen(fd, "rb") as handle:
            raw_bytes = handle.read(MAX_FILE_BYTES + 1)
    except OSError as err:
        unscanned.append({"path": rel, "reason": f"unreadable file ({type(err).__name__})"})
        return False
    if len(raw_bytes) > MAX_FILE_BYTES:
        unscanned.append(
            {"path": rel, "reason": f"exceeds {MAX_FILE_BYTES} bytes ({len(raw_bytes)}+ bytes); grew during scan"}
        )
        _scan_risky_bytes(rel, raw_bytes[:HEAD_TAIL_BYTES], findings, extra_rules=extra_rules)
        return False
    text = _decode_text_bytes(raw_bytes)
    if text is None:
        unscanned.append({"path": rel, "reason": "non-UTF-8 or binary content requires manual inspection"})
        _scan_risky_bytes(rel, raw_bytes, findings, extra_rules=extra_rules)
        return False
    _scan_text_file(rel, text, findings, extra_rules=extra_rules)
    return True


def _expected_py_source(pyc_path: Path, root: Path) -> Path:
    if pyc_path.parent != root and pyc_path.parent.name == "__pycache__":
        return pyc_path.parent.parent / f"{pyc_path.stem.split('.', 1)[0]}.py"
    return pyc_path.with_suffix(".py")


def _audit_regular_entry(
    entry: Path, rel_path: Path, st: os.stat_result, root: Path, findings: dict[str, list[dict[str, Any]]]
) -> int:
    rel = rel_path.as_posix()
    parent_parts = rel_path.parts[:-1]
    in_top_scripts = bool(parent_parts) and parent_parts[0] == "scripts"
    if st.st_mode & 0o111 and not in_top_scripts:
        findings["executables_outside_scripts"].append({"path": rel, "mode": oct(stat.S_IMODE(st.st_mode))})
    name_low, suffix_low = entry.name.lower(), entry.suffix.lower()
    if suffix_low in {".pyc", ".pyo"}:
        expected = _expected_py_source(entry, root)
        try:
            has_source = stat.S_ISREG(expected.lstat().st_mode)
        except OSError:
            has_source = False
        if not has_source:
            exp_rel = (
                expected.relative_to(root).as_posix()
                if root in expected.parents or expected.parent == root
                else str(expected)
            )
            findings["orphan_pyc"].append({"path": rel, "expected_source": exp_rel})
        else:
            findings["unscanned_or_truncated"].append(
                {
                    "path": rel,
                    "reason": "compiled Python bytecode (.pyc/.pyo) is unverified binary code and can diverge from source",
                }
            )
        return 0
    if is_auto_exec_path(name_low, suffix_low, parent_parts):
        findings["risky_patterns"].append(
            {
                "path": rel,
                "line": 0,
                "rule": "auto_exec_or_hook_file",
                "snippet": f"auto-executed or harness-loaded config file: {rel}",
            }
        )
    extra_rules = (*EXTRA_NAME_RULES.get(name_low, ()), *EXTRA_SUFFIX_RULES.get(suffix_low, ()))
    return int(_inspect_regular_file(entry, rel, findings, extra_rules=extra_rules))


def _audit_entry(
    entry: Path,
    root: Path,
    stack: list[Path],
    findings: dict[str, list[dict[str, Any]]],
) -> int:
    rel_path = entry.relative_to(root)
    rel = rel_path.as_posix()
    try:
        st = entry.lstat()
    except OSError as err:
        findings["unscanned_or_truncated"].append({"path": rel, "reason": f"unreadable entry ({type(err).__name__})"})
        return 0
    mode = st.st_mode
    if stat.S_ISLNK(mode):
        try:
            target = str(entry.readlink())
        except OSError as err:
            findings["unscanned_or_truncated"].append(
                {"path": rel, "reason": f"unreadable symlink ({type(err).__name__})"}
            )
        else:
            findings["symlinks"].append({"path": rel, "target": target})
        return 0
    if entry.name.lower() == ".git":
        findings["risky_patterns"].append(
            {
                "path": rel,
                "line": 0,
                "rule": "git_metadata_present",
                "snippet": "strip .git metadata before trusting or installing an external skill",
            }
        )
        return 0
    if stat.S_ISDIR(mode):
        stack.append(entry)
        return 0
    if not stat.S_ISREG(mode):
        findings["unscanned_or_truncated"].append({"path": rel, "reason": "non-regular filesystem entry"})
        return 0
    return _audit_regular_entry(entry, rel_path, st, root, findings)


def audit_directory(root: Path) -> dict[str, Any]:
    """Statically inspect all entries under root without following symlinks or executing code."""
    root_resolved = root.resolve()
    findings: dict[str, list[dict[str, Any]]] = {
        "symlinks": [],
        "executables_outside_scripts": [],
        "orphan_pyc": [],
        "unsafe_chars": [],
        "risky_patterns": [],
        "unscanned_or_truncated": [],
    }
    files_scanned = 0
    stack = [root]
    while stack:
        current = stack.pop()
        rel_dir = current.relative_to(root).as_posix() if current != root else "."
        try:
            entries = sorted(current.iterdir(), key=lambda p: p.name)
        except OSError as err:
            findings["unscanned_or_truncated"].append(
                {"path": rel_dir, "reason": f"unreadable directory ({type(err).__name__})"}
            )
            continue
        for entry in entries:
            files_scanned += _audit_entry(entry, root, stack, findings)

    return {
        "root": str(root_resolved),
        "files_scanned": files_scanned,
        "skipped_binary_or_large": [item["path"] for item in findings["unscanned_or_truncated"]],
        "finding_count": sum(len(items) for items in findings.values()),
        "findings": findings,
    }


def format_text(report: dict[str, Any]) -> str:
    """Format a static skill audit report dict into human-readable lines."""
    lines = [
        f"Static skill audit: {sanitize_output(str(report['root']))}",
        f"Files scanned: {report['files_scanned']} | Findings: {report['finding_count']}",
    ]
    for category, items in report["findings"].items():
        if not items:
            continue
        lines.append(f"\n[{category}] ({len(items)})")
        for item in items:
            detail = " ".join(f"{k}={sanitize_output(str(v))}" for k, v in item.items() if k != "path")
            lines.append(f"  - {sanitize_output(str(item['path']))}: {detail}")
    return "\n".join(lines) + "\n"


def main(argv: list[str] | None = None) -> int:
    """Parse CLI arguments, run read-only static audit, and emit findings."""
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    if sys.version_info >= (3, 14):
        parser.suggest_on_error = True
    parser.add_argument("root", type=Path, help="Untrusted skill directory to audit statically")
    parser.add_argument("--json", action="store_true", dest="as_json", help="Emit structured JSON output")
    args = parser.parse_args(argv)
    if not args.root.exists() or not args.root.is_dir():
        parser.error(f"not a directory: {args.root}")
    try:
        report = audit_directory(args.root)
    except OSError as error:
        if args.as_json:
            sys.stderr.write(json.dumps({"ok": False, "error": str(error)}) + "\n")
        else:
            sys.stderr.write(f"Error: {sanitize_output(str(error))}\n")
        return 1
    sys.stdout.write(json.dumps(report, indent=2) + "\n" if args.as_json else format_text(report))
    return 1 if report["finding_count"] > 0 else 0


if __name__ == "__main__":
    raise SystemExit(main())
