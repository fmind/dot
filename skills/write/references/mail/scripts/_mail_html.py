"""HTML validation, plain-text conversion, MIME extraction, and reply-quoting helpers for draft_email.py."""

from __future__ import annotations

import base64
import html
import re
from email.utils import parseaddr
from html.parser import HTMLParser
from typing import Any

_CONTROL_CHAR_RE = re.compile(r"[\x00-\x1f\x7f]")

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
_DROP_CONTENT_TAGS = frozenset({"script", "style", "title", "iframe", "object", "noscript", "template"})
_TEXT_SKIP_TAGS = frozenset({"script", "style", "title"})
_SAFE_DIR_VALUES = frozenset({"ltr", "rtl", "auto"})
_BLOCK_START = frozenset({"p", "div", "tr", "blockquote", "pre", "h1", "h2", "h3", "h4", "h5", "h6"})
_BLOCK_END_PARA = frozenset({"p", "blockquote", "pre", "ul", "ol", "table", "h1", "h2", "h3", "h4", "h5", "h6"})
_BLOCK_TAG_RE = re.compile(
    r"</?(?:address|article|aside|blockquote|br|dd|div|dl|dt|fieldset|figcaption|figure|footer|form|h[1-6]|header|hr|li|main|nav|ol|p|pre|section|table|tbody|td|tfoot|th|thead|tr|ul)\b[^>]*>",
    re.IGNORECASE,
)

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
        self._skip_stack: list[str] = []

    def handle_starttag(self, tag: str, attrs: list[tuple[str, str | None]]) -> None:
        tag = tag.lower()
        if tag in _TEXT_SKIP_TAGS:
            self._skip_stack.append(tag)
            return
        if self._skip_stack:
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
        if self._skip_stack:
            if tag in self._skip_stack:
                while self._skip_stack and self._skip_stack.pop() != tag:
                    pass
            return
        if tag in _BLOCK_END_PARA:
            self.chunks.append("\n\n")
        elif tag in {"div", "tr"}:
            self.chunks.append("\n")
        elif tag in {"td", "th"}:
            self.chunks.append("\t")
        elif tag == "a" and self._href_stack:
            raw_href, start_idx = self._href_stack.pop()
            href = raw_href.strip() if raw_href else ""
            if (
                href
                and href.lower().startswith(("http://", "https://"))
                and href not in "".join(self.chunks[start_idx:])
            ):
                self.chunks.append(f" ({href})")

    def handle_data(self, data: str) -> None:
        if not self._skip_stack:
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
        self._drop_stack: list[str] = []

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
            self._drop_stack.append(tag)
            return
        if self._drop_stack or tag not in _SAFE_QUOTE_TAGS:
            return
        self._out.append(f"<{tag}{self._safe_attrs(tag, attrs)}>")
        if tag not in _VOID_QUOTE_TAGS:
            self._open.append(tag)

    def handle_startendtag(self, tag: str, attrs: list[tuple[str, str | None]]) -> None:
        tag = tag.lower()
        if self._drop_stack or tag not in _SAFE_QUOTE_TAGS:
            return
        self._out.append(f"<{tag}{self._safe_attrs(tag, attrs)}>")
        if tag not in _VOID_QUOTE_TAGS:
            self._out.append(f"</{tag}>")

    def handle_endtag(self, tag: str) -> None:
        tag = tag.lower()
        if self._drop_stack:
            if tag in self._drop_stack:
                while self._drop_stack and self._drop_stack.pop() != tag:
                    pass
            return
        if tag not in self._open:
            return
        while self._open:
            popped = self._open.pop()
            self._out.append(f"</{popped}>")
            if popped == tag:
                break

    def handle_data(self, data: str) -> None:
        if not self._drop_stack:
            self._out.append(html.escape(data, quote=False))

    def finish(self) -> str:
        while self._open:
            self._out.append(f"</{self._open.pop()}>")
        return "".join(self._out)


def html_to_text(fragment: str) -> str:
    """Convert an HTML fragment into readable plain text while preserving HTTP links."""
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
        cleaned = str(body_match.group(1)).strip()
    if re.search(r"<\s*(?:script|style)\b", cleaned, re.IGNORECASE):
        raise ValueError("Unsupported <script> or <style> tag found in HTML body; use inline styles only.")
    if not HTML_TAG_RE.search(cleaned):
        raise ValueError('Plain-text body rejected: write an HTML fragment (<p>, <ul><li>, <strong>, <a href="...">).')
    stripped_code = CODE_BLOCK_RE.sub("", cleaned)
    text_only = re.sub(r"<[^>]+>", "", _BLOCK_TAG_RE.sub("\n", stripped_code))
    for pattern, msg in _MARKDOWN_PATTERNS:
        if pattern.search(text_only):
            raise ValueError(msg)
    return cleaned


def decode_b64url_bytes(data: str) -> bytes:
    """Decode an unpadded URL-safe base64 string into bytes."""
    return base64.urlsafe_b64decode((data + "=" * (-len(data) % 4)).encode("ascii"))


