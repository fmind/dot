"""HTML validation, plain-text conversion, and quoted-reply sanitization helpers for draft_email.py."""

from __future__ import annotations

import html
import re
from html.parser import HTMLParser

HTML_TAG_RE = re.compile(
    r"<\s*(?:p|div|br|hr|mark|ul|ol|li|table|thead|tbody|tr|td|th|blockquote|strong|b|em|i|u|a|code|pre|span|h[1-6])\b",
    re.IGNORECASE,
)
CODE_BLOCK_RE = re.compile(r"<(pre|code)\b[^>]*>.*?</\1>", re.IGNORECASE | re.DOTALL)
BODY_INNER_RE = re.compile(r"<body\b[^>]*>(.*)</body>", re.IGNORECASE | re.DOTALL)
DIV_TOKEN_RE = re.compile(r"<(/?)div\b[^>]*>", re.IGNORECASE)
OPEN_DIR_LTR_RE = re.compile(r"\A<div\s+dir=[\"']ltr[\"']\s*>", re.IGNORECASE)

_SAFE_QUOTE_TAGS = frozenset(
    {
        "a",
        "b",
        "blockquote",
        "br",
        "code",
        "div",
        "em",
        "h1",
        "h2",
        "h3",
        "h4",
        "h5",
        "h6",
        "hr",
        "i",
        "li",
        "mark",
        "ol",
        "p",
        "pre",
        "span",
        "strong",
        "table",
        "tbody",
        "td",
        "th",
        "thead",
        "tr",
        "u",
        "ul",
    }
)
_VOID_QUOTE_TAGS = frozenset({"br", "hr"})
_DROP_CONTENT_TAGS = frozenset({"script", "style", "iframe", "object", "noscript", "template"})
_SAFE_DIR_VALUES = frozenset({"ltr", "rtl", "auto"})
_BLOCK_START = frozenset({"p", "div", "tr", "blockquote", "pre", "h1", "h2", "h3", "h4", "h5", "h6"})
_BLOCK_END_PARA = frozenset({"p", "blockquote", "pre", "ul", "ol", "table", "h1", "h2", "h3", "h4", "h5", "h6"})

_MARKDOWN_PATTERNS: tuple[tuple[re.Pattern[str], str], ...] = (
    (
        re.compile(r"(?m)^\s{0,3}#{1,6}\s+\S"),
        "Raw Markdown heading found in HTML body; use <p><strong>...</strong></p>.",
    ),
    (re.compile(r"\*\*[^*\n]+\*\*"), "Raw Markdown **bold** found in HTML body; use <strong>...</strong>."),
    (
        re.compile(r"\[[^\]\n]+\]\(https?://[^)\s]+\)"),
        'Raw Markdown [text](url) link found in HTML body; use <a href="...">...</a>.',
    ),
    (
        re.compile(r"(?m)^\s*`{3,}"),
        "Raw Markdown code fence (```) found in HTML body; use <pre><code>...</code></pre>.",
    ),
    (re.compile(r"`[^`\n]+`"), "Raw Markdown `inline code` found in HTML body; use plain prose or <code>...</code>."),
    (
        re.compile(r"(?m)^\s*\|?[^\n|]+\|[^\n]*\n\s*\|?\s*:?-{3,}:?\s*(?:\|\s*:?-{3,}:?\s*)+\|?\s*$"),
        "Raw Markdown table found in HTML body; use <table><tr><th>...</th></tr>...</table>.",
    ),
)


def _unwrap_outer_dir_ltr(fragment: str) -> str:
    stripped = fragment.strip()
    open_match = OPEN_DIR_LTR_RE.match(stripped)
    if not open_match or not stripped.lower().endswith("</div>"):
        return stripped
    depth, tokens = 0, list(DIV_TOKEN_RE.finditer(stripped))
    for idx, token in enumerate(tokens):
        depth += -1 if token.group(1) == "/" else 1
        if depth == 0 and idx < len(tokens) - 1:
            return stripped
    return stripped[open_match.end() : tokens[-1].start()].strip() if depth == 0 and tokens else stripped


