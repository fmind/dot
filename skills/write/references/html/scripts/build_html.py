#!/usr/bin/env python3
"""Bundle and validate self-contained offline HTML deliverables with standalone Tailwind and daisyUI 5."""

from __future__ import annotations

import argparse
import hashlib
import html
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
import urllib.request
from html.parser import HTMLParser
from pathlib import Path
from typing import Any

sys.dont_write_bytecode = True

TAILWIND_VERSION = "4.3.5"
DAISYUI_VERSION = "5.8.3"
DEFAULT_MAX_BYTES = 5_000_000
DAISYUI_ASSETS: dict[str, tuple[str, str]] = {
    "daisyui.mjs": (
        f"https://github.com/saadeghi/daisyui/releases/download/v{DAISYUI_VERSION}/daisyui.mjs",
        "b1e758e7a719ca213ec51b2ebcc58678dd5b79a845b2853cb8a7426b53680762",
    ),
    "daisyui-theme.mjs": (
        f"https://github.com/saadeghi/daisyui/releases/download/v{DAISYUI_VERSION}/daisyui-theme.mjs",
        "e3dc6a029c5e98dadb1eb108aa7559dfc6dbe35b0334677093ce044f93e3197c",
    ),
}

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
_CLOSE_SCRIPT_RE = re.compile(r"</(script)", re.IGNORECASE)
_CLOSE_STYLE_RE = re.compile(r"</(style)", re.IGNORECASE)
_DOCTYPE_DECL_RE = re.compile(r"^doctype\s+html(?:\s|$)", re.IGNORECASE)
_CSS_URL_RE = re.compile(r"url\(\s*(?:'([^']*)'|\"([^\"]*)\"|([^)\s\"']+))\s*\)", re.IGNORECASE)
_CSS_IMPORT_RE = re.compile(r"@import\s+(?:url\(\s*)?['\"]?([^'\"\s);]+)", re.IGNORECASE)
_DAISY_THEME_PLUGIN_RE = re.compile(r'@plugin\s+["\']daisyui/theme["\']')
_THEME_NAME_RE = re.compile(r'\bname\s*:\s*["\']([A-Za-z0-9_-]+)["\']')

_FMIND_FAVICON = (
    "data:image/svg+xml,"
    "%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 32 32'%3E"
    "%3Crect width='32' height='32' rx='8' fill='%23174ea6'/%3E"
    "%3Ctext x='16' y='21' text-anchor='middle' fill='%23ffffff' "
    "font-family='sans-serif' font-size='15' font-weight='700'%3EF%3C/text%3E"
    "%3C/svg%3E"
)
_NEUTRAL_FAVICON = (
    "data:image/svg+xml,"
    "%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 32 32'%3E"
    "%3Crect width='32' height='32' rx='8' fill='%231f2937'/%3E"
    "%3Ccircle cx='16' cy='16' r='5' fill='%23ffffff'/%3E"
    "%3C/svg%3E"
)

_FALLBACK_FMIND_TAILWIND = """@theme {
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
  --text-display: 48px;
  --text-headline-lg: 36px;
  --text-headline-md: 24px;
  --text-headline-sm: 20px;
  --text-body-lg: 18px;
  --text-body-md: 16px;
  --text-body-sm: 14px;
  --text-label-md: 12px;
  --text-code-md: 14px;
  --leading-display: 1.25;
  --leading-headline-lg: 1.25;
  --leading-headline-md: 1.375;
  --leading-headline-sm: 1.375;
  --leading-body-lg: 1.625;
  --leading-body-md: 1.625;
  --leading-body-sm: 1.5;
  --leading-label-md: 1.5;
  --leading-code-md: 1.6;
  --font-weight-display: 700;
  --font-weight-headline-lg: 700;
  --font-weight-headline-md: 600;
  --font-weight-headline-sm: 600;
  --font-weight-body-lg: 400;
  --font-weight-body-md: 400;
  --font-weight-body-sm: 400;
  --font-weight-label-md: 600;
  --font-weight-code-md: 400;
  --radius-md: 8px;
  --radius-lg: 12px;
  --radius-xl: 16px;
  --radius-full: 9999px;
  --spacing-unit: 4px;
  --spacing-xs: 4px;
  --spacing-sm: 8px;
  --spacing-md: 16px;
  --spacing-lg: 24px;
  --spacing-xl: 32px;
  --spacing-reading-width: 768px;
  --spacing-page-width: 1152px;
}
"""

