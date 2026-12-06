"""Pin fmind/theme externals to one upstream commit with per-file checksums."""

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
from collections.abc import Callable, Generator
from contextlib import contextmanager
from pathlib import Path
from typing import Any

from dot_tasks import ROOT
from fmind_dot.private_files import write_atomic_file
from fmind_dot.process import sigterm_as_keyboard_interrupt

REPOSITORY = "https://github.com/fmind/theme"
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

ReadUpstream = Callable[[str], bytes]
_PIN_ERRORS = (OSError, ValueError, subprocess.SubprocessError, tomllib.TOMLDecodeError)


def _git(args: list[str], *, cwd: Path | None = None) -> str:
    # Fixed `git` argv against constant REPOSITORY / validated 40-char SHA, shell=False.
    return subprocess.run(  # noqa: S603 # nosemgrep: dangerous-subprocess-use-audit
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


def pin(template: str, revision: str, read_upstream: ReadUpstream) -> str:
    """Rewrite the theme revision and every theme checksum for that revision."""
    if not BASE.search(template):
        raise ValueError("theme base URL with a pinned revision not found")
    if not ENTRY.search(template):
        raise ValueError("no checksummed theme entries found")
    pinned = BASE.sub(lambda m: m.group(1) + revision + m.group(3), template)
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


def stale_copies(read_upstream: ReadUpstream, read: Callable[[Path], str] = render) -> list[str]:
    """List copied theme blocks that differ from the upstream files."""
    stale: list[str] = []
    for source, (upstream, paths) in COPIED.items():
        theme = parse(read_upstream(upstream).decode(), upstream)
        local = parse(read(ROOT / source), upstream)
        diffs = [k for k in paths if (exp := dig(theme, k)) is None or dig(local, k) != exp]
        stale.extend(f"{source}: {'.'.join(k)} differs from {upstream}" for k in diffs)
    return stale


def stale_raw_copies(read_upstream: ReadUpstream) -> list[str]:
    """List raw byte-for-byte theme copies that differ from upstream files."""
    return [
        f"{source}: differs from {upstream}"
        for source, upstream in RAW_COPIES.items()
        if read_upstream(upstream) != (ROOT / source).read_bytes()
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
            template = path.read_text(encoding="utf-8")
            with checkout_theme(rev) as (revision, read_upstream):
                updated = pin(template, revision, read_upstream)
                if stale := [*stale_copies(read_upstream), *stale_raw_copies(read_upstream)]:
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
