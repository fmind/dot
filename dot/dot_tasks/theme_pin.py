"""Pin fmind/theme externals to one upstream commit with per-file and archive checksums."""

from __future__ import annotations

import argparse
import functools
import hashlib
import os
import re
import subprocess
import sys
import tempfile
import tomllib
import urllib.error
import urllib.request
from collections.abc import Callable, Generator
from contextlib import contextmanager
from pathlib import Path
from typing import Any

from dot_tasks import ROOT
from fmind_dot.private_files import write_atomic_file
from fmind_dot.process import sigterm_as_keyboard_interrupt

REPOSITORY = "https://github.com/fmind/theme"
REV = re.compile(r'(\{\{ \$rev := ")([0-9a-f]{40})(" \}\})')
ARCHIVE_ENTRY = re.compile(
    r'(    url = "https://github\.com/fmind/theme/archive/\{\{ \$rev \}\}\.tar\.gz"\n    checksum\.sha256 = ")[0-9a-f]{64}(")'
)
ENTRY = re.compile(r'(    url = "\{\{ \$base \}\}/(?P<path>[^"]+)"\n    checksum\.sha256 = ")[0-9a-f]{64}(")')

# Source file -> (upstream theme file, key paths copied from it); suffix selects parser.
COPIED: dict[str, tuple[str, tuple[tuple[str, ...], ...]]] = {
    "dot_config/ripgrep/config.tmpl": ("themes/ripgrep/fmind.ripgreprc", (("colors",),)),
    "dot_config/starship.toml": ("themes/starship/fmind.toml", (("palette",), ("palettes",))),
}

# Byte-for-byte raw copies synced automatically to upstream at the pinned theme revision.
RAW_COPIES: dict[str, str] = {
    "dot_agents/typst/packages/local/fmind/0.1.0/fmind.typ": "themes/typst/fmind.typ",
}

ReadUpstream = Callable[[str], bytes]
ArchiveDigest = Callable[[str], str]
_MAX_ARCHIVE_BYTES = 64 * 1024 * 1024
_PIN_ERRORS = (OSError, ValueError, subprocess.SubprocessError, tomllib.TOMLDecodeError, urllib.error.URLError)


def _git(args: list[str], *, cwd: Path | None = None) -> str:
    # Fixed `git` argv against constant REPOSITORY / validated 40-char SHA, shell=False.
    return subprocess.run(  # nosemgrep: dangerous-subprocess-use-audit
        ["git", *args],  # noqa: S607
        cwd=cwd,
        check=True,
        stdin=subprocess.DEVNULL,
        capture_output=True,
        text=True,
        env={**os.environ, "GIT_TERMINAL_PROMPT": "0"},
        timeout=60,
    ).stdout.strip()


@contextmanager
def checkout_theme(revision: str | None = None, branch: str = "main") -> Generator[tuple[str, ReadUpstream]]:
    """Shallow-clone fmind/theme (HEAD or exact 40-char SHA) and yield (sha, reader)."""
    with tempfile.TemporaryDirectory(prefix="dot-theme-pin-") as tmp:
        repo = Path(tmp) / "theme"
        if revision is None:
            _git(["clone", "--quiet", "--depth", "1", "--branch", branch, REPOSITORY, str(repo)])
        else:
            repo.mkdir()
            _git(["init", "-q"], cwd=repo)
            _git(["fetch", "--quiet", "--depth", "1", REPOSITORY, revision], cwd=repo)
            _git(["checkout", "--quiet", "--detach", "FETCH_HEAD"], cwd=repo)
        sha = _git(["rev-parse", "HEAD"], cwd=repo)
        if not re.fullmatch(r"[0-9a-f]{40}", sha):
            raise ValueError(f"cannot resolve {REPOSITORY} {revision or branch}")
        root = repo.resolve()

        def read_upstream(rel: str) -> bytes:
            target = (root / rel).resolve()
            if not target.is_relative_to(root) or not target.is_file():
                raise FileNotFoundError(f"upstream theme file missing: {rel}")
            return target.read_bytes()

        yield sha, read_upstream


def fetch_archive_sha256(revision: str) -> str:
    """Download the GitHub commit tarball for revision and return its SHA-256 hex digest."""
    if not re.fullmatch(r"[0-9a-f]{40}", revision):
        raise ValueError(f"invalid theme revision: {revision}")
    url = f"{REPOSITORY}/archive/{revision}.tar.gz"
    if not url.startswith("https://"):
        raise ValueError(f"refusing non-HTTPS archive URL: {url}")
    digest = hashlib.sha256()
    total = 0
    with urllib.request.urlopen(url, timeout=60) as response:  # noqa: S310
        if not str(response.url).startswith("https://"):
            raise ValueError(f"unexpected archive redirect scheme: {response.url}")
        while chunk := response.read(65536):
            total += len(chunk)
            if total > _MAX_ARCHIVE_BYTES:
                raise ValueError(f"theme archive exceeds {_MAX_ARCHIVE_BYTES} bytes")
            digest.update(chunk)
    return digest.hexdigest()


