#!/usr/bin/env python3
"""Create or update a rich HTML multipart/alternative Gmail draft with sendAs signature and reply quoting."""

from __future__ import annotations

import argparse
import base64
import html
import json
import mimetypes
import os
import re
import shutil
import subprocess
import sys
import tempfile
import time
from collections.abc import Generator
from contextlib import contextmanager
from email.message import EmailMessage
from email.policy import SMTP
from email.utils import getaddresses, parseaddr
from html.parser import HTMLParser
from pathlib import Path
from typing import Any

sys.dont_write_bytecode = True

HTML_TAG_RE = re.compile(
    r"<\s*(?:p|div|br|hr|mark|ul|ol|li|table|thead|tbody|tr|td|th|blockquote|strong|b|em|i|u|a|code|pre|span|h[1-6])\b",
    re.IGNORECASE,
)
CODE_BLOCK_RE = re.compile(r"<(pre|code)\b[^>]*>.*?</\1>", re.IGNORECASE | re.DOTALL)
BODY_INNER_RE = re.compile(r"<body\b[^>]*>(.*)</body>", re.IGNORECASE | re.DOTALL)
DIV_TOKEN_RE = re.compile(r"<(/?)div\b[^>]*>", re.IGNORECASE)
OPEN_DIR_LTR_RE = re.compile(r"\A<div\s+dir=[\"']ltr[\"']\s*>", re.IGNORECASE)
GMAIL_ID_RE = re.compile(r"^[A-Za-z0-9_-]{1,128}$")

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
_DROP_CONTENT_TAGS = frozenset({"script", "style", "iframe", "object", "embed", "noscript", "template"})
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


def decode_b64url_bytes(data: str) -> bytes:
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


def _split_emails(raw_values: list[str]) -> list[tuple[str, str]]:
    return [(name.strip(), addr.strip()) for name, addr in getaddresses(raw_values) if addr.strip()]


def _format_recipient(name: str, addr: str) -> str:
    clean_name = " ".join(name.split())
    if not clean_name:
        return addr
    if any(ch in clean_name for ch in ',;<>@"():\\.[]'):
        return f'"{clean_name.replace(chr(92), chr(92) * 2).replace(chr(34), chr(92) + chr(34))}" <{addr}>'
    return f"{clean_name} <{addr}>"


def _dedupe_pairs(candidates: list[tuple[str, str]], exclude_lower: set[str]) -> list[tuple[str, str]]:
    seen, out = set(exclude_lower), []
    for name, addr in candidates:
        if (key := addr.lower()) not in seen:
            seen.add(key)
            out.append((name, addr))
    return out


def extract_reply_context(parent_msg: dict[str, Any]) -> dict[str, str]:
    thread_id = str(parent_msg.get("threadId") or "").strip()
    payload = parent_msg.get("payload")
    if not thread_id or not isinstance(payload, dict):
        raise ValueError("Parent message is missing threadId or payload; fetch with format=full.")
    headers = _headers_map(payload)
    message_id = headers.get("message-id") or ""
    if not message_id:
        raise ValueError("Parent message is missing a Message-ID header.")
    existing_refs = headers.get("references") or ""
    references = existing_refs if message_id in existing_refs.split() else f"{existing_refs} {message_id}".strip()
    raw_subject = headers.get("subject") or ""
    subject = raw_subject if raw_subject.lower().startswith("re:") else f"Re: {raw_subject}".strip()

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


