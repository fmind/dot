"""Theme CSS definitions, favicons, and offline HTML audit helpers for build_html.py."""

from __future__ import annotations

import html
import re
from html.parser import HTMLParser
from pathlib import Path

DEFAULT_MAX_BYTES = 5_000_000

_ASSET_ATTRS: dict[str, tuple[str, ...]] = {
    "a": ("ping",),
    "area": ("ping",),
    "audio": ("src",),
    "base": ("href",),
    "body": ("background",),
    "button": ("formaction",),
    "embed": ("src",),
    "feimage": ("href", "xlink:href"),
    "form": ("action",),
    "iframe": ("src",),
    "image": ("href", "xlink:href"),
    "img": ("src", "srcset"),
    "input": ("src", "formaction"),
    "link": ("href", "imagesrcset"),
    "object": ("data",),
    "script": ("src", "href", "xlink:href"),
    "source": ("src", "srcset"),
    "table": ("background",),
    "tbody": ("background",),
    "td": ("background",),
    "tfoot": ("background",),
    "th": ("background",),
    "thead": ("background",),
    "tr": ("background",),
    "track": ("src",),
    "use": ("href", "xlink:href"),
    "video": ("src", "poster"),
}
_NO_DATA_ATTRS: dict[str, frozenset[str]] = {
    "base": frozenset({"href"}),
    "button": frozenset({"formaction"}),
    "embed": frozenset({"src"}),
    "form": frozenset({"action"}),
    "iframe": frozenset({"src"}),
    "input": frozenset({"formaction"}),
    "object": frozenset({"data"}),
    "script": frozenset({"src", "href", "xlink:href"}),
}
_ICON_REL_TOKENS = frozenset({"icon", "shortcut", "apple-touch-icon", "mask-icon"})
_DOCTYPE_DECL_RE = re.compile(r"^doctype\s+html(?:\s|$)", re.IGNORECASE)
_CSS_URL_START_RE = re.compile(r"\burl\(", re.IGNORECASE)
_CSS_IMAGE_SET_START_RE = re.compile(r"(?:-webkit-)?image-set\(", re.IGNORECASE)
_META_REFRESH_TIMEOUT_RE = re.compile(r"^\d+(?:\.\d*)?")
_META_REFRESH_URL_PREFIX_RE = re.compile(r"^url\s*=\s*", re.IGNORECASE)
_CSS_IMPORT_RE = re.compile(r"@import(?:\s+|(?=['\"]))(?:url\(\s*)?['\"]?([^'\"\s);]+)", re.IGNORECASE)
_CSS_ESCAPE_RE = re.compile(r"\\(?:\r\n|[\r\n\f]|([0-9a-fA-F]{1,6})(?:\r\n|[ \t\r\n\f])?|([^\r\n\f0-9a-fA-F]))")
_MAX_SRCDOC_DEPTH = 8

FMIND_FAVICON = (
    "data:image/svg+xml,"
    "%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 32 32'%3E"
    "%3Crect width='32' height='32' rx='8' fill='%23174ea6'/%3E"
    "%3Ctext x='16' y='21' text-anchor='middle' fill='%23ffffff' "
    "font-family='sans-serif' font-size='15' font-weight='700'%3EF%3C/text%3E"
    "%3C/svg%3E"
)
NEUTRAL_FAVICON = (
    "data:image/svg+xml,"
    "%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 32 32'%3E"
    "%3Crect width='32' height='32' rx='8' fill='%231f2937'/%3E"
    "%3Ccircle cx='16' cy='16' r='5' fill='%23ffffff'/%3E"
    "%3C/svg%3E"
)

NEUTRAL_THEME = """@theme {
  --color-canvas: #ffffff;
  --color-panel: #f3f4f6;
  --color-border: #9ca3af;
  --color-muted: #4b5563;
  --color-foreground: #111827;
  --color-primary: #1f2937;
  --color-focus: #374151;
  --color-selection: #e5e7eb;
  --color-error: #991b1b;
  --color-warning: #92400e;
  --color-success: #166534;
  --color-type: #4b5563;
  --color-information: #155e75;
}
@plugin "daisyui/theme" {
  name: "neutral";
  default: true;
  prefersdark: false;
  color-scheme: light;
  --color-base-100: #ffffff;
  --color-base-200: #f3f4f6;
  --color-base-300: #9ca3af;
  --color-base-content: #111827;
  --color-primary: #1f2937;
  --color-primary-content: #ffffff;
  --color-secondary: #4b5563;
  --color-secondary-content: #ffffff;
  --color-accent: #1f2937;
  --color-accent-content: #ffffff;
  --color-neutral: #111827;
  --color-neutral-content: #ffffff;
  --color-info: #155e75;
  --color-info-content: #ffffff;
  --color-success: #166534;
  --color-success-content: #ffffff;
  --color-warning: #92400e;
  --color-warning-content: #ffffff;
  --color-error: #991b1b;
  --color-error-content: #ffffff;
}
"""

