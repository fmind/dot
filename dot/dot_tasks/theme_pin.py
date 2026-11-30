"""Pin fmind/theme externals to one upstream commit with per-file checksums."""

from __future__ import annotations

import argparse
import functools
import hashlib
import http.client
import os
import random
import re
import subprocess
import sys
import time
import tomllib
import urllib.error
import urllib.parse
import urllib.request
from collections.abc import Callable
from concurrent.futures import ThreadPoolExecutor
from contextlib import suppress
from pathlib import Path
from typing import Any

from dot_tasks import ROOT
from fmind_dot.private_files import write_atomic_file
from fmind_dot.process import sigterm_as_keyboard_interrupt

REPOSITORY = "https://github.com/fmind/theme"
RAW = "https://raw.githubusercontent.com/fmind/theme/{revision}/{path}"
MAX_BYTES = 1_000_000
BASE = re.compile(r'(\{\{ \$base := "https://raw\.githubusercontent\.com/fmind/theme/)([0-9a-f]{40})(" \}\})')
ENTRY = re.compile(r'(    url = "\{\{ \$base \}\}/(?P<path>[^"]+)"\n    checksum\.sha256 = ")[0-9a-f]{64}(")')

# Source file -> (upstream theme file, key paths copied from it); suffix selects parser.
COPIED: dict[str, tuple[str, tuple[tuple[str, ...], ...]]] = {
    "dot_config/ripgrep/config.tmpl": ("themes/ripgrep/fmind.ripgreprc", (("colors",),)),
    "dot_config/starship.toml": ("themes/starship/fmind.toml", (("palette",), ("palettes",))),
}

# Byte-for-byte raw copies kept identical to upstream at the pinned theme revision.
RAW_COPIES: dict[str, str] = {
    "dot_agents/typst/packages/local/fmind/0.1.0/fmind.typ": "themes/typst/fmind.typ",
}

Fetch = Callable[[str], bytes]
_PIN_ERRORS = (
    OSError,
    http.client.HTTPException,
    ValueError,
    subprocess.SubprocessError,
    tomllib.TOMLDecodeError,
)


def resolve_head(branch: str = "main") -> str:
    """Return the upstream branch commit without needing GitHub API credentials."""
    cmd = ["git", "ls-remote", REPOSITORY, f"refs/heads/{branch}"]
    # Fixed `git ls-remote` argv against constant REPOSITORY, shell=False.
    revision = subprocess.run(  # noqa: S603 # nosemgrep: dangerous-subprocess-use-audit
        cmd,
        check=True,
        stdin=subprocess.DEVNULL,
        capture_output=True,
        text=True,
        env={**os.environ, "GIT_TERMINAL_PROMPT": "0"},
        timeout=60,
    ).stdout.split("\t", 1)[0]
    if not re.fullmatch(r"[0-9a-f]{40}", revision):
        raise ValueError(f"cannot resolve {REPOSITORY} {branch}")
    return revision


_RETRY_STATUSES = frozenset({429, 500, 502, 503, 504})
_FETCH_ATTEMPTS = 3


def _retry_delay(attempt: int) -> float:
    return 0.25 * (2**attempt) + random.uniform(0.0, 0.15)  # noqa: S311 - non-crypto retry jitter


def _validate_https(url: str) -> urllib.parse.SplitResult:
    parsed = urllib.parse.urlsplit(url)
    if parsed.scheme != "https" or not parsed.hostname or parsed.username is not None or parsed.password is not None:
        raise ValueError(f"theme URL must use https without credentials: {url}")
    return parsed


class _HttpsRedirectHandler(urllib.request.HTTPRedirectHandler):
    max_redirections = 5

    def redirect_request(
        self,
        req: urllib.request.Request,
        fp: Any,
        code: int,
        msg: str,
        headers: Any,
        newurl: str,
    ) -> urllib.request.Request | None:
        _validate_https(newurl)
        return super().redirect_request(req, fp, code, msg, headers, newurl)


_OPENER = urllib.request.build_opener(urllib.request.ProxyHandler({}), _HttpsRedirectHandler())


def _read_bounded_response(response: Any, url: str) -> bytes:
    content = response.read(MAX_BYTES + 1)
    if len(content) > MAX_BYTES:
        raise ValueError(f"theme file exceeds {MAX_BYTES} bytes: {url}")
    remaining = getattr(response, "length", None)
    if isinstance(remaining, int) and remaining > 0:
        raise http.client.IncompleteRead(content, remaining)
    return content


def fetch(url: str) -> bytes:
    _validate_https(url)
    for attempt in range(_FETCH_ATTEMPTS):
        try:
            with _OPENER.open(url, timeout=30) as response:
                return _read_bounded_response(response, url)
        except urllib.error.HTTPError as error:
            with suppress(OSError):
                error.close()
            if error.code not in _RETRY_STATUSES or attempt + 1 >= _FETCH_ATTEMPTS:
                raise
        except http.client.HTTPException, OSError:
            if attempt + 1 >= _FETCH_ATTEMPTS:
                raise
        time.sleep(_retry_delay(attempt))
    raise AssertionError("unreachable")


