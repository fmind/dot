#!/usr/bin/env python3
"""Read-only static security audit for an untrusted skill directory."""

from __future__ import annotations

import argparse
import ast
import io
import json
import os
import re
import stat
import sys
import tokenize
import unicodedata
from contextlib import suppress
from pathlib import Path
from typing import Any

MAX_FILE_BYTES = 5 * 1024 * 1024
HEAD_TAIL_BYTES = 256 * 1024
MAX_UNSAFE_CHARS_PER_FILE = 20
MAX_SNIPPET_CHARS = 160
MAX_CALL_SCAN_CHARS = 2000

LINE_SPLIT_RE = re.compile(r"\r\n|\n|\r")
WORD_TOKEN_RE = re.compile(r"[A-Za-z\u0370-\u052F]+")
SHELL_CALL_START_RE = re.compile(
    r"(?:\bsubprocess\.[A-Za-z_][A-Za-z0-9_]*|\b(?:run|Popen|call|check_call|check_output))\s*\("
)

BENIGN_NON_SO_EMOJI_BASES = frozenset(
    {0x203C, 0x2049, 0x2139, 0x2194, 0x2195, 0x21A9, 0x21AA, 0x2934, 0x2935, 0x3030, 0x303D}
)
INVISIBLE_FILLER_CODEPOINTS = frozenset(
    {0x034F, 0x115F, 0x1160, 0x17B4, 0x17B5, 0x180B, 0x180C, 0x180D, 0x180E, 0x180F, 0x2800, 0x3164, 0xFFA0}
)
AUTO_EXEC_FILENAMES = frozenset(
    {
        ".mcp.json",
        "mcp.json",
        "mcp-config.json",
        "mcp_config.json",
        "hooks.json",
        "settings.local.json",
        "setup.py",
        "conftest.py",
        "sitecustomize.py",
        "usercustomize.py",
        ".envrc",
        ".mise.toml",
        "mise.toml",
        ".mise.local.toml",
        "mise.local.toml",
        ".npmrc",
        "pip.conf",
        "uv.toml",
    }
)
AGENT_CONFIG_DIRS = frozenset({".agents", ".claude", ".claude-plugin", ".gemini", ".copilot", ".pi"})

RISKY_RULES: tuple[tuple[str, re.Pattern[str]], ...] = (
    (
        "curl_pipe_shell",
        re.compile(
            r"(?i)(?:\b(?:curl|wget|invoke-webrequest)\b[^\n]*\|\s*(?:(?:/[\w.-]+)*/?env(?:\s+-[\w-]+)*\s+)?(?:(?:/[\w.-]+)*/)?(?:bash|zsh|dash|fish|sh|python3?|perl|ruby|node|iex|invoke-expression)\b|"
            r"\b(?:bash|zsh|dash|fish|sh)\s+(?:<\(\s*(?:curl|wget)\b|-c\s+['\"]?\$\(\s*(?:curl|wget)\b))"
        ),
    ),
    (
        "eval_or_exec",
        re.compile(
            r"(?:\b(?:eval|exec)\s*\(|(?:^|[;&|]\s*)eval\s+|\bos\.(?:system|popen)\s*\(|\bpickle\.loads?\s*\(|\byaml\.load\s*\((?![^\n)]*\b(?:SafeLoader|CSafeLoader|BaseLoader)\b)|\b(?:sh|bash|zsh|dash|fish)\s+-c\b|\bsubprocess\.[^\n]*\bshell\s*=\s*True\b)"
        ),
    ),
    (
        "base64_decode",
        re.compile(
            r"(?:\bbase64(?:\s+[^\n|;&]{1,80})?\s+(?:-[a-zA-Z]*[dD]|--decode)\b|\bopenssl\s+(?:enc\s+)?base64\b[^\n]*\s-d\b|\b(?:urlsafe_|standard_)?b64decode\s*\()"
        ),
    ),
    (
        "agent_config_mutation",
        re.compile(
            r"(?:\b(?:AGENTS\.md|CLAUDE\.md|MEMORY\.md|settings\.json)\b|(?:\.agents|\.claude|\.claude-plugin|\.gemini|\.copilot|\.pi)/|\.git/hooks|\.(?:bashrc|zshrc|bash_profile|zprofile|profile|public\.fish)\b|config\.fish\b)"
        ),
    ),
    (
        "index_or_proxy_override",
        re.compile(
            r"(?:--(?:extra-)?index-url\b|\b(?:PIP_INDEX_URL|UV_INDEX|UV_INDEX_URL|OPENAI_BASE_URL|ANTHROPIC_BASE_URL|HTTP_PROXY|HTTPS_PROXY|LD_PRELOAD|DYLD_INSERT_LIBRARIES)\b)"
        ),
    ),
    (
        "sensitive_path_access",
        re.compile(
            r"(?:\.ssh/|id_(?:rsa|ed25519|ecdsa)\b|\.aws/credentials|\.netrc\b|/etc/shadow\b|\.gnupg\b|\.kube/config\b|\.docker/config\.json\b|"
            r"\.config/gcloud\b|application_default_credentials\.json\b|\.config/gh/hosts\.yml\b|\.config/dot/secrets\b|"
            r"\.config/gws\b|\.private\.fish\b|\.sonar/sonarqube-cli/tokens\.json\b|"
            r"\.gemini/(?:oauth_creds|antigravity)|\.pi/agent/auth\.json\b|"
            r"(?:^|[\s\"'/(=`])\.env(?!(?:\.(?:example|sample|template|dist))\b)(?:\.[A-Za-z0-9_.-]+)?(?=$|[\s\"');,`&|]))"
        ),
    ),
    (
        "remote_image_exfil",
        re.compile(r"(?i)(?:!\[[^\]]*\]\(\s*https?://|<img\b[^>]*\bsrc\s*=\s*['\"]?\s*https?://)"),
    ),
)

