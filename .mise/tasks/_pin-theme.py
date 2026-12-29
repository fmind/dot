#!/usr/bin/env python3
# MISE description="Advance the fmind/theme release pin and archive checksum in .chezmoiexternal.toml.tmpl"
# MISE hide=true
"""Advance .chezmoiexternal.toml.tmpl to the latest fmind/theme release tag and SHA-256 checksum."""

from __future__ import annotations

import argparse
import hashlib
import os
import re
import shutil
import subprocess
import sys
import tempfile
import tomllib
import urllib.parse
import urllib.request
from pathlib import Path
from typing import Any, override

THEME_REPO = "https://github.com/fmind/theme"
MAX_ARCHIVE_BYTES = 64 * 1024 * 1024
ALLOWED_HOSTS = frozenset({"github.com", "codeload.github.com"})
SHA40_RE = re.compile(r"^[0-9a-f]{40}$")
SEMVER_RE = re.compile(r"^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$")
THEME_REV_RE = re.compile(r'(\{\{ \$rev := ")([0-9a-f]{40})(" \}\})')
ARCHIVE_RE = re.compile(
    r'(    url = "'
    + re.escape(THEME_REPO)
    + r'/archive/\{\{ \$rev \}\}\.tar\.gz"\n    checksum\.sha256 = ")[0-9a-f]{64}(")'
)
COPIED_THEMES = (
    ("dot_config/ripgrep/config.tmpl", "themes/ripgrep/fmind.ripgreprc", (("colors",),)),
    ("dot_config/starship.toml", "themes/starship/fmind.toml", (("palette",), ("palettes",))),
)


class _SafeRedirectHandler(urllib.request.HTTPRedirectHandler):
    @override
    def redirect_request(
        self,
        req: urllib.request.Request,
        fp: Any,
        code: int,
        msg: str,
        headers: Any,
        newurl: str,
    ) -> urllib.request.Request | None:
        parsed = urllib.parse.urlparse(newurl)
        if parsed.scheme != "https" or (parsed.hostname or "").lower() not in ALLOWED_HOSTS:
            raise ValueError(f"unexpected archive redirect target: {newurl}")
        return super().redirect_request(req, fp, code, msg, headers, newurl)


def _git_env() -> dict[str, str]:
    scrub = {
        "GIT_DIR",
        "GIT_WORK_TREE",
        "GIT_INDEX_FILE",
        "GIT_COMMON_DIR",
        "GIT_OBJECT_DIRECTORY",
        "GIT_ALTERNATE_OBJECT_DIRECTORIES",
    }
    env = {k: v for k, v in os.environ.items() if k not in scrub}
    env["GIT_TERMINAL_PROMPT"] = "0"
    return env


def _resolve_bin(name: str) -> str:
    found = shutil.which(name)
    if not found:
        raise RuntimeError(f"{name} not found on PATH")
    return found


def _run_git(args: list[str], cwd: Path | None = None) -> str:
    res = subprocess.run(
        [_resolve_bin("git"), *args],
        cwd=cwd,
        env=_git_env(),
        capture_output=True,
        text=True,
        timeout=60,
        check=False,
    )
    if res.returncode != 0:
        raise RuntimeError(f"git {' '.join(args)} failed: {(res.stderr or res.stdout).strip()}")
    return res.stdout.strip()


def _resolve_tag(wanted: str) -> tuple[str, str]:
    tags: dict[str, tuple[str, bool, tuple[int, int, int]]] = {}
    for raw in _run_git(["ls-remote", "--tags", THEME_REPO]).splitlines():
        if "\t" not in raw:
            continue
        sha, ref = raw.strip().split("\t", 1)
        if not SHA40_RE.match(sha) or not ref.startswith("refs/tags/"):
            continue
        name = ref.removeprefix("refs/tags/")
        peeled = name.endswith("^{}")
        name = name.removesuffix("^{}")
        match = SEMVER_RE.match(name)
        if not match:
            continue
        ver = (int(match.group(1)), int(match.group(2)), int(match.group(3)))
        prev = tags.get(name)
        if prev is None or peeled or not prev[1]:
            tags[name] = (sha, peeled, ver)
    if wanted:
        if wanted not in tags:
            raise ValueError(f"release tag {wanted} not found in {THEME_REPO}")
        return wanted, tags[wanted][0]
    if not tags:
        raise ValueError(f"no vX.Y.Z release tags found in {THEME_REPO}")
    best = max(tags.items(), key=lambda item: item[1][2])
    return best[0], best[1][0]