def resolve_recipients(
    *,
    send_as_email: str,
    to_flags: list[str],
    cc_flags: list[str],
    bcc_flags: list[str],
    remove_flags: list[str],
    reply_ctx: dict[str, str] | None = None,
    reply_all: bool = False,
) -> tuple[list[str], list[str], list[str]]:
    removed = {addr.lower() for _, addr in _split_emails(remove_flags)}
    if reply_ctx is not None:
        excluded = {send_as_email.lower(), *removed}
        reply_pairs, extra_to = _split_emails([reply_ctx["replyTo"]]), _split_emails(to_flags)
        orig_to = _split_emails([reply_ctx["to"]])
        to_pairs = (
            _dedupe_pairs(reply_pairs + extra_to, excluded)
            or _dedupe_pairs(orig_to + extra_to, excluded)
            or _dedupe_pairs(reply_pairs + orig_to + extra_to, removed)
        )
        if not to_pairs:
            raise ValueError("No To recipient remains after exclusions; pass --to.")
        to_low = {addr.lower() for _, addr in to_pairs}
        cc_cands = (_split_emails([reply_ctx["to"], reply_ctx["cc"]]) if reply_all else []) + _split_emails(cc_flags)
        cc_pairs = _dedupe_pairs(cc_cands, excluded | to_low)
    else:
        to_pairs = _dedupe_pairs(_split_emails(to_flags), removed)
        if not to_pairs:
            raise ValueError("--to is required when creating a new thread.")
        cc_pairs = _dedupe_pairs(_split_emails(cc_flags), removed | {addr.lower() for _, addr in to_pairs})
    bcc_pairs = _dedupe_pairs(_split_emails(bcc_flags), removed | {addr.lower() for _, addr in to_pairs + cc_pairs})
    fmt = lambda pairs: [_format_recipient(n, a) for n, a in pairs]  # noqa: E731
    return fmt(to_pairs), fmt(cc_pairs), fmt(bcc_pairs)


def compose_draft_payload(
    body_html: str,
    *,
    send_as: dict[str, Any],
    to_flags: list[str],
    cc_flags: list[str],
    bcc_flags: list[str],
    remove_flags: list[str],
    subject: str | None = None,
    parent_msg: dict[str, Any] | None = None,
    reply_all: bool = False,
    attachments: list[Path] | None = None,
) -> dict[str, Any]:
    """Construct the RFC 5322 multipart/alternative MIME message and Gmail draft payload."""
    core_html = _unwrap_outer_dir_ltr(validate_html_fragment(body_html))
    core_text = html_to_text(core_html)
    send_as_email = str(send_as.get("sendAsEmail") or "").strip()
    if not send_as_email:
        raise ValueError("sendAs profile is missing sendAsEmail.")
    from_header = _format_recipient(str(send_as.get("displayName") or "").strip(), send_as_email)
    sig_html = str(send_as.get("signature") or "").strip()
    sig_block_html = (
        f'<br clear="all"><div><br></div><div dir="ltr" class="gmail_signature" data-smartmail="gmail_signature">{sig_html}</div>'
        if sig_html
        else ""
    )
    sig_text = html_to_text(sig_html) if sig_html else ""
    sig_block_text = f"\n\n-- \n{sig_text}" if sig_text else ""

    reply_ctx = extract_reply_context(parent_msg) if parent_msg is not None else None
    if reply_ctx is not None:
        thread_id: str | None = reply_ctx["threadId"]
        in_reply_to: str | None = reply_ctx["messageId"]
        references: str | None = reply_ctx["references"]
        final_subject = (subject or "").strip() or reply_ctx["subject"]
        quote_html, quote_text = _build_quote_blocks(reply_ctx)
    else:
        thread_id = in_reply_to = references = None
        quote_html = quote_text = ""
        final_subject = (subject or "").strip()
        if not final_subject:
            raise ValueError("--subject is required when creating a new thread.")

    to_list, cc_list, bcc_list = resolve_recipients(
        send_as_email=send_as_email,
        to_flags=to_flags,
        cc_flags=cc_flags,
        bcc_flags=bcc_flags,
        remove_flags=remove_flags,
        reply_ctx=reply_ctx,
        reply_all=reply_all,
    )
    msg = EmailMessage(policy=SMTP)
    msg["From"], msg["To"], msg["Subject"] = from_header, ", ".join(to_list), final_subject
    if cc_list:
        msg["Cc"] = ", ".join(cc_list)
    if bcc_list:
        msg["Bcc"] = ", ".join(bcc_list)
    if in_reply_to:
        msg["In-Reply-To"] = in_reply_to
    if references:
        msg["References"] = references
    msg.set_content(f"{core_text}{sig_block_text}{quote_text}\n", subtype="plain", charset="utf-8")
    msg.add_alternative(
        f'<div dir="ltr">{core_html}{sig_block_html}</div>{quote_html}', subtype="html", charset="utf-8"
    )
    for path in attachments or []:
        guessed, _ = mimetypes.guess_type(path.name)
        maintype, subtype = (guessed or "application/octet-stream").split("/", 1)
        msg.add_attachment(path.read_bytes(), maintype=maintype, subtype=subtype, filename=path.name)

    raw_b64 = base64.urlsafe_b64encode(msg.as_bytes()).decode("ascii").rstrip("=")
    message_payload: dict[str, Any] = {"raw": raw_b64, **({"threadId": thread_id} if thread_id else {})}
    return {
        "draft": {"message": message_payload},
        "summary": {
            "from": from_header,
            "to": to_list,
            "cc": cc_list,
            "bcc": bcc_list,
            "subject": final_subject,
            "threadId": thread_id,
            "inReplyTo": in_reply_to,
            "references": references,
            "mimeType": msg.get_content_type(),
            "hasSignature": bool(sig_html),
            "hasQuote": bool(quote_html),
            "attachments": [p.name for p in attachments or []],
        },
    }