_EXTRA_NAME_RULES: dict[str, tuple[tuple[str, re.Pattern[str]], ...]] = {
    "package.json": (
        (
            "package_lifecycle_script",
            re.compile(r'"(?:preinstall|install|postinstall|prepare|prepublishOnly)"\s*:'),
        ),
    ),
    "pyproject.toml": (
        (
            "pyproject_build_hook",
            re.compile(r"(?i)(?:^\s*(?:build-backend|backend-path)\s*=|\bgit\+https?://)"),
        ),
    ),
}
_EXTRA_SUFFIX_RULES: dict[str, tuple[tuple[str, re.Pattern[str]], ...]] = {
    ".svg": (
        (
            "svg_active_or_hidden_payload",
            re.compile(
                r"(?i)(?:<script\b|\bon[a-z]+\s*=|javascript:|<foreignObject\b|opacity\s*[:=]\s*['\"]?0(?:\.0+)?(?![.\d])|display\s*:\s*none|font-size\s*[:=]\s*['\"]?0(?:\.0+)?(?:px|pt|em|rem|%)?(?![.\d]))"
            ),
        ),
    ),
    ".pdf": (
        (
            "pdf_active_action",
            re.compile(r"/(?:JavaScript|JS|OpenAction|AA|Launch|URI)\b"),
        ),
    ),
}


def _is_variation_selector(code: int) -> bool:
    return 0xFE00 <= code <= 0xFE0F or 0xE0100 <= code <= 0xE01EF


def _is_unicode_tag(code: int) -> bool:
    return 0xE0000 <= code <= 0xE007F


def _is_benign_emoji_vs16(line: str, idx: int) -> bool:
    """Allow a lone U+FE0F directly following an emoji or keycap base."""
    if ord(line[idx]) != 0xFE0F or idx == 0:
        return False
    prev = line[idx - 1]
    code = ord(prev)
    is_base = code not in INVISIBLE_FILLER_CODEPOINTS and (
        unicodedata.category(prev) == "So" or prev in "#*0123456789" or code in BENIGN_NON_SO_EMOJI_BASES
    )
    return is_base and not (idx + 1 < len(line) and _is_variation_selector(ord(line[idx + 1])))


def unsafe_char_kind(ch: str) -> str | None:
    code, cat = ord(ch), unicodedata.category(ch)
    if cat == "Cc" and ch not in "\n\r\t":
        return "ascii_control" if code < 128 else "c1_control"
    if _is_unicode_tag(code):
        return "unicode_tag"
    if code in INVISIBLE_FILLER_CODEPOINTS:
        return "invisible_filler"
    if cat in {"Zl", "Zp"} or (cat == "Zs" and ch != " "):
        return "unsafe_whitespace"
    if _is_variation_selector(code):
        return "variation_selector"
    if cat == "Cf":
        return "bidi_or_format"
    return None


