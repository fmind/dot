"""Property-based tests for security-sensitive parsers and sanitizers."""

from __future__ import annotations

import json
import re
import unicodedata
from pathlib import Path
from typing import Any

from hypothesis import given, settings
from hypothesis import strategies as st

from fmind_dot.config import expand_google_scope, is_valid_google_scope
from fmind_dot.privacy_tokens import scan_text
from fmind_dot.process import diagnostic_line
from fmind_dot.sync import parse_json_object
from repo_helpers import ROOT, load_script

_SETTINGS = settings(max_examples=50, database=None, deadline=None, derandomize=True)
_DISPLAY = load_script("agy_display_prop", ROOT / "private_dot_gemini/private_antigravity-cli/display.py")


def _display_cols(text: str) -> int:
    return sum(0 if unicodedata.combining(c) else 2 if unicodedata.east_asian_width(c) in "WF" else 1 for c in text)


@_SETTINGS
@given(
    payload=st.dictionaries(
        keys=st.text(alphabet=st.characters(min_codepoint=32, max_codepoint=126), min_size=1, max_size=20),
        values=st.one_of(
            st.text(alphabet='abc/\\*" \t:', max_size=40),
            st.integers(-10_000, 10_000),
            st.booleans(),
            st.none(),
        ),
        max_size=8,
    ),
    line_comment=st.text(alphabet=st.characters(blacklist_characters="\r\n"), max_size=30),
    block_comment=st.text(alphabet=st.characters(blacklist_characters="*/"), max_size=30),
)
def test_jsonc_parser_preserves_strings_and_strips_comments(
    payload: dict[str, Any],
    line_comment: str,
    block_comment: str,
) -> None:
    text = f"// {line_comment}\n/* {block_comment} */\n{json.dumps(payload)}\n// trailing {line_comment}\n"
    assert parse_json_object(text, Path("spec.jsonc"), fmt="jsonc") == payload


@_SETTINGS
@given(
    scope=st.one_of(
        st.text(alphabet=st.characters(min_codepoint=33, max_codepoint=126), min_size=1, max_size=60),
        st.from_regex(r"[A-Za-z0-9._:/-]{1,40}", fullmatch=True),
        st.builds(
            lambda scheme, path: f"{scheme}://{path}",
            st.sampled_from(["http", "https", "ftp", "javascript", "file"]),
            st.from_regex(r"[A-Za-z0-9._/-]{1,30}", fullmatch=True),
        ),
        st.builds(
            lambda left, bad, right: f"{left}{bad}{right}",
            st.from_regex(r"[A-Za-z0-9._-]{1,12}", fullmatch=True),
            st.sampled_from([" ", "\t", "\n", "\x00", "\x1b"]),
            st.from_regex(r"[A-Za-z0-9._-]{1,12}", fullmatch=True),
        ),
    )
)
def test_google_scope_expansion_is_idempotent_and_validation_rejects_bad_schemes(scope: str) -> None:
    try:
        once = expand_google_scope(scope)
        twice = expand_google_scope(once)
    except ValueError:
        return
    assert twice == once
    if any(c.isspace() or not c.isprintable() for c in once):
        assert not is_valid_google_scope(once)
        return
    if "://" in once and not once.lower().startswith(("http://", "https://")):
        assert not is_valid_google_scope(once)
        return
    if is_valid_google_scope(once):
        assert not any(c.isspace() or not c.isprintable() for c in once)
        if "://" in once:
            assert once.startswith(("http://", "https://"))
            assert once.rstrip("/").lower() != "https://www.googleapis.com/auth"


@_SETTINGS
@given(
    prefix=st.text(
        alphabet=st.characters(min_codepoint=0, max_codepoint=127, blacklist_characters="\r\n"), max_size=20
    ),
    token=st.one_of(
        st.from_regex(r"ghp_[A-Za-z0-9]{24,32}", fullmatch=True),
        st.from_regex(r"AIza[A-Za-z0-9_-]{35,40}", fullmatch=True),
        st.from_regex(r"ya29\.[A-Za-z0-9._-]{24,32}", fullmatch=True),
        st.from_regex(r"sk-[A-Za-z0-9]{24,32}", fullmatch=True),
    ),
    limit=st.integers(min_value=20, max_value=200),
)
def test_diagnostic_line_bounds_length_and_redacts_secrets(prefix: str, token: str, limit: int) -> None:
    raw = f"{prefix} {token}\nsecond line"
    result = diagnostic_line(raw, limit=limit)
    assert len(result) <= limit
    assert "\n" not in result
    assert "\r" not in result
    assert all(c.isprintable() for c in result)
    assert token not in result


@_SETTINGS
@given(
    user=st.from_regex(r"[a-z0-9]{2,10}", fullmatch=True),
    secret=st.from_regex(r"[A-Za-z0-9_-]{8,24}", fullmatch=True),
    host=st.from_regex(r"[a-z]{3,12}\.example\.com", fullmatch=True),
)
def test_diagnostic_line_redacts_url_credentials(user: str, secret: str, host: str) -> None:
    result = diagnostic_line(f"fatal: https://{user}:{secret}@{host}/repo.git")
    assert result == f"fatal: https://<redacted>@{host}/repo.git"


@_SETTINGS
@given(
    local=st.from_regex(r"[a-z][a-z0-9]{1,8}", fullmatch=True),
    domain=st.from_regex(r"[a-z]{3,10}\.(?:corp|acme|internal)", fullmatch=True),
    token=st.from_regex(r"[a-z]{5,12}", fullmatch=True),
    pad=st.text(alphabet=" ,;:()[]\n\t", min_size=1, max_size=10),
)
def test_privacy_scanner_flags_unapproved_emails_and_local_tokens(
    local: str,
    domain: str,
    token: str,
    pad: str,
) -> None:
    token_pat = re.compile(rf"(?<![A-Za-z0-9]){re.escape(token)}(?![A-Za-z0-9])", re.IGNORECASE)
    text = f"{pad}{local}@{domain}{pad}{token}{pad}"
    findings = scan_text("sample.txt", text, token_pat)
    assert any(f"unapproved email domain {domain!r}" in item for item in findings)
    assert any(f"local workstation identifier {token!r}" in item.lower() for item in findings)


@_SETTINGS
@given(
    text=st.text(max_size=120).filter(lambda value: "__osc_sentinel__" not in value),
    esc_code=st.from_regex(r"\x1b\[[0-9;]{0,6}[A-Za-z]", fullmatch=True),
    width=st.integers(min_value=-2, max_value=40),
)
def test_agy_display_clean_and_clip_enforce_terminal_safety(text: str, esc_code: str, width: int) -> None:
    cleaned: str = _DISPLAY.clean(f"{esc_code}{text}\x1b]0;__osc_sentinel__\x07")
    assert len(cleaned) <= 80
    assert "\x1b" not in cleaned
    assert "__osc_sentinel__" not in cleaned
    assert all(c.isprintable() for c in cleaned)
    clipped: str = _DISPLAY.clip(cleaned, width)
    assert _display_cols(clipped) <= max(width, 0)