def _parse_theme(text: str, upstream: str) -> dict[str, Any]:
    if upstream.endswith(".toml"):
        return tomllib.loads(text)
    if upstream.endswith(".ripgreprc"):
        return {"colors": [line for line in text.splitlines() if line.startswith("--colors=")]}
    raise ValueError(f"unsupported theme format: {upstream}")


def _dig(mapping: dict[str, Any], keys: tuple[str, ...]) -> tuple[Any, bool]:
    cur: Any = mapping
    for key in keys:
        if not isinstance(cur, dict) or key not in cur:
            return None, False
        cur = cur[key]
    return cur, True


def _parse_agents_includes(tmpl: str) -> list[str]:
    in_agents = False
    in_include = False
    found: list[str] = []
    for raw in tmpl.splitlines():
        line = raw.strip()
        if not line or line.startswith("#"):
            continue
        if line.startswith("[") and line.endswith("]"):
            in_agents = line == '[".agents"]'
            in_include = False
            continue
        if not in_agents:
            continue
        if not in_include:
            in_include = line.startswith("include = [")
            continue
        if line.startswith("]"):
            break
        entry = line.rstrip(",").strip()
        if len(entry) < 2 or entry[0] != '"' or entry[-1] != '"':
            raise ValueError(f"invalid .agents include entry: {line}")
        val = entry[1:-1]
        if "{" not in val and val.startswith("*/"):
            found.append(val.removeprefix("*/"))
    return found


def _verify_external_includes(tmpl: str, repo_dir: Path) -> None:
    found = _parse_agents_includes(tmpl)
    if not found:
        raise ValueError("no concrete .agents include entries found")
    for rel in found:
        if not (repo_dir / rel).exists():
            raise ValueError(f"external theme include missing upstream: {rel}")


def _render_template(root: Path, text: str) -> str:
    chezmoi_bin = _resolve_bin("chezmoi")
    with tempfile.TemporaryDirectory(prefix="dot-theme-render-") as tmp:
        cfg = Path(tmp) / "chezmoi.toml"
        state = Path(tmp) / "state.boltdb"
        init = subprocess.run(
            [
                chezmoi_bin,
                "init",
                "--source",
                ".",
                "--config-path",
                str(cfg),
                "--persistent-state",
                str(state),
                "--promptDefaults",
            ],
            cwd=root,
            capture_output=True,
            text=True,
            timeout=60,
            check=False,
        )
        if init.returncode != 0:
            raise RuntimeError(f"chezmoi init failed: {init.stderr.strip()}")
        res = subprocess.run(
            [chezmoi_bin, "--source", ".", "--config", str(cfg), "--persistent-state", str(state), "execute-template"],
            cwd=root,
            input=text,
            capture_output=True,
            text=True,
            timeout=30,
            check=False,
        )
        if res.returncode != 0:
            raise RuntimeError(f"chezmoi execute-template failed: {res.stderr.strip()}")
        return res.stdout


def _check_copied_blocks(root: Path, repo_dir: Path) -> list[str]:
    stale: list[str] = []
    for source_rel, upstream_rel, paths in COPIED_THEMES:
        up_path = repo_dir / upstream_rel
        if not up_path.is_file():
            raise ValueError(f"upstream theme file missing: {upstream_rel}")
        up_map = _parse_theme(up_path.read_text(encoding="utf-8"), upstream_rel)
        local_text = (root / source_rel).read_text(encoding="utf-8")
        if source_rel.endswith(".tmpl"):
            local_text = _render_template(root, local_text)
        local_map = _parse_theme(local_text, upstream_rel)
        for keys in paths:
            exp, ok = _dig(up_map, keys)
            got, _ = _dig(local_map, keys)
            if not ok or got != exp:
                stale.append(f"{source_rel}: {'.'.join(keys)} differs from {upstream_rel}")
    return stale