BASE_RULES_FMIND = """
body {
  font-family: "Google Sans", system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
}
code, pre, .font-mono {
  font-family: "Google Sans Code", ui-monospace, SFMono-Regular, Menlo, monospace;
}
"""

BASE_RULES_NEUTRAL = """
body {
  font-family: system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
}
code, pre, .font-mono {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
}
"""

COMMON_CSS_RULES = """
@media (prefers-reduced-motion: reduce) {
  *, *::before, *::after {
    transition-duration: 0.01ms !important;
    animation-duration: 0.01ms !important;
  }
}
.vega-bindings {
  margin-top: 12px;
  font-size: 13px;
  color: var(--color-muted, #595d62);
}
.vega-bindings select {
  margin-left: 8px;
  padding: 4px 10px;
  border: 1px solid var(--color-muted, #595d62);
  border-radius: 8px;
  background: var(--color-canvas, #ffffff);
  color: var(--color-foreground, #202124);
}
"""


def _is_fragment_or_empty(value: str) -> bool:
    cleaned = value.strip()
    return not cleaned or cleaned.startswith("#")


def _is_inline_asset_url(value: str) -> bool:
    cleaned = value.strip()
    return not cleaned or cleaned.lower().startswith(("data:", "#"))


def _is_allowed_link_data(url: str, attrs: list[tuple[str, str | None]]) -> bool:
    rel_values = [v or "" for k, v in attrs if k.lower() == "rel"]
    if not rel_values:
        return False
    tokens = {tok.lower() for rel in rel_values for tok in rel.split()}
    return bool(tokens) and tokens <= _ICON_REL_TOKENS and url.strip().lower().startswith("data:image/")


def _is_allowed_asset_url(lower_tag: str, key: str, url: str, attrs: list[tuple[str, str | None]]) -> bool:
    cleaned = url.strip()
    if not cleaned:
        return True
    if key == "ping":
        return False
    if cleaned.startswith("#"):
        return True
    if not cleaned.lower().startswith("data:") or key in _NO_DATA_ATTRS.get(lower_tag, ()):
        return False
    if lower_tag == "link" and key in {"href", "imagesrcset"}:
        return _is_allowed_link_data(cleaned, attrs)
    return True


def _asset_candidates(key: str, raw: str) -> list[str]:
    if key == "ping":
        return raw.split()
    if key in {"srcset", "imagesrcset"}:
        return _split_srcset_urls(raw)
    return [raw]


def _read_css_string(text: str, start: int) -> tuple[str, int]:
    """Read a single- or double-quoted CSS string starting at its opening quote."""
    quote = text[start]
    idx = start + 1
    out: list[str] = []
    while idx < len(text):
        ch = text[idx]
        if ch == "\\" and idx + 1 < len(text):
            out.append(text[idx + 1])
            idx += 2
            continue
        if ch == quote:
            return "".join(out), idx + 1
        out.append(ch)
        idx += 1
    return "".join(out), idx


def _consume_css_balanced(text: str, start: int) -> tuple[str, int]:
    """Read inside balanced parentheses starting right after '(' while honoring quotes and escapes."""
    depth = 1
    idx = start
    quote: str | None = None
    escaped = False
    while idx < len(text) and depth > 0:
        ch = text[idx]
        if escaped:
            escaped = False
        elif ch == "\\":
            escaped = True
        elif quote is not None:
            if ch == quote:
                quote = None
        elif ch in ("'", '"'):
            quote = ch
        elif ch == "(":
            depth += 1
        elif ch == ")":
            depth -= 1
            if depth == 0:
                return text[start:idx], idx + 1
        idx += 1
    return text[start:], idx


def _iter_image_set_bodies(css_text: str) -> list[str]:
    return [_consume_css_balanced(css_text, m.end())[0] for m in _CSS_IMAGE_SET_START_RE.finditer(css_text)]