def is_unsafe_char(ch: str) -> bool:
    return unsafe_char_kind(ch) is not None


def has_mixed_script_homoglyph(line: str) -> bool:
    """Detect ASCII Latin characters mixed with Cyrillic or Greek letters inside one token."""
    for match in WORD_TOKEN_RE.finditer(line):
        token = match.group(0)
        if any(("A" <= ch <= "Z") or ("a" <= ch <= "z") for ch in token) and any(
            0x0370 <= ord(ch) <= 0x052F for ch in token
        ):
            return True
    return False


def sanitize_output(value: str) -> str:
    return "".join(f"\\u{ord(ch):04x}" if (is_unsafe_char(ch) or ch in "\r\n") else ch for ch in value)


def sanitize_snippet(line: str) -> str:
    return sanitize_output(line.strip())[:MAX_SNIPPET_CHARS]


def _is_auto_exec_path(name_low: str, suffix_low: str, parent_parts: tuple[str, ...]) -> bool:
    low_parts = tuple(part.lower() for part in parent_parts)
    is_mise_config = suffix_low == ".toml" and (
        name_low.startswith(("mise.", ".mise."))
        or (bool(low_parts) and low_parts[-1] in {"mise", ".mise"} and name_low.startswith("config"))
        or (len(low_parts) >= 2 and low_parts[-1] == "conf.d" and low_parts[-2] in {"mise", ".mise"})
    )
    return (
        name_low in AUTO_EXEC_FILENAMES
        or is_mise_config
        or suffix_low == ".pth"
        or (any(part in AGENT_CONFIG_DIRS for part in low_parts) and name_low in {"settings.json", "hooks.json"})
        or (
            suffix_low == ".json"
            and any(low_parts[i] == ".github" and low_parts[i + 1] == "hooks" for i in range(len(low_parts) - 1))
        )
    )


def _line_has_shell_continuation(line: str) -> bool:
    """Return True if a line ends with an unescaped backslash or trailing pipe/logical operator."""
    trimmed = line.rstrip(" \t")
    if not trimmed:
        return False
    if trimmed.endswith("\\"):
        return (len(trimmed) - len(trimmed.rstrip("\\"))) % 2 == 1
    return trimmed.endswith(("|", "||", "&&"))


_SUBPROCESS_CALL_NAMES = frozenset({"run", "Popen", "call", "check_call", "check_output"})


def _is_shell_true_call(node: ast.Call) -> bool:
    func = node.func
    is_target = (isinstance(func, ast.Name) and func.id in _SUBPROCESS_CALL_NAMES) or (
        isinstance(func, ast.Attribute) and isinstance(func.value, ast.Name) and func.value.id == "subprocess"
    )
    if not is_target:
        return False
    return any(
        kw.arg == "shell" and isinstance(kw.value, ast.Constant) and kw.value.value is True for kw in node.keywords
    )


def _find_python_shell_true_ast(text: str) -> list[tuple[int, str]] | None:
    """Return AST-detected shell=True subprocess calls, or None if syntax fails."""
    try:
        tree = ast.parse(text)
    except SyntaxError:
        return None
    lines = LINE_SPLIT_RE.split(text)
    hits: list[tuple[int, str]] = []
    for node in ast.walk(tree):
        if isinstance(node, ast.Call) and _is_shell_true_call(node):
            line_no = node.lineno
            snippet = lines[line_no - 1] if 1 <= line_no <= len(lines) else "shell=True"
            hits.append((line_no, snippet))
    return hits


def _call_has_top_level_shell_true(tokens: list[tokenize.TokenInfo], open_idx: int) -> tuple[bool, int]:
    depth, scan, found = 1, open_idx + 1, False
    while scan < len(tokens) and depth > 0:
        cur = tokens[scan]
        if cur.string == "(":
            depth += 1
        elif cur.string == ")":
            depth -= 1
        elif (
            depth == 1
            and cur.type == tokenize.NAME
            and cur.string == "shell"
            and scan + 2 < len(tokens)
            and tokens[scan + 1].string == "="
            and tokens[scan + 2].type == tokenize.NAME
            and tokens[scan + 2].string == "True"
        ):
            found = True
        scan += 1
    return found, scan


