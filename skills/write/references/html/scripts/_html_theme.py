"""Theme CSS definitions, favicons, and offline HTML audit helpers for build_html.py."""

from __future__ import annotations

import re
from html.parser import HTMLParser
from pathlib import Path

DEFAULT_MAX_BYTES = 5_000_000

_ASSET_ATTRS: dict[str, tuple[str, ...]] = {
    "audio": ("src",),
    "base": ("href",),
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
    "script": ("src",),
    "source": ("src", "srcset"),
    "track": ("src",),
    "use": ("href", "xlink:href"),
    "video": ("src", "poster"),
}
_DOCTYPE_DECL_RE = re.compile(r"^doctype\s+html(?:\s|$)", re.IGNORECASE)
_CSS_COMMENT_RE = re.compile(r"/\*.*?\*/", re.DOTALL)
_CSS_URL_START_RE = re.compile(r"\burl\(", re.IGNORECASE)
_CSS_IMAGE_SET_START_RE = re.compile(r"(?:-webkit-)?image-set\(", re.IGNORECASE)
_META_REFRESH_TIMEOUT_RE = re.compile(r"^\d+(?:\.\d*)?")
_META_REFRESH_URL_PREFIX_RE = re.compile(r"^url\s*=\s*", re.IGNORECASE)
_CSS_IMPORT_RE = re.compile(r"@import\s+(?:url\(\s*)?['\"]?([^'\"\s);]+)", re.IGNORECASE)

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

# Fallback tokens used only when ~/.agents/themes/{tailwind,daisyui}/fmind.css is absent.
FALLBACK_FMIND_TAILWIND = """@theme {
  --color-canvas: #ffffff;
  --color-panel: #f1f3f4;
  --color-border: #9aa0a6;
  --color-muted: #595d62;
  --color-foreground: #202124;
  --color-primary: #174ea6;
  --color-focus: #4285f4;
  --color-selection: #d2e3fc;
  --color-error: #a50e0e;
  --color-error-accent: #ea4335;
  --color-error-surface: #fad2cf;
  --color-warning: #934900;
  --color-warning-accent: #e37400;
  --color-highlight: #fbbc04;
  --color-warning-surface: #feefc3;
  --color-success: #0d652d;
  --color-success-accent: #34a853;
  --color-success-surface: #ceead6;
  --color-type: #681da8;
  --color-information: #00636d;
  --font-display: "Google Sans";
  --font-body-md: "Google Sans";
  --font-code-md: "Google Sans Code";
}
"""

FALLBACK_FMIND_DAISY = """@plugin "daisyui/theme" {
  name: "fmind";
  default: true;
  prefersdark: false;
  color-scheme: light;
  --color-base-100: #ffffff;
  --color-base-200: #f1f3f4;
  --color-base-300: #9aa0a6;
  --color-base-content: #202124;
  --color-primary: #174ea6;
  --color-primary-content: #ffffff;
  --color-secondary: #681da8;
  --color-secondary-content: #ffffff;
  --color-accent: #174ea6;
  --color-accent-content: #ffffff;
  --color-neutral: #202124;
  --color-neutral-content: #ffffff;
  --color-info: #00636d;
  --color-info-content: #ffffff;
  --color-success: #0d652d;
  --color-success-content: #ffffff;
  --color-warning: #934900;
  --color-warning-content: #ffffff;
  --color-error: #a50e0e;
  --color-error-content: #ffffff;
  --radius-selector: 1rem;
  --radius-field: 0.5rem;
  --radius-box: 1rem;
  --size-selector: 0.25rem;
  --size-field: 0.25rem;
  --border: 1px;
  --depth: 0;
  --noise: 0;
}
"""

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


def _is_inline_asset_url(value: str) -> bool:
    cleaned = value.strip()
    return not cleaned or cleaned.lower().startswith(("data:", "#"))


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


def _audit_css_text(css_text: str, location: str, findings: list[str]) -> None:
    cleaned = _CSS_COMMENT_RE.sub(" ", css_text)
    for match in _CSS_IMPORT_RE.finditer(cleaned):
        target = match.group(1).strip()
        if target and not _is_inline_asset_url(target):
            findings.append(f"{location}: disallowed CSS @import ({target})")
    findings.extend(
        f"{location}: disallowed CSS url() asset ({target})"
        for target in _iter_css_url_targets(cleaned)
        if target and not _is_inline_asset_url(target)
    )
    findings.extend(
        f"{location}: disallowed CSS image-set() asset ({target.strip()})"
        for raw_body in _iter_image_set_bodies(cleaned)
        for target in _iter_image_set_string_urls(raw_body)
        if target.strip() and not _is_inline_asset_url(target)
    )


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
    def __init__(self) -> None:
        super().__init__(convert_charrefs=True)
        self.findings: list[str] = []
        self.doctype_count = 0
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
            if target and not _is_inline_asset_url(target):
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
            if key in asset_attrs and (raw := value.strip()):
                candidates = _split_srcset_urls(raw) if key in {"srcset", "imagesrcset"} else [raw]
                for url in candidates:
                    if not _is_inline_asset_url(url):
                        self.findings.append(f"<{lower_tag} {key}>: non-inlined asset ({url})")

    def handle_data(self, data: str) -> None:
        if self._in_style:
            self._style_chunks.append(data)

    def handle_endtag(self, tag: str) -> None:
        if tag.lower() == "style" and self._in_style:
            _audit_css_text("".join(self._style_chunks), "<style>", self.findings)
            self._in_style = False
            self._style_chunks = []

    def close(self) -> None:
        super().close()
        if self._in_style:
            _audit_css_text("".join(self._style_chunks), "<style>", self.findings)
            self._in_style = False
            self._style_chunks = []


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


def discover_fmind_theme_files() -> tuple[Path | None, Path | None]:
    """Locate optional local Tailwind and daisyUI Fmind theme CSS files under ~/.agents/themes."""
    base = Path.home() / ".agents" / "themes"
    tw = base / "tailwind" / "fmind.css"
    daisy = base / "daisyui" / "fmind.css"
    return (tw if tw.is_file() else None, daisy if daisy.is_file() else None)