def _iter_css_url_targets(css_text: str) -> list[str]:
    targets: list[str] = []
    for match in _CSS_URL_START_RE.finditer(css_text):
        stripped = _consume_css_balanced(css_text, match.end())[0].strip()
        if not stripped:
            continue
        target = _read_css_string(stripped, 0)[0] if stripped[0] in ("'", '"') else stripped
        if target.strip():
            targets.append(target.strip())
    return targets


def _iter_image_set_string_urls(body: str) -> list[str]:
    """Collect bare string URL candidates inside image-set() while skipping type() and url() calls."""
    urls: list[str] = []
    idx, n = 0, len(body)
    while idx < n:
        ch = body[idx]
        if ch in ("'", '"'):
            value, idx = _read_css_string(body, idx)
            urls.append(value)
            continue
        if ch.isalpha() or ch in ("_", "-"):
            start = idx
            while idx < n and (body[idx].isalnum() or body[idx] in ("_", "-")):
                idx += 1
            if idx < n and body[idx] == "(":
                name = body[start:idx].lower()
                inner, idx = _consume_css_balanced(body, idx + 1)
                if name not in {"type", "url"}:
                    urls.extend(_iter_image_set_string_urls(inner))
            continue
        idx += 1
    return urls


def _extract_meta_refresh_target(content: str) -> str | None:
    stripped = content.strip()
    if not stripped:
        return None
    timeout_match = _META_REFRESH_TIMEOUT_RE.match(stripped)
    if timeout_match is None:
        return stripped
    rest = stripped[timeout_match.end() :].lstrip()
    if not rest:
        return None
    if rest[0] in ";,":
        rest = rest[1:].lstrip()
    rest = _META_REFRESH_URL_PREFIX_RE.sub("", rest)
    if rest and rest[0] in ("'", '"'):
        q = rest[0]
        rest = rest[1:]
        end_q = rest.find(q)
        if end_q != -1:
            rest = rest[:end_q]
    return rest.strip() or None


def _decode_css_escape(match: re.Match[str]) -> str:
    hex_digits = match.group(1)
    if isinstance(hex_digits, str):
        cp = int(hex_digits, 16)
        if 1 <= cp <= 0x10FFFF and not (0xD800 <= cp <= 0xDFFF):
            return chr(cp)
        return "\ufffd"
    literal = match.group(2)
    if isinstance(literal, str):
        return literal
    return ""


def _unescape_css(css_text: str) -> str:
    return _CSS_ESCAPE_RE.sub(_decode_css_escape, css_text)


def _scan_css_for_assets(css_text: str, location: str) -> list[str]:
    found: list[str] = []
    for match in _CSS_IMPORT_RE.finditer(css_text):
        target = match.group(1).strip()
        if target and not _is_fragment_or_empty(target):
            found.append(f"{location}: disallowed CSS @import ({target})")
    found.extend(
        f"{location}: disallowed CSS url() asset ({target})"
        for target in _iter_css_url_targets(css_text)
        if target and not _is_inline_asset_url(target)
    )
    found.extend(
        f"{location}: disallowed CSS image-set() asset ({target.strip()})"
        for raw_body in _iter_image_set_bodies(css_text)
        for target in _iter_image_set_string_urls(raw_body)
        if target.strip() and not _is_inline_asset_url(target)
    )
    return found


def _audit_css_text(css_text: str, location: str, findings: list[str]) -> None:
    cleaned = strip_css_comments(css_text)
    decoded = _unescape_css(cleaned)
    seen = set(findings)
    candidates = _scan_css_for_assets(cleaned, location)
    if decoded != cleaned:
        candidates.extend(_scan_css_for_assets(decoded, location))
    for item in candidates:
        if item not in seen:
            seen.add(item)
            findings.append(item)


def _emit_srcset_token(token: str, urls: list[str]) -> None:
    if not token:
        return
    if not token.lower().startswith("data:") and "," in token:
        urls.extend(part for part in token.split(",") if part)
    else:
        urls.append(token)


def _split_srcset_urls(raw: str) -> list[str]:
    """Extract candidate URLs from an HTML srcset attribute without splitting inside data: URIs."""
    urls: list[str] = []
    i, n = 0, len(raw)
    while i < n:
        while i < n and (raw[i].isspace() or raw[i] == ","):
            i += 1
        if i >= n:
            break
        start = i
        while i < n and not raw[i].isspace():
            i += 1
        token = raw[start:i]
        trailing_comma = token.endswith(",")
        _emit_srcset_token(token.rstrip(",") if trailing_comma else token, urls)
        if not trailing_comma:
            while i < n and raw[i] != ",":
                i += 1
            if i < n and raw[i] == ",":
                i += 1
    return urls


