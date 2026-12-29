#!/usr/bin/env python3
# MISE description="Refresh generated guide index blocks in first-party SKILL.md files"
# MISE hide=true
"""Sync marked guide index blocks inside first-party SKILL.md files."""

from __future__ import annotations

import os
import re
import sys
import tempfile
from pathlib import Path

GUIDE_START = "<!-- guides:start -->"
GUIDE_END = "<!-- guides:end -->"
NAME_RE = re.compile(r"^name:\s*(.+?)\s*$", re.MULTILINE)
DESC_RE = re.compile(r"^description:\s*(.+?)\s*$", re.MULTILINE)


def _unquote(raw: str) -> str:
    val = raw.strip()
    if len(val) >= 2 and val[0] == val[-1] and val[0] in {'"', "'"}:
        inner = val[1:-1]
        if val[0] == '"':
            return inner.replace('\\"', '"').replace("\\\\", "\\")
        return inner.replace("''", "'")
    return val


def _parse_guide_meta(path: Path) -> tuple[str, str] | None:
    text = path.read_text(encoding="utf-8").lstrip("\ufeff").replace("\r\n", "\n")
    if not text.startswith("---\n"):
        return None
    header, sep, _ = text[4:].partition("\n---")
    if not sep:
        return None
    name_m = NAME_RE.search(header)
    desc_m = DESC_RE.search(header)
    if not name_m or not desc_m:
        return None
    name = _unquote(name_m.group(1))
    desc = _unquote(desc_m.group(1))
    if not name or not desc:
        return None
    return name, desc


def _list_guides(skill_dir: Path) -> list[tuple[Path, str, str]]:
    refs = skill_dir / "references"
    if not refs.is_dir() or refs.is_symlink():
        return []
    candidates: list[Path] = []
    for path in sorted(refs.rglob("*.md")):
        if path.is_symlink() or "templates" in path.relative_to(refs).parts[:-1]:
            continue
        text = path.read_text(encoding="utf-8").lstrip("\ufeff").replace("\r\n", "\n")
        header = text.partition("\n---")[0]
        if path.name == "GUIDE.md" or (text.startswith("---\n") and "\nname:" in header):
            candidates.append(path)
    out: list[tuple[Path, str, str]] = []
    for path in candidates:
        meta = _parse_guide_meta(path)
        if meta is None:
            raise ValueError(f"{path}: guide frontmatter requires non-empty name and description")
        out.append((path, meta[0], meta[1]))
    return out


def _atomic_write(path: Path, content: str) -> None:
    mode = path.stat().st_mode & 0o777
    fd, tmp_name = tempfile.mkstemp(dir=path.parent, prefix=f".{path.name}.")
    tmp_path = Path(tmp_name)
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as fh:
            fh.write(content)
        tmp_path.chmod(mode)
        tmp_path.replace(path)
    except Exception:
        tmp_path.unlink(missing_ok=True)
        raise


def _sync_skill(skill_md: Path) -> None:
    text = skill_md.read_text(encoding="utf-8")
    starts = text.count(GUIDE_START)
    ends = text.count(GUIDE_END)
    if starts == 0 and ends == 0:
        return
    if starts != 1 or ends != 1 or text.index(GUIDE_START) > text.index(GUIDE_END):
        raise ValueError(f"{skill_md}: malformed or inverted {GUIDE_START} / {GUIDE_END} markers")
    guides = _list_guides(skill_md.parent)
    lines = [GUIDE_START, ""]
    for path, name, desc in guides:
        rel = path.relative_to(skill_md.parent).as_posix()
        lines.append(f"- [{name}]({rel}): {desc}")
    lines.extend(["", GUIDE_END])
    before = text.split(GUIDE_START, 1)[0]
    after = text.split(GUIDE_END, 1)[1]
    updated = before + "\n".join(lines) + after
    if updated != text:
        _atomic_write(skill_md, updated)


def main() -> int:
    """Sync guide indexes across skills/ and .agents/skills/."""
    root = Path.cwd()
    errors: list[str] = []
    for catalog in (root / "skills", root / ".agents" / "skills"):
        if not catalog.is_dir():
            continue
        for entry in sorted(catalog.iterdir()):
            skill_md = entry / "SKILL.md"
            if not entry.is_dir() or entry.is_symlink() or not skill_md.is_file():
                continue
            try:
                _sync_skill(skill_md)
            except ValueError as exc:
                errors.append(str(exc))
    if errors:
        sys.stderr.write("\n".join(errors) + "\n")
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