class _HTMLToTextParser(HTMLParser):
    def __init__(self) -> None:
        super().__init__(convert_charrefs=True)
        self.chunks: list[str] = []
        self._href_stack: list[tuple[str | None, int]] = []
        self._skip = 0

    def handle_starttag(self, tag: str, attrs: list[tuple[str, str | None]]) -> None:
        tag = tag.lower()
        if tag in {"script", "style"}:
            self._skip += 1
            return
        if self._skip:
            return
        if tag == "br":
            self.chunks.append("\n")
        elif tag == "hr":
            self.chunks.append("\n---\n\n")
        elif tag == "li":
            self.chunks.append("\n- ")
        elif tag in _BLOCK_START and self.chunks and not self.chunks[-1].endswith("\n"):
            self.chunks.append("\n")
        elif tag == "a":
            self._href_stack.append((dict(attrs).get("href"), len(self.chunks)))

    def handle_endtag(self, tag: str) -> None:
        tag = tag.lower()
        if tag in {"script", "style"}:
            self._skip = max(0, self._skip - 1)
            return
        if self._skip:
            return
        if tag in _BLOCK_END_PARA:
            self.chunks.append("\n\n")
        elif tag in {"div", "tr", "li"}:
            self.chunks.append("\n")
        elif tag in {"td", "th"}:
            self.chunks.append("\t")
        elif tag == "a" and self._href_stack:
            href, start_idx = self._href_stack.pop()
            if href and href.startswith(("http://", "https://")) and href not in "".join(self.chunks[start_idx:]):
                self.chunks.append(f" ({href})")

    def handle_data(self, data: str) -> None:
        if not self._skip:
            self.chunks.append(data)

    def get_text(self) -> str:
        collapsed = "\n".join(line.rstrip() for line in "".join(self.chunks).splitlines())
        return re.sub(r"\n{3,}", "\n\n", collapsed).strip()


class _QuotedHTMLSanitizer(HTMLParser):
    """Allowlist HTML sanitizer stripping active markup and balancing tags for quoted replies."""

    def __init__(self) -> None:
        super().__init__(convert_charrefs=True)
        self._out: list[str] = []
        self._open: list[str] = []
        self._drop = 0

    def _safe_attrs(self, tag: str, attrs: list[tuple[str, str | None]]) -> str:
        kept: list[str] = []
        for raw_name, raw_val in attrs:
            if raw_val is None:
                continue
            name, val = raw_name.lower(), raw_val.strip()
            if name == "dir" and val.lower() in _SAFE_DIR_VALUES:
                kept.append(f' dir="{val.lower()}"')
            elif (
                tag == "a"
                and name == "href"
                and val.lower().startswith(("http://", "https://", "mailto:"))
                and not any(ord(ch) < 32 or ord(ch) == 127 for ch in val)
            ):
                kept.append(f' href="{html.escape(val, quote=True)}"')
            elif tag in {"td", "th"} and name in {"colspan", "rowspan"} and val.isdigit():
                kept.append(f' {name}="{val}"')
        return "".join(kept)

    def handle_starttag(self, tag: str, attrs: list[tuple[str, str | None]]) -> None:
        tag = tag.lower()
        if tag in _DROP_CONTENT_TAGS:
            self._drop += 1
            return
        if self._drop or tag not in _SAFE_QUOTE_TAGS:
            return
        self._out.append(f"<{tag}{self._safe_attrs(tag, attrs)}>")
        if tag not in _VOID_QUOTE_TAGS:
            self._open.append(tag)

    def handle_startendtag(self, tag: str, attrs: list[tuple[str, str | None]]) -> None:
        tag = tag.lower()
        if self._drop or tag not in _SAFE_QUOTE_TAGS:
            return
        self._out.append(f"<{tag}{self._safe_attrs(tag, attrs)}>")
        if tag not in _VOID_QUOTE_TAGS:
            self._out.append(f"</{tag}>")

    def handle_endtag(self, tag: str) -> None:
        tag = tag.lower()
        if tag in _DROP_CONTENT_TAGS:
            self._drop = max(0, self._drop - 1)
            return
        if self._drop or tag not in self._open:
            return
        while self._open:
            popped = self._open.pop()
            self._out.append(f"</{popped}>")
            if popped == tag:
                break

    def handle_data(self, data: str) -> None:
        if not self._drop:
            self._out.append(html.escape(data, quote=False))

    def finish(self) -> str:
        while self._open:
            self._out.append(f"</{self._open.pop()}>")
        return "".join(self._out)


def html_to_text(fragment: str) -> str:
    parser = _HTMLToTextParser()
    parser.feed(fragment)
    parser.close()
    return parser.get_text()


def _sanitize_quoted_html(fragment: str) -> str:
    sanitizer = _QuotedHTMLSanitizer()
    sanitizer.feed(fragment)
    sanitizer.close()
    return sanitizer.finish()


def validate_html_fragment(fragment: str) -> str:
    """Validate that the authored email body is rich HTML without raw Markdown syntax."""
    cleaned = fragment.strip()
    if not cleaned:
        raise ValueError("Email HTML body is empty; supply a non-empty UTF-8 HTML fragment.")
    if body_match := BODY_INNER_RE.search(cleaned):
        cleaned = body_match.group(1).strip()
    if re.search(r"<\s*(?:script|style)\b", cleaned, re.IGNORECASE):
        raise ValueError("Unsupported <script> or <style> tag found in HTML body; use inline styles only.")
    if not HTML_TAG_RE.search(cleaned):
        raise ValueError('Plain-text body rejected: write an HTML fragment (<p>, <ul><li>, <strong>, <a href="...">).')
    text_only = re.sub(r"<[^>]+>", "\n", CODE_BLOCK_RE.sub("", cleaned))
    for pattern, msg in _MARKDOWN_PATTERNS:
        if pattern.search(text_only):
            raise ValueError(msg)
    return cleaned