class _OfflineAuditParser(HTMLParser):
    def __init__(self, *, depth: int = 0) -> None:
        super().__init__(convert_charrefs=True)
        self.findings: list[str] = []
        self.doctype_count = 0
        self._depth = depth
        self._in_style = False
        self._style_chunks: list[str] = []

    def handle_decl(self, decl: str) -> None:
        if _DOCTYPE_DECL_RE.match(decl.strip()):
            self.doctype_count += 1

    def _audit_navigation_tag(self, lower_tag: str, attrs: list[tuple[str, str | None]]) -> None:
        if lower_tag != "meta":
            return
        if not any(k.lower() == "http-equiv" and (v or "").strip().lower() == "refresh" for k, v in attrs):
            return
        for k, v in attrs:
            if k.lower() != "content":
                continue
            target = _extract_meta_refresh_target(v or "")
            if target and not _is_fragment_or_empty(target):
                self.findings.append(f"<meta refresh>: non-inlined redirect ({target})")

    def handle_starttag(self, tag: str, attrs: list[tuple[str, str | None]]) -> None:
        lower_tag = tag.lower()
        if lower_tag == "style":
            self._in_style = True
            self._style_chunks = []
        asset_attrs = _ASSET_ATTRS.get(lower_tag, ())
        self._audit_navigation_tag(lower_tag, attrs)
        for raw_key, raw_val in attrs:
            key = raw_key.lower()
            value = raw_val or ""
            if key == "style" and value:
                _audit_css_text(value, f"<{lower_tag} style>", self.findings)
            if lower_tag == "iframe" and key == "srcdoc" and value.strip():
                if self._depth >= _MAX_SRCDOC_DEPTH:
                    self.findings.append("<iframe srcdoc>: exceeds max nesting depth")
                else:
                    nested = _OfflineAuditParser(depth=self._depth + 1)
                    nested.feed(value)
                    nested.close()
                    self.findings.extend(f"<iframe srcdoc>: {item}" for item in nested.findings)
            if key in asset_attrs and (raw := value.strip()):
                for url in _asset_candidates(key, raw):
                    if not _is_allowed_asset_url(lower_tag, key, url, attrs):
                        self.findings.append(f"<{lower_tag} {key}>: non-inlined asset ({url})")

    def handle_data(self, data: str) -> None:
        if self._in_style:
            self._style_chunks.append(data)

    def _flush_style(self) -> None:
        raw_css = "".join(self._style_chunks)
        _audit_css_text(raw_css, "<style>", self.findings)
        # Foreign-content <style> (inside <svg>/<math>) decodes HTML character references in browsers.
        decoded_css = html.unescape(raw_css)
        if decoded_css != raw_css:
            _audit_css_text(decoded_css, "<style>", self.findings)
        self._in_style = False
        self._style_chunks = []

    def handle_endtag(self, tag: str) -> None:
        if tag.lower() == "style" and self._in_style:
            self._flush_style()

    def close(self) -> None:
        super().close()
        if self._in_style:
            self._flush_style()


def audit_html(html_text: str, *, max_bytes: int | None = DEFAULT_MAX_BYTES) -> list[str]:
    """Return offline self-containment and document hygiene violations for an HTML document."""
    findings: list[str] = []
    parser = _OfflineAuditParser()
    parser.feed(html_text)
    parser.close()
    if parser.doctype_count == 0:
        findings.append("document: missing <!doctype html> declaration")
    elif parser.doctype_count > 1:
        findings.append(f"document: found {parser.doctype_count} <!doctype html> declarations (expected 1)")
    findings.extend(parser.findings)
    byte_size = len(html_text.encode("utf-8"))
    if max_bytes is not None and byte_size > max_bytes:
        findings.append(f"document: size {byte_size:,} bytes exceeds --max-bytes {max_bytes:,}")
    return findings


def _copy_css_string(text: str, start: int, out: list[str]) -> int:
    """Copy a quoted CSS string, stopping at closing quote or unescaped newline (CSS §4.3.4)."""
    quote = text[start]
    out.append(quote)
    idx, n = start + 1, len(text)
    while idx < n:
        cur = text[idx]
        out.append(cur)
        if cur == "\\" and idx + 1 < n:
            idx += 1
            out.append(text[idx])
        elif cur in (quote, "\n"):
            return idx + 1
        idx += 1
    return idx


def _is_css_ident_start(text: str, idx: int) -> bool:
    ch = text[idx]
    if ch.isalpha() or ch in ("_", "-") or ord(ch) >= 0x80:
        return True
    return ch == "\\" and idx + 1 < len(text) and text[idx + 1] != "\n"