@contextmanager
def _gws_session(prefix: str = "draft-mail-") -> Generator[Path, None, None]:
    """Yield a temporary directory with an empty 0600 .env sentinel so gws never reads project .env files."""
    with tempfile.TemporaryDirectory(prefix=prefix) as tmp:
        session_dir = Path(tmp)
        os.close(os.open(session_dir / ".env", os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600))
        yield session_dir


def _parse_gws_json(raw: str, *, context: str) -> dict[str, Any]:
    text = raw.strip()
    decoder = json.JSONDecoder()
    for pos, ch in enumerate(text):
        if (pos == 0 or text[pos - 1] == "\n") and ch == "{":
            try:
                parsed, end = decoder.raw_decode(text, pos)
            except json.JSONDecodeError:
                break
            if end == len(text) and isinstance(parsed, dict):
                if "error" in parsed:
                    raise RuntimeError(
                        f"{context}: Google API error: {json.dumps(parsed['error'], ensure_ascii=False)[:300]}"
                    )
                return parsed
            break
    raise RuntimeError(f"{context}: expected valid JSON object on stdout, got: {text[:200]}")


def _summarize_gws_error(stderr: str, stdout: str, returncode: int) -> tuple[str, str]:
    raw = stderr.strip() or stdout.strip()
    if not raw:
        return "", f"exit code {returncode}"
    try:
        parsed = json.loads(raw)
    except json.JSONDecodeError:
        return raw, " ".join(line.strip() for line in raw.splitlines() if line.strip())[:300]
    payload = parsed.get("error", parsed) if isinstance(parsed, dict) else parsed
    return raw, json.dumps(payload, ensure_ascii=False)[:300]


def run_gws(args: list[str], context: str, *, cwd: Path) -> dict[str, Any]:
    """Run one `gws` command with bounded transient retry and redacted error output."""
    gws_bin = shutil.which("gws")
    if not gws_bin:
        raise RuntimeError("`gws` not found on PATH; install github:googleworkspace/cli and run `dot login workspace`.")
    cmd = [gws_bin, *args, *([] if "--format" in args else ["--format", "json"])]
    retry_transient = context != "drafts.create"
    last_msg = ""
    for attempt in range(2 if retry_transient else 1):
        try:
            proc = subprocess.run(
                cmd, cwd=cwd, stdin=subprocess.DEVNULL, capture_output=True, text=True, check=False, timeout=60
            )
        except subprocess.TimeoutExpired as exc:
            raise RuntimeError(f"{context} timed out after 60 s; check its state before rerunning.") from exc
        if proc.returncode == 0:
            return _parse_gws_json(proc.stdout, context=context)
        raw_err, last_msg = _summarize_gws_error(proc.stderr, proc.stdout, proc.returncode)
        if attempt == 0 and retry_transient and "HTTP request failed" in raw_err:
            time.sleep(1.0)
            continue
        break
    raise RuntimeError(f"{context} failed: {last_msg}")


