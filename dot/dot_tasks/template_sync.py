"""Sync and verify shared repo-core blocks across stack mise.toml starter templates."""

from __future__ import annotations

import stat
import tomllib
from collections.abc import Sequence
from pathlib import Path

REPO_CORE_TEMPLATE = "skills/mise/templates/repo-core.toml"
STARTER_MISE_TEMPLATES: tuple[str, ...] = (
    "skills/python/references/foundation/templates/mise.toml",
    "skills/infra/references/opentofu/templates/mise.toml",
    "skills/docs/references/site/templates/mise.toml",
)
SECTIONS: tuple[str, ...] = ("settings", "tools", "tasks")


def _markers(section: str) -> tuple[str, str]:
    return f"# repo-core:{section}:start", f"# repo-core:{section}:end"


def _read_template(path: Path, rel: str) -> tuple[str | None, int, list[str]]:
    try:
        st = path.lstat()
    except OSError as error:
        return None, 0o644, [f"{rel}: cannot read template: {error}"]
    if stat.S_ISLNK(st.st_mode):
        return None, 0o644, [f"{rel}: symbolic link is not allowed"]
    try:
        return path.read_text(encoding="utf-8"), stat.S_IMODE(st.st_mode), []
    except (OSError, UnicodeDecodeError) as error:
        kind = "is not UTF-8" if isinstance(error, UnicodeDecodeError) else f"cannot read template: {error}"
        return None, 0o644, [f"{rel}: {kind}"]


def _locate_block(lines: list[str], section: str, rel: str) -> tuple[tuple[int, int] | None, str | None]:
    start, end = _markers(section)
    starts = [i for i, line in enumerate(lines) if line == start]
    ends = [i for i, line in enumerate(lines) if line == end]
    if len(starts) != 1 or len(ends) != 1 or starts[0] >= ends[0]:
        return None, f"{rel}: malformed or missing {start} / {end} markers"
    return (starts[0], ends[0]), None


def _load_core_blocks(root: Path) -> tuple[dict[str, list[str]] | None, list[str]]:
    core_path = root / REPO_CORE_TEMPLATE
    text, _, errors = _read_template(core_path, REPO_CORE_TEMPLATE)
    if text is None or errors:
        return None, errors
    try:
        tomllib.loads(text)
    except tomllib.TOMLDecodeError as error:
        return None, [f"{REPO_CORE_TEMPLATE}: invalid TOML: {error}"]
    lines = text.splitlines()
    blocks: dict[str, list[str]] = {}
    for section in SECTIONS:
        span, err = _locate_block(lines, section, REPO_CORE_TEMPLATE)
        if err is not None or span is None:
            errors.append(err or f"{REPO_CORE_TEMPLATE}: missing {section} block")
            continue
        blocks[section] = lines[span[0] : span[1] + 1]
    return (None, errors) if errors else (blocks, [])


def _has_any_template(root: Path, starters: Sequence[str]) -> bool:
    return any((root / rel).exists() or (root / rel).is_symlink() for rel in (REPO_CORE_TEMPLATE, *starters))


def _apply_blocks(text: str, blocks: dict[str, list[str]], rel: str) -> tuple[str | None, list[str]]:
    lines = text.splitlines()
    errors: list[str] = []
    for section in SECTIONS:
        span, err = _locate_block(lines, section, rel)
        if err is not None or span is None:
            errors.append(err or f"{rel}: missing {section} block")
            continue
        lines[span[0] : span[1] + 1] = blocks[section]
    if errors:
        return None, errors
    rendered = "\n".join(lines) + "\n"
    try:
        tomllib.loads(rendered)
    except tomllib.TOMLDecodeError as error:
        return None, [f"{rel}: invalid TOML after sync: {error}"]
    return rendered, []


def starter_template_findings(root: Path, *, starters: Sequence[str] = STARTER_MISE_TEMPLATES) -> list[str]:
    """Verify every stack mise.toml starter matches repo-core.toml marked blocks."""
    if not _has_any_template(root, starters):
        return []
    blocks, errors = _load_core_blocks(root)
    if blocks is None:
        return errors
    findings: list[str] = []
    for rel in starters:
        text, _, read_errors = _read_template(root / rel, rel)
        if text is None or read_errors:
            findings.extend(read_errors)
            continue
        try:
            tomllib.loads(text)
        except tomllib.TOMLDecodeError as error:
            findings.append(f"{rel}: invalid TOML: {error}")
            continue
        lines = text.splitlines()
        for section in SECTIONS:
            span, err = _locate_block(lines, section, rel)
            if err is not None or span is None:
                findings.append(err or f"{rel}: missing {section} block")
            elif lines[span[0] : span[1] + 1] != blocks[section]:
                findings.append(f"{rel}: stale repo-core {section} block; run mise run format:skills")
    return findings


def plan_starter_sync(
    root: Path, *, starters: Sequence[str] = STARTER_MISE_TEMPLATES
) -> tuple[list[tuple[Path, str, int, str]], list[str]]:
    """Compute starter template updates without mutating disk; fail closed on any error."""
    if not _has_any_template(root, starters):
        return [], []
    blocks, errors = _load_core_blocks(root)
    if blocks is None:
        return [], errors
    updates: list[tuple[Path, str, int, str]] = []
    for rel in starters:
        path = root / rel
        text, mode, read_errors = _read_template(path, rel)
        if text is None or read_errors:
            errors.extend(read_errors)
            continue
        rendered, apply_errors = _apply_blocks(text, blocks, rel)
        if apply_errors or rendered is None:
            errors.extend(apply_errors)
            continue
        if rendered != text:
            updates.append((path, rendered, mode, rel))
    return ([] if errors else updates), errors
