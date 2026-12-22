"""Rules, character-safety classifiers, and output sanitization helpers for static_audit.py."""

from __future__ import annotations

import ast
import io
import re
import tokenize
import unicodedata
from contextlib import suppress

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
            r"(?:^|[\s\"'/(=`])\.env(?!(?:\.(?:example|sample|template|dist))(?=$|[\s\"');,`&|]))(?:\.[A-Za-z0-9_.-]+)?(?=$|[\s\"');,`&|]))"
        ),
    ),
    (
        "remote_image_exfil",
        re.compile(r"(?i)(?:!\[[^\]]*\]\(\s*https?://|<img\b[^>]*\bsrc\s*=\s*['\"]?\s*https?://)"),
    ),
)

EXTRA_NAME_RULES: dict[str, tuple[tuple[str, re.Pattern[str]], ...]] = {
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
EXTRA_SUFFIX_RULES: dict[str, tuple[tuple[str, re.Pattern[str]], ...]] = {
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


def is_benign_emoji_vs16(line: str, idx: int) -> bool:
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
    """Classify a single character as an unsafe control/invisible/bidi codepoint, or None."""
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
    return "bidi_or_format" if cat == "Cf" else None


def is_unsafe_char(ch: str) -> bool:
    """Return True if a character falls into any unsafe control/invisible/bidi class."""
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
    """Escape unsafe characters and line breaks before printing untrusted text."""
    return "".join(f"\\u{ord(ch):04x}" if (is_unsafe_char(ch) or ch in "\r\n") else ch for ch in value)


def sanitize_snippet(line: str) -> str:
    """Return a bounded, control-char-escaped snippet for a finding."""
    return sanitize_output(line.strip())[:MAX_SNIPPET_CHARS]


def is_auto_exec_path(name_low: str, suffix_low: str, parent_parts: tuple[str, ...]) -> bool:
    """Return True if a path is an auto-executed hook, config, or startup file."""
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


def line_has_shell_continuation(line: str) -> bool:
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
        kw.arg == "shell" and isinstance(kw.value, ast.Constant) and bool(kw.value.value) for kw in node.keywords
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
            and (
                (tokens[scan + 2].type == tokenize.NAME and tokens[scan + 2].string == "True")
                or (tokens[scan + 2].type == tokenize.NUMBER and tokens[scan + 2].string not in {"0", "0.0"})
            )
        ):
            found = True
        scan += 1
    return found, scan


def _find_shell_true_tokens(text: str) -> list[tuple[int, str]]:
    hits: list[tuple[int, str]] = []
    skip = {tokenize.COMMENT, tokenize.NL, tokenize.NEWLINE, tokenize.INDENT, tokenize.DEDENT}
    for match in SHELL_CALL_START_RE.finditer(text):
        window = text[match.start() : match.start() + MAX_CALL_SCAN_CHARS]
        tokens: list[tokenize.TokenInfo] = []
        depth = 0
        seen_open = False
        with suppress(tokenize.TokenError, IndentationError):
            for tok in tokenize.generate_tokens(io.StringIO(window).readline):
                if tok.type in skip:
                    continue
                tokens.append(tok)
                if tok.string == "(":
                    depth += 1
                    seen_open = True
                elif tok.string == ")" and seen_open:
                    depth -= 1
                    if depth == 0:
                        break
        open_idx = next((i for i, tok in enumerate(tokens) if tok.string == "("), None)
        if open_idx is None:
            continue
        found, scan = _call_has_top_level_shell_true(tokens, open_idx)
        if found:
            line_no = len(LINE_SPLIT_RE.findall(text[: match.start()])) + 1
            hits.append((line_no, " ".join(tok.string for tok in tokens[: min(scan, 24)])))
    return hits


def find_multiline_shell_true_calls(text: str, *, is_python: bool) -> list[tuple[int, str]]:
    """Find subprocess/run calls passing shell=True across lines, ignoring comments and docstrings."""
    if is_python and (ast_hits := _find_python_shell_true_ast(text)) is not None:
        return ast_hits
    return _find_shell_true_tokens(text)


def python_code_lines(text: str) -> tuple[bool, set[int]]:
    """Return (parsed_ok, pure_docstring_line_numbers) so docstrings are not flagged while same-line code is."""
    try:
        tree = ast.parse(text)
    except SyntaxError:
        return False, set()
    lines = LINE_SPLIT_RE.split(text)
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
                # Skip lines that hold non-docstring code (e.g. `def f(): """doc"""; eval(x)`).
                # AST col_offset/end_col_offset are UTF-8 byte offsets, not str indices.
                if first.end_col_offset is None:
                    continue
                if first.lineno == end:
                    line_bytes = (lines[first.lineno - 1] if 1 <= first.lineno <= len(lines) else "").encode("utf-8")
                    if first.col_offset > 0 and line_bytes[: first.col_offset].strip():
                        continue
                    if line_bytes[first.end_col_offset :].strip():
                        continue
                else:
                    first_bytes = (lines[first.lineno - 1] if 1 <= first.lineno <= len(lines) else "").encode("utf-8")
                    last_bytes = (lines[end - 1] if 1 <= end <= len(lines) else "").encode("utf-8")
                    start_doc = first.lineno + 1 if first_bytes[: first.col_offset].strip() else first.lineno
                    end_doc = end - 1 if last_bytes[first.end_col_offset :].strip() else end
                    if start_doc <= end_doc:
                        doc_lines.update(range(start_doc, end_doc + 1))
                    continue
                doc_lines.update(range(first.lineno, end + 1))
    return True, doc_lines