def _gmail(
    endpoint: tuple[str, ...], params: dict[str, Any], context: str, *, cwd: Path, extra: list[str] | None = None
) -> dict[str, Any]:
    return run_gws(
        ["gmail", "users", *endpoint, "--params", json.dumps(params), *(extra or ()), "--format", "json"],
        context,
        cwd=cwd,
    )


def resolve_send_as(from_email: str | None, *, cwd: Path) -> dict[str, Any]:
    sender = (from_email or "").strip()
    if not sender:
        listing = _gmail(("settings", "sendAs", "list"), {"userId": "me"}, "sendAs.list", cwd=cwd)
        entries = [e for e in (listing.get("sendAs") or []) if isinstance(e, dict)]
        chosen = next((e for e in entries if e.get("isDefault")), entries[0] if entries else None)
        if not chosen or not chosen.get("sendAsEmail"):
            raise RuntimeError("Could not resolve a default sendAs address for userId=me.")
        sender = str(chosen["sendAsEmail"]).strip()
    return _gmail(("settings", "sendAs", "get"), {"userId": "me", "sendAsEmail": sender}, "sendAs.get", cwd=cwd)


def _is_valid_email_addr(addr: str) -> bool:
    local, sep, domain = addr.partition("@")
    return bool(
        sep
        and local
        and domain
        and "@" not in domain
        and not any(ch.isspace() or ord(ch) < 32 or ord(ch) == 127 for ch in addr)
    )


def _validate_recipient_lists(args: argparse.Namespace) -> None:
    if args.from_email is not None:
        args.from_email = args.from_email.strip()
        if not _is_valid_email_addr(args.from_email):
            raise ValueError("--from must be a valid email address.")
    for flag, values in (("--to", args.to), ("--cc", args.cc), ("--bcc", args.bcc), ("--remove", args.remove)):
        if values:
            pairs = getaddresses(values)
            if not pairs or any(
                any(ord(ch) < 32 or ord(ch) == 127 for ch in name) or not _is_valid_email_addr(addr.strip())
                for name, addr in pairs
            ):
                raise ValueError(f"{flag} must contain valid email address(es).")


def _validate_inputs(args: argparse.Namespace) -> str:
    body_html = sys.stdin.read() if args.input == "-" else Path(args.input).read_text(encoding="utf-8")
    validate_html_fragment(body_html)
    for attr, flag, desc in (
        ("draft_id", "--draft-id", "Gmail draft ID"),
        ("reply_to_id", "--reply-to", "Gmail message ID"),
    ):
        if (val := getattr(args, attr)) is not None:
            cleaned = val.strip()
            if not GMAIL_ID_RE.fullmatch(cleaned):
                raise ValueError(f"{flag} must be a valid {desc}.")
            setattr(args, attr, cleaned)
    _validate_recipient_lists(args)
    if not args.reply_to_id:
        if not (args.subject or "").strip():
            raise ValueError("--subject is required when creating a new thread.")
        if not _dedupe_pairs(_split_emails(args.to), {a.lower() for _, a in _split_emails(args.remove)}):
            raise ValueError("--to is required when creating a new thread.")
    if missing := next((p for p in args.attach if not p.is_file()), None):
        raise ValueError(f"Attachment not found: {missing}")
    return body_html


def _upload_and_readback(
    gws_dir: Path, raw_message: dict[str, Any], draft_id_arg: str | None
) -> tuple[str, dict[str, Any]]:
    message = dict(raw_message)
    raw = message.pop("raw")
    op = "update" if draft_id_arg else "create"
    params: dict[str, Any] = {"userId": "me", **({"id": draft_id_arg} if draft_id_arg else {})}
    metadata: dict[str, Any] = {
        **({"message": message} if message else {}),
        **({"id": draft_id_arg} if draft_id_arg else {}),
    }
    eml_path = gws_dir / "message.eml"
    eml_path.write_bytes(decode_b64url_bytes(raw))
    extra = ["--json", json.dumps(metadata), "--upload", eml_path.name, "--upload-content-type", "message/rfc822"]
    draft_id = str(_gmail(("drafts", op), params, f"drafts.{op}", cwd=gws_dir, extra=extra).get("id") or "").strip()
    if not draft_id:
        raise RuntimeError(
            f"drafts.{op} returned no draft id; do not create the draft again: find it with "
            "`gws gmail users drafts list` and rerun with --draft-id <id>."
        )
    try:
        readback = _gmail(
            ("drafts", "get"), {"userId": "me", "id": draft_id, "format": "full"}, "drafts.get", cwd=gws_dir
        )
    except RuntimeError as error:
        raise RuntimeError(
            f"draft {draft_id} was saved, but its read-back failed ({error}); do not create it again: "
            f"rerun with --draft-id {draft_id} to update and verify it in place."
        ) from error
    return draft_id, readback