def _fetch_archive_sha256(revision: str) -> str:
    url = f"{THEME_REPO}/archive/{revision}.tar.gz"
    opener = urllib.request.build_opener(_SafeRedirectHandler)
    hasher = hashlib.sha256()
    total = 0
    with opener.open(urllib.request.Request(url), timeout=60) as resp:  # noqa: S310 - scheme/host restricted above
        while chunk := resp.read(65536):
            total += len(chunk)
            if total > MAX_ARCHIVE_BYTES:
                raise ValueError(f"theme archive exceeds {MAX_ARCHIVE_BYTES} bytes")
            hasher.update(chunk)
    return hasher.hexdigest()


def _atomic_write(path: Path, content: str) -> None:
    fd, tmp_name = tempfile.mkstemp(dir=path.parent, prefix=f".{path.name}.")
    tmp_path = Path(tmp_name)
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as fh:
            fh.write(content)
        tmp_path.chmod(0o644)
        tmp_path.replace(path)
    except Exception:
        tmp_path.unlink(missing_ok=True)
        raise


def main(argv: list[str] | None = None) -> int:
    """Resolve fmind/theme release pin, verify copied blocks, and update .chezmoiexternal.toml.tmpl."""
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--revision", default="", help="Commit SHA or vX.Y.Z tag instead of latest release")
    args = parser.parse_args(argv)
    rev = args.revision.strip()
    if rev and not SHA40_RE.match(rev) and not SEMVER_RE.match(rev):
        sys.stderr.write("expected a 40-char lowercase commit SHA or vX.Y.Z release tag\n")
        return 2

    root = Path.cwd()
    ext_path = root / ".chezmoiexternal.toml.tmpl"
    try:
        tmpl = ext_path.read_text(encoding="utf-8")
        if not THEME_REV_RE.search(tmpl) or not ARCHIVE_RE.search(tmpl):
            raise ValueError("missing theme revision or checksum entry in .chezmoiexternal.toml.tmpl")
        if not rev or SEMVER_RE.match(rev):
            tag, target_rev = _resolve_tag(rev)
            label = f"{tag} ({target_rev})"
        else:
            target_rev = rev
            label = rev
        with tempfile.TemporaryDirectory(prefix="dot-theme-pin-") as tmp:
            repo_dir = Path(tmp) / "theme"
            repo_dir.mkdir()
            _run_git(["init", "-q"], repo_dir)
            _run_git(["fetch", "--quiet", "--depth", "1", THEME_REPO, target_rev], repo_dir)
            _run_git(["checkout", "--quiet", "--detach", "FETCH_HEAD"], repo_dir)
            sha = _run_git(["rev-parse", "HEAD"], repo_dir)
            if not SHA40_RE.match(sha) or (SHA40_RE.match(target_rev) and sha != target_rev):
                raise ValueError(f"checked out {sha} does not match requested {target_rev}")
            _verify_external_includes(tmpl, repo_dir)
            if stale := _check_copied_blocks(root, repo_dir):
                sys.stderr.write("\n".join(stale) + f"\nCopy upstream blocks from {sha}, then rerun.\n")
                return 1
        digest = _fetch_archive_sha256(sha)
        updated = THEME_REV_RE.sub(rf"\g<1>{sha}\g<3>", tmpl)
        updated = ARCHIVE_RE.sub(rf"\g<1>{digest}\g<2>", updated)
        if updated != tmpl:
            _atomic_write(ext_path, updated)
        sys.stdout.write(f"fmind/theme pinned to {label}\n")
    except (OSError, RuntimeError, ValueError) as exc:
        sys.stderr.write(f"pin-theme: {exc}\n")
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