def _headers_map(payload: dict[str, Any]) -> dict[str, str]:
    headers: dict[str, str] = {}
    for item in payload.get("headers") or []:
        if isinstance(item, dict):
            name, value = str(item.get("name") or "").strip(), str(item.get("value") or "").strip()
            if name and name.lower() not in headers:
                headers[name.lower()] = value
    return headers


def _find_mime_part(part: dict[str, Any], target_mime: str) -> str | None:
    if part.get("filename") or (_headers_map(part).get("content-disposition") or "").lower().startswith("attachment"):
        return None
    body_data = (part.get("body") or {}).get("data")
    if str(part.get("mimeType") or "").lower() == target_mime and isinstance(body_data, str) and body_data:
        return decode_b64url_bytes(body_data).decode("utf-8", errors="replace")
    for child in part.get("parts") or []:
        if isinstance(child, dict) and (found := _find_mime_part(child, target_mime)) is not None:
            return found
    return None


def _extract_attachment_names(part: dict[str, Any]) -> list[str]:
    names = [fn] if (fn := str(part.get("filename") or "").strip()) else []
    for child in part.get("parts") or []:
        if isinstance(child, dict):
            names.extend(_extract_attachment_names(child))
    return names


def _collect_part_mime_types(part: dict[str, Any]) -> list[str]:
    mimes: list[str] = []
    for child in part.get("parts") or []:
        if not isinstance(child, dict):
            continue
        if isinstance(mime := child.get("mimeType"), str) and mime:
            mimes.append(mime)
        if child.get("parts"):
            mimes.extend(_collect_part_mime_types(child))
    return mimes


def extract_reply_context(parent_msg: dict[str, Any]) -> dict[str, str]:
    """Extract threading headers, participants, and sanitized quoted content from a parent Gmail message."""
    thread_id = str(parent_msg.get("threadId") or "").strip()
    payload = parent_msg.get("payload")
    if not thread_id or not isinstance(payload, dict):
        raise ValueError("Parent message is missing threadId or payload; fetch with format=full.")
    headers = _headers_map(payload)
    message_id = " ".join((headers.get("message-id") or "").split())
    if not message_id or _CONTROL_CHAR_RE.search(message_id):
        raise ValueError("Parent message is missing a valid Message-ID header.")
    existing_refs = " ".join((headers.get("references") or "").split())
    references = existing_refs if message_id in existing_refs.split() else f"{existing_refs} {message_id}".strip()
    raw_subject = " ".join((headers.get("subject") or "").split())
    if not raw_subject:
        subject = ""
    elif raw_subject.lower().startswith("re:"):
        subject = raw_subject
    else:
        subject = f"Re: {raw_subject}"

    parent_html, parent_text = _find_mime_part(payload, "text/html"), _find_mime_part(payload, "text/plain")
    if parent_html is not None:
        inner = BODY_INNER_RE.search(parent_html)
        parent_html = inner.group(1).strip() if inner else parent_html.strip()
        if parent_text is None:
            parent_text = html_to_text(parent_html)
        parent_html = _sanitize_quoted_html(parent_html)
    elif parent_text is not None:
        parent_text = parent_text.strip()
        normalized = parent_text.replace("\r\n", "\n").replace("\r", "\n")
        parent_html = f'<div dir="ltr">{html.escape(normalized).replace(chr(10), "<br>")}</div>'
    else:
        parent_text = str(parent_msg.get("snippet") or "").strip()
        parent_html = f'<div dir="ltr">{html.escape(parent_text)}</div>'

    return {
        "threadId": thread_id,
        "messageId": message_id,
        "references": references,
        "subject": subject,
        "from": headers.get("from") or "",
        "replyTo": headers.get("reply-to") or headers.get("from") or "",
        "to": headers.get("to") or "",
        "cc": headers.get("cc") or "",
        "date": headers.get("date") or "",
        "quotedHtml": parent_html,
        "quotedText": parent_text,
    }


def _build_quote_blocks(reply_ctx: dict[str, str]) -> tuple[str, str]:
    name, addr = parseaddr(reply_ctx["from"])
    if name and addr:
        sender_html = (
            f'{html.escape(name)} &lt;<a href="mailto:{html.escape(addr, quote=True)}">{html.escape(addr)}</a>&gt;'
        )
    elif addr:
        sender_html = f'<a href="mailto:{html.escape(addr, quote=True)}">{html.escape(addr)}</a>'
    else:
        sender_html = html.escape(reply_ctx["from"] or "sender")
    when_html = f"On {html.escape(reply_ctx['date'])}, " if reply_ctx["date"] else ""
    quote_html = (
        '<br><div class="gmail_quote gmail_quote_container">'
        f'<div dir="ltr" class="gmail_attr">{when_html}{sender_html} wrote:<br></div>'
        '<blockquote class="gmail_quote" style="margin:0px 0px 0px 0.8ex;border-left:1px solid rgb(204,204,204);padding-left:1ex">'
        f"{reply_ctx['quotedHtml']}</blockquote></div>"
    )
    when_txt = f"On {reply_ctx['date']}, " if reply_ctx["date"] else ""
    quoted_lines = "\n".join(f"> {line}" if line else ">" for line in reply_ctx["quotedText"].splitlines())
    return quote_html, f"\n\n{when_txt}{reply_ctx['from']} wrote:\n{quoted_lines}"