_FALLBACK_FMIND_DAISY = """@plugin "daisyui/theme" {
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

_NEUTRAL_THEME = """@theme {
  --color-canvas: #ffffff;
  --color-panel: #f3f4f6;
  --color-border: #9ca3af;
  --color-muted: #4b5563;
  --color-foreground: #111827;
  --color-primary: #1f2937;
  --color-focus: #374151;
  --color-selection: #e5e7eb;
  --color-error: #991b1b;
  --color-error-accent: #dc2626;
  --color-error-surface: #fee2e2;
  --color-warning: #92400e;
  --color-warning-accent: #d97706;
  --color-highlight: #fbbf24;
  --color-warning-surface: #fef3c7;
  --color-success: #166534;
  --color-success-accent: #16a34a;
  --color-success-surface: #dcfce7;
  --color-type: #4b5563;
  --color-information: #155e75;
  --text-display: 48px;
  --text-headline-lg: 36px;
  --text-headline-md: 24px;
  --text-headline-sm: 20px;
  --text-body-lg: 18px;
  --text-body-md: 16px;
  --text-body-sm: 14px;
  --text-label-md: 12px;
  --text-code-md: 14px;
  --leading-display: 1.25;
  --leading-headline-lg: 1.25;
  --leading-headline-md: 1.375;
  --leading-headline-sm: 1.375;
  --leading-body-lg: 1.625;
  --leading-body-md: 1.625;
  --leading-body-sm: 1.5;
  --leading-label-md: 1.5;
  --leading-code-md: 1.6;
  --font-weight-display: 700;
  --font-weight-headline-lg: 700;
  --font-weight-headline-md: 600;
  --font-weight-headline-sm: 600;
  --font-weight-body-lg: 400;
  --font-weight-body-md: 400;
  --font-weight-body-sm: 400;
  --font-weight-label-md: 600;
  --font-weight-code-md: 400;
  --radius-md: 8px;
  --radius-lg: 12px;
  --radius-xl: 16px;
  --radius-full: 9999px;
  --spacing-unit: 4px;
  --spacing-xs: 4px;
  --spacing-sm: 8px;
  --spacing-md: 16px;
  --spacing-lg: 24px;
  --spacing-xl: 32px;
  --spacing-reading-width: 768px;
  --spacing-page-width: 1152px;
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

_BASE_RULES_FMIND = """
body {
  font-family: "Google Sans", system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
}
code, pre, .font-mono {
  font-family: "Google Sans Code", ui-monospace, SFMono-Regular, Menlo, monospace;
}
"""

_BASE_RULES_NEUTRAL = """
body {
  font-family: system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
}
code, pre, .font-mono {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
}
"""

_COMMON_CSS_RULES = """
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
    if not cleaned:
        return True
    low = cleaned.lower()
    return low.startswith(("data:", "#"))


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


def _sha256_file(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as handle:
        for chunk in iter(lambda: handle.read(65536), b""):
            digest.update(chunk)
    return digest.hexdigest()


def _write_atomic(dest: Path, data: bytes, *, mode: int = 0o600) -> None:
    dest.parent.mkdir(parents=True, exist_ok=True)
    fd, tmp_name = tempfile.mkstemp(prefix=f".{dest.name}.", suffix=".tmp", dir=str(dest.parent))
    tmp_path = Path(tmp_name)
    try:
        with os.fdopen(fd, "wb") as handle:
            os.fchmod(handle.fileno(), mode)
            handle.write(data)
        tmp_path.replace(dest)
    except BaseException:
        tmp_path.unlink(missing_ok=True)
        raise


def _download_verified(url: str, expected_sha256: str, dest: Path) -> None:
    if not url.startswith("https://"):
        raise ValueError(f"Refusing non-HTTPS plugin URL: {url}")
    req = urllib.request.Request(url, headers={"User-Agent": "fmind-write-html/1.0"})  # noqa: S310 - HTTPS enforced above
    with urllib.request.urlopen(req, timeout=30) as response:  # noqa: S310 - HTTPS enforced above
        payload = response.read()
    actual = hashlib.sha256(payload).hexdigest()
    if actual != expected_sha256:
        raise RuntimeError(f"SHA-256 mismatch for {dest.name}: expected {expected_sha256}, got {actual}")
    _write_atomic(dest, payload, mode=0o600)


def ensure_daisyui_plugins(
    plugin_dir: Path | None = None,
    *,
    cache_dir: Path | None = None,
    allow_download: bool = True,
) -> Path:
    """Resolve standalone daisyUI 5 .mjs plugin files, verifying SHA-256 on cached downloads."""
    if plugin_dir is not None:
        resolved = plugin_dir.resolve()
        for name in DAISYUI_ASSETS:
            candidate = resolved / name
            if candidate.is_symlink() or not candidate.is_file() or candidate.stat().st_size == 0:
                raise ValueError(f"Missing or invalid daisyUI plugin in {resolved}: {name}")
        return resolved

    target_dir = (cache_dir or (Path.home() / ".cache" / "fmind-html" / f"daisyui-{DAISYUI_VERSION}")).resolve()
    target_dir.mkdir(parents=True, exist_ok=True)
    target_dir.chmod(0o700)

    for name, (url, expected_hash) in DAISYUI_ASSETS.items():
        dest = target_dir / name
        if dest.is_symlink():
            raise ValueError(f"Refusing symlinked daisyUI cache file: {dest}")
        if dest.is_file() and _sha256_file(dest) == expected_hash:
            continue
        if not allow_download:
            raise RuntimeError(f"Missing verified daisyUI plugin {dest} (downloads disabled).")
        _download_verified(url, expected_hash, dest)
    return target_dir


def _discover_fmind_theme_files() -> tuple[Path | None, Path | None]:
    base = Path.home() / ".agents" / "themes"
    tw = base / "tailwind" / "fmind.css"
    daisy = base / "daisyui" / "fmind.css"
    return (tw if tw.is_file() else None, daisy if daisy.is_file() else None)


def resolve_theme(theme: str, daisy_theme_mjs: Path) -> tuple[str, str, str, str]:
    """Return (data_theme, css_block, base_font_rules, favicon_uri) for fmind, neutral, or custom CSS."""
    plugin_ref = f'@plugin "{daisy_theme_mjs.as_posix()}"'
    if theme == "fmind":
        tw_path, daisy_path = _discover_fmind_theme_files()
        tw_css = tw_path.read_text(encoding="utf-8") if tw_path else _FALLBACK_FMIND_TAILWIND
        daisy_css = daisy_path.read_text(encoding="utf-8") if daisy_path else _FALLBACK_FMIND_DAISY
        rewritten = _DAISY_THEME_PLUGIN_RE.sub(plugin_ref, daisy_css)
        return "fmind", f"{tw_css}\n{rewritten}", _BASE_RULES_FMIND, _FMIND_FAVICON
    if theme == "neutral":
        rewritten = _DAISY_THEME_PLUGIN_RE.sub(plugin_ref, _NEUTRAL_THEME)
        return "neutral", rewritten, _BASE_RULES_NEUTRAL, _NEUTRAL_FAVICON

    custom_path = Path(theme)
    if custom_path.is_symlink() or not custom_path.is_file():
        raise ValueError(f"--theme must be 'fmind', 'neutral', or an existing non-symlink CSS file: {theme}")
    raw = custom_path.read_text(encoding="utf-8")
    rewritten = _DAISY_THEME_PLUGIN_RE.sub(plugin_ref, raw)
    match = _THEME_NAME_RE.search(raw)
    return (match.group(1) if match else "custom"), rewritten, _BASE_RULES_NEUTRAL, _NEUTRAL_FAVICON


def run_tailwindcss(args: list[str]) -> subprocess.CompletedProcess[str]:
    """Invoke standalone tailwindcss directly from PATH (fail closed; never bypass global mise locks)."""
    tw_bin = shutil.which("tailwindcss")
    if tw_bin is None:
        raise RuntimeError(
            f"`tailwindcss` not found on PATH; pin github:tailwindlabs/tailwindcss@{TAILWIND_VERSION} in project mise.toml."
        )
    return subprocess.run(
        [tw_bin, *args], stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=120, check=False
    )


def compile_css(
    scan_paths: list[Path],
    *,
    theme: str,
    daisyui_dir: Path,
    extra_css: str = "",
) -> tuple[str, str, str]:
    """Compile minimal Tailwind + daisyUI 5 CSS and return (data_theme, minified_css, favicon_uri)."""
    daisy_mjs = daisyui_dir / "daisyui.mjs"
    daisy_theme_mjs = daisyui_dir / "daisyui-theme.mjs"
    theme_name, theme_css, font_rules, favicon = resolve_theme(theme, daisy_theme_mjs)

    with tempfile.TemporaryDirectory(prefix="fmind-html-css-") as tmp:
        tmp_dir = Path(tmp)
        input_css = tmp_dir / "input.css"
        output_css = tmp_dir / "output.css"
        sources = "\n".join(f'@source "{p.resolve().as_posix()}";' for p in scan_paths)
        input_css.write_text(
            "\n".join(
                [
                    '@import "tailwindcss" source(none);',
                    sources,
                    f'@plugin "{daisy_mjs.as_posix()}" {{',
                    "  themes: false;",
                    "}",
                    theme_css,
                    font_rules,
                    _COMMON_CSS_RULES,
                    extra_css,
                ]
            ),
            encoding="utf-8",
        )
        proc = run_tailwindcss(["-i", str(input_css), "-o", str(output_css), "--minify"])
        if proc.returncode != 0 or not output_css.is_file():
            detail = " ".join((proc.stderr or proc.stdout).split())[-400:]
            raise RuntimeError(f"Tailwind compilation failed: {detail}")
        return theme_name, output_css.read_text(encoding="utf-8"), favicon


def _validate_input_file(path: Path, label: str) -> Path:
    if path.is_symlink() or not path.is_file():
        raise ValueError(f"{label} must be an existing non-symlink file: {path}")
    return path.resolve()


def _validate_output_path(raw: Path, *, forbidden_inputs: set[Path]) -> Path:
    candidate = raw if raw.is_absolute() else (Path.cwd() / raw)
    if candidate.is_symlink() or candidate.parent.is_symlink():
        raise ValueError(f"Refusing symlinked output path: {raw}")
    resolved = candidate.parent.resolve() / candidate.name
    if resolved in forbidden_inputs:
        raise ValueError(f"Output path must differ from input files: {raw}")
    return resolved


def _escape_inline_script(script_text: str) -> str:
    return _CLOSE_SCRIPT_RE.sub(r"<\\/\1", script_text)


def _escape_inline_style(css_text: str) -> str:
    return _CLOSE_STYLE_RE.sub(r"<\\/\1", css_text)


def build_document(
    body_html: str,
    *,
    title: str,
    lang: str,
    data_theme: str,
    css_text: str,
    favicon_uri: str,
    head_html: str = "",
    script_text: str = "",
) -> str:
    """Assemble one complete self-contained HTML5 document."""
    safe_title = html.escape(title, quote=True)
    safe_lang = html.escape(lang, quote=True)
    safe_theme = html.escape(data_theme, quote=True)
    parts = [
        "<!doctype html>",
        f'<html lang="{safe_lang}" data-theme="{safe_theme}">',
        "<head>",
        '  <meta charset="utf-8">',
        '  <meta name="viewport" content="width=device-width, initial-scale=1">',
        '  <meta name="color-scheme" content="light">',
        f"  <title>{safe_title}</title>",
        f'  <link rel="icon" href="{favicon_uri}">',
        f"  <style>{_escape_inline_style(css_text)}</style>",
    ]
    if head_html.strip():
        parts.append(head_html.strip())
    parts.extend(["</head>", "<body>", body_html.strip()])
    if script_text.strip():
        parts.append(f"<script>{_escape_inline_script(script_text)}</script>")
    parts.extend(["</body>", "</html>", ""])
    return "\n".join(parts)


def _cmd_bundle(args: argparse.Namespace) -> dict[str, Any]:
    body_path = _validate_input_file(args.body, "Body HTML file")
    scan_paths = [body_path, *(_validate_input_file(p, "--scan file") for p in (args.scan or []))]
    head_path = _validate_input_file(args.head_file, "--head-file") if args.head_file else None
    script_path = _validate_input_file(args.script_file, "--script-file") if args.script_file else None
    extra_css_path = _validate_input_file(args.extra_css, "--extra-css") if args.extra_css else None
    forbidden = {body_path, *scan_paths, *(p for p in (head_path, script_path, extra_css_path) if p)}
    out_path = _validate_output_path(args.output, forbidden_inputs=forbidden)

    daisyui_dir = ensure_daisyui_plugins(
        args.daisyui_dir, cache_dir=args.cache_dir, allow_download=not args.offline_plugins
    )
    extra_css = extra_css_path.read_text(encoding="utf-8") if extra_css_path else ""
    theme_name, compiled_css, favicon = compile_css(
        scan_paths, theme=args.theme, daisyui_dir=daisyui_dir, extra_css=extra_css
    )

    doc = build_document(
        body_path.read_text(encoding="utf-8"),
        title=args.title,
        lang=args.lang,
        data_theme=theme_name,
        css_text=compiled_css,
        favicon_uri=favicon,
        head_html=head_path.read_text(encoding="utf-8") if head_path else "",
        script_text=script_path.read_text(encoding="utf-8") if script_path else "",
    )
    max_bytes = None if args.max_bytes <= 0 else args.max_bytes
    findings = audit_html(doc, max_bytes=max_bytes)
    if findings:
        raise RuntimeError("Offline self-containment gate failed: " + "; ".join(findings))

    encoded = doc.encode("utf-8")
    _write_atomic(out_path, encoded, mode=0o600)
    return {
        "ok": True,
        "output": str(out_path),
        "theme": theme_name,
        "bytes": len(encoded),
        "css_bytes": len(compiled_css.encode("utf-8")),
        "findings": [],
    }


def _cmd_check(args: argparse.Namespace) -> dict[str, Any]:
    html_path = _validate_input_file(args.source, "HTML file")
    content = html_path.read_text(encoding="utf-8")
    max_bytes = None if args.max_bytes <= 0 else args.max_bytes
    findings = audit_html(content, max_bytes=max_bytes)
    payload: dict[str, Any] = {
        "ok": not findings,
        "source": str(html_path),
        "bytes": len(content.encode("utf-8")),
        "findings": findings,
    }
    return payload


def _emit(payload: dict[str, Any], *, json_output: bool) -> None:
    if json_output:
        sys.stdout.write(json.dumps(payload, indent=2) + "\n")
    else:
        for key, value in payload.items():
            sys.stdout.write(f"{key}: {value}\n")


def _build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    if sys.version_info >= (3, 14):
        parser.suggest_on_error = True
    sub = parser.add_subparsers(dest="command", required=True)

    p_bundle = sub.add_parser(
        "bundle", help="Compile Tailwind + daisyUI 5 CSS and build one offline HTML file.", allow_abbrev=False
    )
    if sys.version_info >= (3, 14):
        p_bundle.suggest_on_error = True
    p_bundle.add_argument("body", type=Path, help="Input HTML body fragment file.")
    p_bundle.add_argument("-o", "--output", type=Path, required=True, help="Output self-contained .html path.")
    p_bundle.add_argument("--title", default="Interactive Brief", help="HTML document <title>.")
    p_bundle.add_argument("--lang", default="en", help="HTML document lang attribute.")
    p_bundle.add_argument("--theme", default="fmind", help="'fmind', 'neutral', or path to a custom theme CSS file.")
    p_bundle.add_argument(
        "--scan", type=Path, action="append", help="Extra source file(s) for Tailwind class scanning."
    )
    p_bundle.add_argument("--head-file", type=Path, help="Optional HTML snippet injected in <head> (e.g. Vega bundle).")
    p_bundle.add_argument("--script-file", type=Path, help="Optional inline JS file appended before </body>.")
    p_bundle.add_argument("--extra-css", type=Path, help="Optional extra CSS appended after theme rules.")
    p_bundle.add_argument(
        "--daisyui-dir", type=Path, help="Existing directory holding daisyui.mjs and daisyui-theme.mjs."
    )
    p_bundle.add_argument("--cache-dir", type=Path, help="Override cache directory for verified daisyUI plugins.")
    p_bundle.add_argument(
        "--offline-plugins", action="store_true", help="Fail instead of downloading missing daisyUI plugins."
    )
    p_bundle.add_argument(
        "--max-bytes", type=int, default=DEFAULT_MAX_BYTES, help="Max output size in bytes (0 disables)."
    )
    p_bundle.add_argument("--json", dest="json_output", action="store_true", help="Emit JSON output.")

    p_check = sub.add_parser(
        "check", help="Validate an existing .html file for strict offline self-containment.", allow_abbrev=False
    )
    if sys.version_info >= (3, 14):
        p_check.suggest_on_error = True
    p_check.add_argument("source", type=Path, help="Standalone .html file to check.")
    p_check.add_argument(
        "--max-bytes", type=int, default=DEFAULT_MAX_BYTES, help="Max file size in bytes (0 disables)."
    )
    p_check.add_argument("--json", dest="json_output", action="store_true", help="Emit JSON output.")
    return parser


def main(argv: list[str] | None = None) -> int:
    parser = _build_parser()
    args = parser.parse_args(argv)
    try:
        payload = _cmd_bundle(args) if args.command == "bundle" else _cmd_check(args)
    except (OSError, RuntimeError, ValueError, subprocess.SubprocessError) as exc:
        if args.json_output:
            _emit({"ok": False, "error": str(exc)}, json_output=True)
        sys.stderr.write(f"Error: {exc}\n")
        return 1

    _emit(payload, json_output=args.json_output)
    if not payload.get("ok", False):
        sys.stderr.write("Error: " + "; ".join(payload.get("findings", [])) + "\n")
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