def _build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    if sys.version_info >= (3, 14):
        parser.suggest_on_error = True
    parser.add_argument("input", help="Path to UTF-8 HTML body fragment file, or - for stdin")
    parser.add_argument("--to", action="append", default=[], help="To recipient(s), comma-separated")
    parser.add_argument("--cc", action="append", default=[], help="CC recipient(s), comma-separated")
    parser.add_argument("--bcc", action="append", default=[], help="BCC recipient(s), comma-separated")
    parser.add_argument("--remove", action="append", default=[], help="Exclude recipient(s) from To/CC")
    parser.add_argument("--subject", help="Email subject (required for new threads; defaults to Re: ... on replies)")
    parser.add_argument("--from", dest="from_email", help="Send-as email address (defaults to authenticated user)")
    parser.add_argument("--reply-to", dest="reply_to_id", help="Gmail message ID to reply to")
    parser.add_argument("--reply-all", action="store_true", help="Include original To/CC recipients on reply")
    parser.add_argument("--draft-id", help="Update an existing Gmail draft ID in place instead of creating a new one")
    parser.add_argument("-a", "--attach", action="append", type=Path, default=[], help="Attach a file (repeatable)")
    parser.add_argument("--dry-run", action="store_true", help="Validate and preview draft payload without writing")
    return parser


def main(argv: list[str] | None = None) -> int:
    args = _build_parser().parse_args(argv)
    try:
        body_html = _validate_inputs(args)
        with _gws_session("draft-mail-") as gws_dir:
            send_as = resolve_send_as(args.from_email, cwd=gws_dir)
            parent_msg = (
                _gmail(
                    ("messages", "get"),
                    {"userId": "me", "id": args.reply_to_id, "format": "full"},
                    "messages.get",
                    cwd=gws_dir,
                )
                if args.reply_to_id
                else None
            )
            built = compose_draft_payload(
                body_html,
                send_as=send_as,
                to_flags=args.to,
                cc_flags=args.cc,
                bcc_flags=args.bcc,
                remove_flags=args.remove,
                subject=args.subject,
                parent_msg=parent_msg,
                reply_all=args.reply_all,
                attachments=args.attach,
            )
            if args.dry_run:
                out: dict[str, Any] = {
                    "dry_run": True,
                    "operation": "users.drafts.update" if args.draft_id else "users.drafts.create",
                    "draftId": args.draft_id,
                    **built["summary"],
                    "rawLength": len(built["draft"]["message"]["raw"]),
                }
            else:
                draft_id, readback = _upload_and_readback(gws_dir, built["draft"]["message"], args.draft_id)
                msg_obj = readback.get("message") or {}
                payload_obj = msg_obj.get("payload") or {}
                out = {
                    **built["summary"],
                    "draftId": draft_id,
                    "messageId": msg_obj.get("id"),
                    "threadId": msg_obj.get("threadId") or built["summary"]["threadId"],
                    "mimeType": payload_obj.get("mimeType"),
                    "partMimeTypes": [
                        p.get("mimeType") for p in (payload_obj.get("parts") or []) if isinstance(p, dict)
                    ],
                    "readbackAttachments": _extract_attachment_names(payload_obj),
                }
        sys.stdout.write(json.dumps(out, ensure_ascii=False, indent=2) + "\n")
        return 0
    except UnicodeDecodeError:
        sys.stderr.write("draft_email: Input body is not valid UTF-8.\n")
        return 1
    except (OSError, ValueError, RuntimeError) as error:
        sys.stderr.write(f"draft_email: {error}\n")
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