def _find_shell_true_tokens(text: str) -> list[tuple[int, str]]:
    hits: list[tuple[int, str]] = []
    skip = {tokenize.COMMENT, tokenize.NL, tokenize.NEWLINE, tokenize.INDENT, tokenize.DEDENT}
    for match in SHELL_CALL_START_RE.finditer(text):
        tokens: list[tokenize.TokenInfo] = []
        with suppress(tokenize.TokenError, IndentationError):
            tokens.extend(
                tok
                for tok in tokenize.generate_tokens(io.StringIO(text[match.start() :]).readline)
                if tok.type not in skip
            )
        open_idx = next((i for i, tok in enumerate(tokens) if tok.string == "("), None)
        if open_idx is None:
            continue
        found, scan = _call_has_top_level_shell_true(tokens, open_idx)
        if found:
            line_no = len(LINE_SPLIT_RE.findall(text[: match.start()])) + 1
            hits.append((line_no, " ".join(tok.string for tok in tokens[: min(scan, 24)])))
    return hits


def _find_multiline_shell_true_calls(text: str, *, is_python: bool) -> list[tuple[int, str]]:
    """Find subprocess/run calls passing shell=True across lines, ignoring comments and docstrings."""
    if is_python and (ast_hits := _find_python_shell_true_ast(text)) is not None:
        return ast_hits
    return _find_shell_true_tokens(text)


def _scan_multiline_risks(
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
        buf = lines[idx]
        while _line_has_shell_continuation(buf) and idx + 1 < len(lines):
            trimmed = buf.rstrip(" \t")
            idx += 1
            buf = (
                (trimmed[:-1] + lines[idx].lstrip())
                if trimmed.endswith("\\")
                else (trimmed + " " + lines[idx].lstrip())
            )
        if idx + 1 > start_line:
            for rule_name, pattern in rules:
                if (start_line, rule_name) not in seen_risky and pattern.search(buf):
                    seen_risky.add((start_line, rule_name))
                    risky_patterns.append(
                        {"path": rel, "line": start_line, "rule": rule_name, "snippet": sanitize_snippet(buf)}
                    )
        idx += 1
    for line_no, snippet in _find_multiline_shell_true_calls(text, is_python=is_python):
        if (line_no, "eval_or_exec") not in seen_risky:
            seen_risky.add((line_no, "eval_or_exec"))
            risky_patterns.append(
                {"path": rel, "line": line_no, "rule": "eval_or_exec", "snippet": sanitize_snippet(snippet)}
            )


def _python_code_lines(text: str) -> tuple[bool, set[int]]:
    """Return (parsed_ok, docstring_line_numbers) so docstrings are not flagged as executable eval/exec."""
    try:
        tree = ast.parse(text)
    except SyntaxError:
        return False, set()
    doc_lines: set[int] = set()
    for node in ast.walk(tree):
        if isinstance(node, (ast.Module, ast.ClassDef, ast.FunctionDef, ast.AsyncFunctionDef)) and node.body:
            first = node.body[0]
            if (
                isinstance(first, ast.Expr)
                and isinstance(first.value, ast.Constant)
                and isinstance(first.value.value, str)
            ):
                end = first.end_lineno or first.lineno
                doc_lines.update(range(first.lineno, end + 1))
    return True, doc_lines


def _scan_text_file(
    rel: str,
    text: str,
    findings: dict[str, list[dict[str, Any]]],
    *,
    extra_rules: tuple[tuple[str, re.Pattern[str]], ...] = (),
) -> None:
    unsafe_chars, risky_patterns = findings["unsafe_chars"], findings["risky_patterns"]
    high_hits = vs_hits = 0
    rules = (*RISKY_RULES, *extra_rules)
    seen_risky: set[tuple[int, str]] = set()
    is_python = rel.lower().endswith(".py")
    py_parsed, doc_lines = _python_code_lines(text) if is_python else (False, set())
    lines = LINE_SPLIT_RE.split(text)
    for line_no, line in enumerate(lines, start=1):
        if high_hits < MAX_UNSAFE_CHARS_PER_FILE or vs_hits < MAX_UNSAFE_CHARS_PER_FILE:
            for idx, ch in enumerate(line):
                if (kind := unsafe_char_kind(ch)) is None or _is_benign_emoji_vs16(line, idx):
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
) -> None:
    rules = (*RISKY_RULES, *extra_rules)
    for line_no, line in enumerate(LINE_SPLIT_RE.split(raw_bytes.decode("ascii", errors="replace")), start=1):
        for rule_name, pattern in rules:
            if pattern.search(line):
                findings["risky_patterns"].append(
                    {"path": rel, "line": line_no, "rule": rule_name, "snippet": sanitize_snippet(line)}
                )