def pin(
    template: str,
    revision: str,
    read_upstream: ReadUpstream,
    archive_sha256: ArchiveDigest | None = None,
) -> str:
    """Rewrite the theme revision and every theme checksum for that revision."""
    if not REV.search(template):
        raise ValueError("theme revision variable not found")
    has_archive = ARCHIVE_ENTRY.search(template) is not None
    has_entries = ENTRY.search(template) is not None
    if not has_archive and not has_entries:
        raise ValueError("no checksummed theme entries found")
    pinned = REV.sub(lambda m: m.group(1) + revision + m.group(3), template)
    if has_archive:
        fetcher = fetch_archive_sha256 if archive_sha256 is None else archive_sha256
        archive_digest = fetcher(revision)
        pinned = ARCHIVE_ENTRY.sub(lambda m: m.group(1) + archive_digest + m.group(2), pinned)
    return ENTRY.sub(
        lambda m: m.group(1) + hashlib.sha256(read_upstream(m.group("path"))).hexdigest() + m.group(3),
        pinned,
    )


def parse(text: str, upstream: str) -> dict[str, Any]:
    """Parse a theme or native config in the upstream file's format."""
    match Path(upstream).suffix:
        case ".toml":
            return tomllib.loads(text)
        case ".ripgreprc":
            return {"colors": [line for line in text.splitlines() if line.startswith("--colors=")]}
        case _:
            raise ValueError(f"unsupported theme format: {upstream}")


def render(path: Path) -> str:
    """Read a plain source file or render a `.tmpl` file through `chezmoi execute-template`."""
    text = path.read_text(encoding="utf-8")
    if path.suffix != ".tmpl":
        return text
    cmd = ["chezmoi", "--source", ".", "execute-template"]
    # Static `chezmoi execute-template` argv, shell=False.
    return subprocess.run(
        cmd, cwd=ROOT, input=text, check=True, capture_output=True, text=True, timeout=30
    ).stdout  # nosemgrep: dangerous-subprocess-use-audit


def dig(config: dict[str, Any], keys: tuple[str, ...]) -> Any:
    """Traverse a nested mapping by key tuple, returning None if any segment is missing."""
    return functools.reduce(lambda cur, k: cur.get(k) if isinstance(cur, dict) else None, keys, config)


def stale_copies(read_upstream: ReadUpstream, read: Callable[[Path], str] = render) -> list[str]:
    """List copied theme blocks that differ from the upstream files."""
    stale: list[str] = []
    for source, (upstream, paths) in COPIED.items():
        theme = parse(read_upstream(upstream).decode(), upstream)
        local = parse(read(ROOT / source), upstream)
        diffs = [k for k in paths if (exp := dig(theme, k)) is None or dig(local, k) != exp]
        stale.extend(f"{source}: {'.'.join(k)} differs from {upstream}" for k in diffs)
    return stale


def sync_raw_copies(read_upstream: ReadUpstream) -> list[str]:
    """Atomically sync byte-for-byte theme copies that differ from upstream files."""
    synced: list[str] = []
    for source, upstream in RAW_COPIES.items():
        expected = read_upstream(upstream)
        target = ROOT / source
        if not target.is_file() or target.read_bytes() != expected:
            target.parent.mkdir(parents=True, exist_ok=True)
            write_atomic_file(target, expected, mode=0o644)
            synced.append(source)
    return synced


def main() -> int:
    """Advance the theme pin to upstream main, or verify a given revision."""
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False, suggest_on_error=True)
    parser.add_argument("--revision", help="commit SHA to pin instead of upstream main")
    if (rev := parser.parse_args().revision) is not None and not re.fullmatch(r"[0-9a-f]{40}", rev):
        parser.error("expected a full 40-character lowercase commit SHA")
    path = ROOT / ".chezmoiexternal.toml.tmpl"
    with sigterm_as_keyboard_interrupt():
        try:
            template = path.read_text(encoding="utf-8")
            with checkout_theme(rev) as (revision, read_upstream):
                if stale := stale_copies(read_upstream):
                    joined = "".join(f"{line}\n" for line in stale)
                    sys.stderr.write(f"{joined}Copy the upstream blocks from {revision}, then rerun.\n")
                    return 1
                updated = pin(template, revision, read_upstream)
                synced = sync_raw_copies(read_upstream)
            if updated != template:
                write_atomic_file(path, updated.encode("utf-8"), mode=0o644)
        except KeyboardInterrupt:
            return 130
        except _PIN_ERRORS as error:
            sys.stderr.write(f"Cannot pin fmind/theme: {error}\n")
            return 1
    for source in synced:
        sys.stdout.write(f"synced {source}\n")
    sys.stdout.write(f"fmind/theme pinned to {revision}\n")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