def prefetch(revision: str, template: str, download: Fetch = fetch) -> Fetch:
    """Download every distinct upstream theme file for a revision concurrently."""
    if not (paths := [m.group("path") for m in ENTRY.finditer(template)]):
        return download
    raw = [
        RAW.format(revision=revision, path=p) for p in [*paths, *(u for u, _ in COPIED.values()), *RAW_COPIES.values()]
    ]
    urls = list(dict.fromkeys(raw))
    with ThreadPoolExecutor(max_workers=min(8, len(urls))) as executor:
        cache = dict(zip(urls, executor.map(download, urls), strict=True))
    return lambda url: cache[url] if url in cache else download(url)


def pin(template: str, revision: str, download: Fetch) -> str:
    """Rewrite the theme revision and every theme checksum for that revision."""
    if not BASE.search(template):
        raise ValueError("theme base URL with a pinned revision not found")
    if not ENTRY.search(template):
        raise ValueError("no checksummed theme entries found")
    pinned = BASE.sub(lambda m: m.group(1) + revision + m.group(3), template)

    def digest(m: re.Match[str]) -> str:
        return hashlib.sha256(download(RAW.format(revision=revision, path=m.group("path")))).hexdigest()

    return ENTRY.sub(lambda m: m.group(1) + digest(m) + m.group(3), pinned)


def parse(text: str, upstream: str) -> dict[str, Any]:
    """Parse a theme or native config in the upstream file's format."""
    match Path(upstream).suffix:
        case ".toml":
            return tomllib.loads(text)
        case ".ripgreprc":
            return {"colors": [line for line in text.splitlines() if line.startswith("--colors=")]}
    raise ValueError(f"unsupported theme format: {upstream}")


def render(path: Path) -> str:
    text = path.read_text(encoding="utf-8")
    if path.suffix != ".tmpl":
        return text
    cmd = ["chezmoi", "--source", ".", "execute-template"]
    # Static `chezmoi execute-template` argv, shell=False.
    return subprocess.run(cmd, cwd=ROOT, input=text, check=True, capture_output=True, text=True, timeout=30).stdout  # noqa: S603 # nosemgrep: dangerous-subprocess-use-audit


def dig(config: dict[str, Any], keys: tuple[str, ...]) -> Any:
    return functools.reduce(lambda cur, k: cur.get(k) if isinstance(cur, dict) else None, keys, config)


def stale_copies(revision: str, download: Fetch, read: Callable[[Path], str] = render) -> list[str]:
    """List copied theme blocks that differ from the upstream files at a revision."""
    stale: list[str] = []
    for source, (upstream, paths) in COPIED.items():
        theme = parse(download(RAW.format(revision=revision, path=upstream)).decode(), upstream)
        local = parse(read(ROOT / source), upstream)
        diffs = [k for k in paths if (exp := dig(theme, k)) is None or dig(local, k) != exp]
        stale.extend(f"{source}: {'.'.join(k)} differs from {upstream}" for k in diffs)
    return stale


def stale_raw_copies(revision: str, download: Fetch) -> list[str]:
    """List raw byte-for-byte theme copies that differ from upstream files at a revision."""
    return [
        f"{source}: differs from {upstream}"
        for source, upstream in RAW_COPIES.items()
        if download(RAW.format(revision=revision, path=upstream)) != (ROOT / source).read_bytes()
    ]


def main() -> int:
    """Advance the theme pin to upstream main, or verify a given revision."""
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False, suggest_on_error=True)
    parser.add_argument("--revision", help="commit SHA to pin instead of upstream main")
    if (rev := parser.parse_args().revision) is not None and not re.fullmatch(r"[0-9a-f]{40}", rev):
        parser.error("expected a full 40-character lowercase commit SHA")
    path = ROOT / ".chezmoiexternal.toml.tmpl"
    with sigterm_as_keyboard_interrupt():
        try:
            revision, template = rev or resolve_head(), path.read_text(encoding="utf-8")
            download = prefetch(revision, template)
            updated = pin(template, revision, download)
            if stale := [*stale_copies(revision, download), *stale_raw_copies(revision, download)]:
                joined = "".join(f"{line}\n" for line in stale)
                sys.stderr.write(f"{joined}Copy the upstream blocks from {revision}, then rerun.\n")
                return 1
            if updated != template:
                write_atomic_file(path, updated.encode("utf-8"), mode=0o644)
        except KeyboardInterrupt:
            return 130
        except _PIN_ERRORS as error:
            sys.stderr.write(f"Cannot pin fmind/theme: {error}\n")
            return 1
    sys.stdout.write(f"fmind/theme pinned to {revision}\n")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
