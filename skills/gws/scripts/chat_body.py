#!/usr/bin/env python3
"""Prepare a Google Chat text request from a UTF-8 file; never send it."""

from __future__ import annotations

import argparse
import json
import re
import sys
from collections.abc import Sequence
from pathlib import Path
from typing import Any

MAX_CHAT_BYTES = 30_000


def _validate_prose_line(line: str, syntax: str) -> None:
    # Inline code is literal too; examples such as `**kwargs` are not bold.
    prose = re.sub(r"(`+).*?\1", "", line)
    if syntax == "chat":
        if re.match(r"^\s{0,3}#{1,6}\s", prose):
            raise ValueError("Replace Markdown headings with a short bold label in native Chat syntax.")
        if re.match(r"^\s*\|?\s*:?-{3,}:?\s*\|", prose):
            raise ValueError("Replace the Markdown table with labeled bullets or link a Sheet.")
        if re.search(r"\*\*\S|\[[^\]]+\]\(", prose):
            raise ValueError("Markdown bold/link found: use --syntax markdown or author native Chat markup.")
    elif re.match(r"^\s{0,3}#{4,6}\s", prose):
        raise ValueError("Google Chat Markdown supports up to 3 heading levels (#, ##, ###).")


def _validate_lines(text: str, syntax: str) -> None:
    fence = False
    for line in text.splitlines():
        stripped = line.lstrip()
        if not fence and stripped.startswith("~~~"):
            raise ValueError("Use bare triple-backtick fences instead of tilde fences in Chat.")
        if stripped.startswith("```"):
            if line.strip() != "```":
                msg = (
                    "Use bare triple-backtick fences without a language label in Chat."
                    if not fence
                    else "Close the triple-backtick code block with a bare closing fence."
                )
                raise ValueError(msg)
            fence = not fence
            continue
        if not fence:
            _validate_prose_line(line, syntax)
    if fence:
        raise ValueError("Close the triple-backtick code block before preparing the message.")


def build_body(text: str, syntax: str, thread: str | None = None) -> dict[str, Any]:
    """Preserve authored content and reject common unsupported message layouts."""
    if syntax not in {"chat", "markdown"}:
        raise ValueError("Syntax must be 'chat' or 'markdown'.")
    if not text.strip():
        raise ValueError("Message is empty; supply a non-empty UTF-8 text file.")
    # Leave room for JSON and thread metadata below Chat's 32 KB message limit.
    if len(text.encode("utf-8")) > MAX_CHAT_BYTES:
        raise ValueError("Text exceeds the helper's 30000-byte budget; shorten it or link a document.")
    _validate_lines(text, syntax)
    # Always name the syntax: without it a project with no Chat app setting renders Markdown.
    body: dict[str, Any] = {
        "text": text,
        "markupSyntax": "MARKUP_SYNTAX_MARKDOWN" if syntax == "markdown" else "MARKUP_SYNTAX_CHAT",
    }
    if thread is not None:
        if not re.fullmatch(r"spaces/[A-Za-z0-9_-]+/threads/[A-Za-z0-9_.-]+", thread) or thread.rsplit("/", 1)[-1] in {
            ".",
            "..",
        }:
            raise ValueError("Thread must be an observed spaces/SPACE/threads/THREAD resource name.")
        body["thread"] = {"name": thread}
    return body


def _read_bounded_utf8(input_arg: str) -> str:
    limit = MAX_CHAT_BYTES + 1
    if input_arg == "-":
        raw = bytes(sys.stdin.buffer.read(limit))
    else:
        with Path(input_arg).open("rb") as handle:
            raw = handle.read(limit)
    if len(raw) > MAX_CHAT_BYTES:
        raise ValueError("Text exceeds the helper's 30000-byte budget; shorten it or link a document.")
    return raw.decode("utf-8")


def main(argv: Sequence[str] | None = None) -> int:
    """Parse CLI arguments and emit a validated Google Chat message JSON payload."""
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    if sys.version_info >= (3, 14):
        parser.suggest_on_error = True
    parser.add_argument("input", help="UTF-8 text file, or - for stdin")
    parser.add_argument("--syntax", choices=("chat", "markdown"), default="chat")
    parser.add_argument("--thread", help="Existing thread resource; also set messageReplyOption in --params")
    args = parser.parse_args(argv)
    try:
        text = _read_bounded_utf8(args.input)
        body = build_body(text, args.syntax, args.thread)
    except UnicodeDecodeError:
        sys.stderr.write("chat_body: Input is not valid UTF-8.\n")
        return 1
    except (OSError, ValueError) as error:
        sys.stderr.write(f"chat_body: {error}\n")
        return 1
    sys.stdout.write(json.dumps(body, ensure_ascii=False) + "\n")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