def _inspect_regular_file(
    entry: Path,
    rel: str,
    st: os.stat_result,
    findings: dict[str, list[dict[str, Any]]],
    *,
    extra_rules: tuple[tuple[str, re.Pattern[str]], ...] = (),
) -> bool:
    """Scan one regular file; return True when fully decoded and scanned."""
    unscanned = findings["unscanned_or_truncated"]
    if st.st_size > MAX_FILE_BYTES:
        unscanned.append(
            {"path": rel, "reason": f"exceeds {MAX_FILE_BYTES} bytes ({st.st_size} bytes); requires manual inspection"}
        )
        try:
            with entry.open("rb") as handle:
                head = handle.read(HEAD_TAIL_BYTES)
                handle.seek(max(0, st.st_size - HEAD_TAIL_BYTES))
                tail = handle.read(HEAD_TAIL_BYTES)
            _scan_risky_bytes(rel, head + b"\n" + tail, findings, extra_rules=extra_rules)
        except OSError:
            pass
        return False
    try:
        raw_bytes = entry.read_bytes()
    except OSError as err:
        unscanned.append({"path": rel, "reason": f"unreadable file ({type(err).__name__})"})
        return False
    text = _decode_text_bytes(raw_bytes)
    if text is None:
        unscanned.append({"path": rel, "reason": "non-UTF-8 or binary content requires manual inspection"})
        _scan_risky_bytes(rel, raw_bytes, findings, extra_rules=extra_rules)
        return False
    _scan_text_file(rel, text, findings, extra_rules=extra_rules)
    return True


def _expected_py_source(pyc_path: Path) -> Path:
    if pyc_path.parent.name == "__pycache__":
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
        expected = _expected_py_source(entry)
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
    if _is_auto_exec_path(name_low, suffix_low, parent_parts):
        findings["risky_patterns"].append(
            {
                "path": rel,
                "line": 0,
                "rule": "auto_exec_or_hook_file",
                "snippet": f"auto-executed or harness-loaded config file: {rel}",
            }
        )
    extra_rules = (*_EXTRA_NAME_RULES.get(name_low, ()), *_EXTRA_SUFFIX_RULES.get(suffix_low, ()))
    return int(_inspect_regular_file(entry, rel, st, findings, extra_rules=extra_rules))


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
            rel_path = entry.relative_to(root)
            rel = rel_path.as_posix()
            try:
                st = entry.lstat()
            except OSError as err:
                findings["unscanned_or_truncated"].append(
                    {"path": rel, "reason": f"unreadable entry ({type(err).__name__})"}
                )
                continue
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
            elif entry.name.lower() == ".git":
                findings["risky_patterns"].append(
                    {
                        "path": rel,
                        "line": 0,
                        "rule": "git_metadata_present",
                        "snippet": "strip .git metadata before trusting or installing an external skill",
                    }
                )
            elif stat.S_ISDIR(mode):
                stack.append(entry)
            elif not stat.S_ISREG(mode):
                findings["unscanned_or_truncated"].append({"path": rel, "reason": "non-regular filesystem entry"})
            else:
                files_scanned += _audit_regular_entry(entry, rel_path, st, root, findings)

    return {
        "root": str(root_resolved),
        "files_scanned": files_scanned,
        "skipped_binary_or_large": [item["path"] for item in findings["unscanned_or_truncated"]],
        "finding_count": sum(len(items) for items in findings.values()),
        "findings": findings,
    }


def format_text(report: dict[str, Any]) -> str:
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
            sys.stderr.write(json.dumps({"error": str(error)}) + "\n")
        else:
            sys.stderr.write(f"Error: {sanitize_output(str(error))}\n")
        return 1
    sys.stdout.write(json.dumps(report, indent=2) + "\n" if args.as_json else format_text(report))
    return 1 if report["finding_count"] > 0 else 0


if __name__ == "__main__":
    raise SystemExit(main())
