"""Theme CSS definitions, favicons, and offline HTML audit helpers for build_html.py."""

from __future__ import annotations

import re
from html.parser import HTMLParser
from pathlib import Path

DEFAULT_MAX_BYTES = 5_000_000

_ASSET_ATTRS: dict[str, tuple[str, ...]] = {
    "audio": ("src",),
    "base": ("href",),
    "embed": ("src",),
    "iframe": ("src",),
    "image": ("href", "xlink:href"),
    "img": ("src", "srcset"),
    "link": ("href",),
    "object": ("data",),
    "script": ("src",),
    "source": ("src", "srcset"),
    "track": ("src",),
    "use": ("href", "xlink:href"),
    "video": ("src", "poster"),
}
_DOCTYPE_DECL_RE = re.compile(r"^doctype\s+html(?:\s|$)", re.IGNORECASE)
_CSS_URL_RE = re.compile(r"url\(\s*(?:'([^']*)'|\"([^\"]*)\"|([^)\s\"']+))\s*\)", re.IGNORECASE)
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

# Lean fallback tokens used only when ~/.agents/themes/{tailwind,daisyui}/fmind.css is absent.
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
  --color-warning: #934900;
  --color-success: #0d652d;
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


def _audit_css_text(css_text: str, location: str, findings: list[str]) -> None:
    for match in _CSS_IMPORT_RE.finditer(css_text):
        target = match.group(1).strip()
        if target and not _is_inline_asset_url(target):
            findings.append(f"{location}: disallowed CSS @import ({target})")
    for match in _CSS_URL_RE.finditer(css_text):
        target = next((g for g in match.groups() if g is not None), "").strip()
        if target and not _is_inline_asset_url(target):
            findings.append(f"{location}: disallowed CSS url() asset ({target})")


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
        if trailing_comma:
            token = token.rstrip(",")
        if token:
            if not token.lower().startswith("data:") and "," in token:
                urls.extend(part for part in token.split(",") if part)
            else:
                urls.append(token)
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

    def handle_starttag(self, tag: str, attrs: list[tuple[str, str | None]]) -> None:
        lower_tag = tag.lower()
        if lower_tag == "style":
            self._in_style = True
            self._style_chunks = []
        asset_attrs = _ASSET_ATTRS.get(lower_tag, ())
        for raw_key, raw_val in attrs:
            key = raw_key.lower()
            value = raw_val or ""
            if key == "style" and value:
                _audit_css_text(value, f"<{lower_tag} style>", self.findings)
            if key in asset_attrs:
                raw = value.strip()
                if not raw:
                    continue
                candidates = _split_srcset_urls(raw) if key == "srcset" else [raw]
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
    base = Path.home() / ".agents" / "themes"
    tw = base / "tailwind" / "fmind.css"
    daisy = base / "daisyui" / "fmind.css"
    return (tw if tw.is_file() else None, daisy if daisy.is_file() else None)