def _read_css_ident_lower(text: str, start: int) -> tuple[str, int]:
    """Read a CSS identifier token decoding hex and literal escapes (CSS §4.3.7)."""
    n = len(text)
    idx = start
    decoded: list[str] = []
    while idx < n:
        ch = text[idx]
        if ch == "\\" and idx + 1 < n and text[idx + 1] != "\n":
            idx += 1
            hex_start = idx
            while idx < n and idx - hex_start < 6 and text[idx] in "0123456789abcdefABCDEF":
                idx += 1
            if idx > hex_start:
                cp = int(text[hex_start:idx], 16)
                decoded.append(chr(cp) if 1 <= cp <= 0x10FFFF and not (0xD800 <= cp <= 0xDFFF) else "\ufffd")
                if idx < n and text[idx] in " \t\n":
                    idx += 1
            else:
                decoded.append(text[idx])
                idx += 1
            continue
        if ch.isalnum() or ch in ("_", "-") or ord(ch) >= 0x80:
            decoded.append(ch)
            idx += 1
            continue
        break
    return "".join(decoded).lower(), idx


def _consume_css_number(text: str, start: int) -> int:
    """Consume a CSS numeric token including optional decimal, exponent, and dimension identifier."""
    n = len(text)
    idx = start
    while idx < n and text[idx].isdigit():
        idx += 1
    if idx + 1 < n and text[idx] == "." and text[idx + 1].isdigit():
        idx += 1
        while idx < n and text[idx].isdigit():
            idx += 1
    if idx < n and text[idx] in ("e", "E"):
        exp = idx + 1
        if exp < n and text[exp] in ("+", "-"):
            exp += 1
        if exp < n and text[exp].isdigit():
            idx = exp
            while idx < n and text[idx].isdigit():
                idx += 1
    if idx < n and _is_css_ident_start(text, idx):
        _, idx = _read_css_ident_lower(text, idx)
    return idx


def _copy_unquoted_url(text: str, start: int, prefix_end: int, out: list[str]) -> int:
    """Copy `url(...)` verbatim when unquoted so `/*` inside URL tokens cannot open comments (CSS §4.3.6)."""
    n = len(text)
    out.append(text[start:prefix_end])
    idx = prefix_end
    while idx < n and text[idx] in " \t\n":
        out.append(text[idx])
        idx += 1
    if idx >= n or text[idx] in ("'", '"'):
        return idx
    while idx < n:
        cur = text[idx]
        out.append(cur)
        if cur == "\\" and idx + 1 < n:
            idx += 1
            out.append(text[idx])
        elif cur == ")":
            return idx + 1
        idx += 1
    return idx


def strip_css_comments(css_text: str) -> str:
    """Remove CSS block comments per CSS Syntax Level 3 preprocessing, string, escape, and url() rules."""
    text = css_text.replace("\r\n", "\n").replace("\r", "\n").replace("\f", "\n")
    out: list[str] = []
    idx, n = 0, len(text)
    while idx < n:
        ch = text[idx]
        if ch in ("'", '"'):
            idx = _copy_css_string(text, idx, out)
            continue
        if ch.isdigit() or (ch == "." and idx + 1 < n and text[idx + 1].isdigit()):
            end = _consume_css_number(text, idx)
            out.append(text[idx:end])
            idx = end
            continue
        if _is_css_ident_start(text, idx):
            ident, end = _read_css_ident_lower(text, idx)
            if ident == "url" and end < n and text[end] == "(":
                idx = _copy_unquoted_url(text, idx, end + 1, out)
            else:
                out.append(text[idx:end])
                idx = end
            continue
        if ch == "\\" and idx + 1 < n:
            out.append(text[idx : idx + 2])
            idx += 2
            continue
        if ch == "/" and idx + 1 < n and text[idx + 1] == "*":
            end = text.find("*/", idx + 2)
            out.append(" ")
            idx = n if end == -1 else end + 2
            continue
        out.append(ch)
        idx += 1
    return "".join(out)


def discover_fmind_theme_files() -> tuple[Path | None, Path | None]:
    """Locate optional local Tailwind and daisyUI Fmind theme CSS files under ~/.agents/themes."""
    base = Path.home() / ".agents" / "themes"
    tw = base / "tailwind" / "fmind.css"
    daisy = base / "daisyui" / "fmind.css"
    return (tw if tw.is_file() else None, daisy if daisy.is_file() else None)
