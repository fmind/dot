"""Read-only complexity metrics and smell scanners for `dot audit`."""

from __future__ import annotations

import os
import re
import stat
from collections.abc import Iterator
from dataclasses import asdict, dataclass
from pathlib import Path
from typing import Any

from fmind_dot.context_discovery import MAX_INPUT_BYTES, estimated_tokens
from fmind_dot.errors import DotError
from fmind_dot.process import Runner

_GIT_TIMEOUT_SECONDS = 15.0
_FENCE_RE = re.compile(r"^\s*(`{3,}|~{3,})")
_LIST_ITEM_RE = re.compile(r"^(?:[-*]|\d+\.)\s+")
_MD_LINK_RE = re.compile(r"\[([^\]]+)\]\([^)]+\)")

_SOURCE_EXTENSIONS: frozenset[str] = frozenset(
    {
        ".bash",
        ".c",
        ".cc",
        ".cjs",
        ".cpp",
        ".fish",
        ".go",
        ".h",
        ".hpp",
        ".java",
        ".js",
        ".jsx",
        ".kt",
        ".lua",
        ".mjs",
        ".py",
        ".rb",
        ".rs",
        ".sh",
        ".sql",
        ".swift",
        ".tf",
        ".ts",
        ".tsx",
    }
)
_SKIP_SOURCE_DIRS: frozenset[str] = frozenset(
    {
        "__pycache__",
        "build",
        "dist",
        "fixtures",
        "generated",
        "htmlcov",
        "migrations",
        "node_modules",
        "site",
        "staticfiles",
        "target",
        "templates",
        "test",
        "tests",
        "third_party",
        "vendor",
        "venv",
    }
)


def _is_test_file(name: str) -> bool:
    low = name.lower()
    stem = Path(low).stem
    return (
        low == "conftest.py" or stem.startswith("test_") or stem.endswith("_test") or ".test." in low or ".spec." in low
    )


@dataclass(frozen=True, slots=True)
class FileLoc:
    path: str
    loc: int


@dataclass(frozen=True, slots=True)
class DocTokens:
    path: str
    tokens: int


@dataclass(frozen=True, slots=True)
class BulletSmell:
    path: str
    count: int
    max_words: int
    max_chars: int
    first_line: int


@dataclass(frozen=True, slots=True)
class RepoMetrics:
    agents_tokens: int | None
    skills: int
    max_skill_tokens: int
    max_skill_path: str | None
    supagents: int
    max_supagent_tokens: int
    max_supagent_path: str | None
    workflows: int
    source_files: int
    source_loc: int
    large_files: tuple[FileLoc, ...]

    def to_dict(self) -> dict[str, Any]:
        return {
            "agents_tokens": self.agents_tokens,
            "skills": self.skills,
            "max_skill_tokens": self.max_skill_tokens,
            "max_skill_path": self.max_skill_path,
            "supagents": self.supagents,
            "max_supagent_tokens": self.max_supagent_tokens,
            "max_supagent_path": self.max_supagent_path,
            "workflows": self.workflows,
            "source_files": self.source_files,
            "source_loc": self.source_loc,
            "large_files": [asdict(item) for item in self.large_files],
        }


@dataclass(frozen=True, slots=True)
class SmellScan:
    metrics: RepoMetrics
    oversized_skills: tuple[DocTokens, ...]
    oversized_supagents: tuple[DocTokens, ...]
    dense_bullets: tuple[BulletSmell, ...]


def read_bounded_utf8(path: Path) -> tuple[bool, str | None, str | None]:
    """Read a repo file fail-closed on symlinks, non-regular entries, or files over MAX_INPUT_BYTES."""
    if not path.exists(follow_symlinks=False):
        return False, None, None
    if path.is_symlink() or not path.is_file():
        return True, None, "symlink or non-regular file"
    flags = os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0) | getattr(os, "O_NONBLOCK", 0)
    try:
        fd = os.open(path, flags)
        with os.fdopen(fd, "rb") as stream:
            if not stat.S_ISREG(os.fstat(stream.fileno()).st_mode):
                return True, None, "symlink or non-regular file"
            raw = stream.read(MAX_INPUT_BYTES + 1)
        if len(raw) > MAX_INPUT_BYTES:
            return True, None, f"exceeds {MAX_INPUT_BYTES:,} bytes"
        return True, raw.decode("utf-8"), None
    except (OSError, UnicodeDecodeError) as error:
        return True, None, str(error)


_SHEBANG_SCRIPT_RE = re.compile(
    rb"^#!\s*(?:/usr/bin/env(?:\s+-S)?\s+|\S*/)(?:python(?:\d+(?:\.\d+)*)?|uv\s+run|sh|bash|zsh|fish)\b"
)


def _has_script_shebang(path: Path) -> bool:
    flags = os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0) | getattr(os, "O_NONBLOCK", 0)
    try:
        fd = os.open(path, flags)
        with os.fdopen(fd, "rb") as stream:
            if not stat.S_ISREG(os.fstat(stream.fileno()).st_mode):
                return False
            first_line = stream.readline(160)
    except OSError:
        return False
    return _SHEBANG_SCRIPT_RE.match(first_line) is not None


def _is_source_candidate(path: Path, rel: Path) -> bool:
    if _is_test_file(rel.name):
        return False
    if rel.suffix.lower() in _SOURCE_EXTENSIONS:
        return True
    return rel.suffix == "" and _has_script_shebang(path)


def _git_visible_files(repo: Path, *, runner: Runner | None = None) -> frozenset[str] | None:
    """Return POSIX relative paths of tracked and non-ignored untracked files, or None on fallback."""
    if not (repo / ".git").exists(follow_symlinks=False):
        return None
    try:
        resolved = repo.resolve()
        env = {"LC_ALL": "C"}
        if resolved.parent != resolved:
            env["GIT_CEILING_DIRECTORIES"] = str(resolved.parent)
        res = (runner or Runner()).run(
            ["git", "-C", str(resolved), "ls-files", "--cached", "--others", "--exclude-standard", "-z"],
            env=env,
            timeout=_GIT_TIMEOUT_SECONDS,
            check=False,
        )
    except DotError, OSError:
        return None
    if res.returncode != 0:
        return None
    return frozenset(item for item in res.stdout.split("\0") if item)


def _next_fence_state(line: str, fence_char: str, fence_len: int) -> tuple[str, int, bool]:
    match = _FENCE_RE.match(line)
    if not fence_char:
        if match is not None:
            marker = match.group(1)
            if not (marker[0] == "`" and "`" in line[match.end() :]):
                return marker[0], len(marker), True
        return "", 0, False
    if match is not None:
        marker = match.group(1)
        if marker[0] == fence_char and len(marker) >= fence_len and line[match.end() :].strip() == "":
            return "", 0, True
    return fence_char, fence_len, True


def long_bullets(text: str, max_words: int, *, max_chars: int | None = None) -> list[tuple[int, int, int]]:
    """Return `(lineno, words, visible_chars)` for dense list items outside frontmatter and fences."""
    hits: list[tuple[int, int, int]] = []
    lines = text.splitlines()
    start_idx = 0
    if lines and lines[0].strip() == "---":
        closing = next((i for i in range(1, len(lines)) if lines[i].strip() == "---"), None)
        if closing is not None:
            start_idx = closing + 1
    fence_char, fence_len = "", 0
    for lineno, line in enumerate(lines[start_idx:], start_idx + 1):
        fence_char, fence_len, inside_fence = _next_fence_state(line, fence_char, fence_len)
        if inside_fence:
            continue
        stripped = line.lstrip()
        if _LIST_ITEM_RE.match(stripped):
            visible = _MD_LINK_RE.sub(r"\1", stripped)
            words, chars = len(visible.split()), len(visible)
            if words > max_words or (max_chars is not None and chars > max_chars):
                hits.append((lineno, words, chars))
    return hits


def _bullet_smell(rel: str, text: str, max_words: int, max_chars: int | None = None) -> BulletSmell | None:
    if not (hits := long_bullets(text, max_words, max_chars=max_chars)):
        return None
    worst_line, worst_words, worst_chars = max(
        hits, key=lambda item: max(item[1] / max_words, (item[2] / max_chars) if max_chars else 0.0)
    )
    return BulletSmell(rel, len(hits), worst_words, worst_chars, worst_line)


def _skill_roots(repo: Path) -> list[Path]:
    roots: list[Path] = []
    local = repo / ".agents" / "skills"
    if local.is_dir() and not local.is_symlink():
        roots.append(local)
    catalog = repo / "skills"
    if catalog.is_dir() and not catalog.is_symlink():
        try:
            has_skills = any((child / "SKILL.md").is_file() for child in catalog.iterdir() if child.is_dir())
        except OSError:
            has_skills = False
        if has_skills:
            roots.append(catalog)
    return roots


def _scan_skill_dir(
    repo: Path,
    skill_dir: Path,
    *,
    skill_warn_tokens: int,
    bullet_warn_words: int,
    bullet_warn_chars: int | None = None,
    visible_files: frozenset[str] | None = None,
) -> tuple[int, str | None, list[DocTokens], list[BulletSmell]]:
    max_tokens, max_path = 0, None
    oversized: list[DocTokens] = []
    bullets: list[BulletSmell] = []
    for doc in _skill_markdown_docs(skill_dir):
        rel = doc.relative_to(repo).as_posix()
        if visible_files is not None and rel not in visible_files:
            continue
        if (text := read_bounded_utf8(doc)[1]) is None:
            continue
        tokens = estimated_tokens(len(text))
        if tokens > max_tokens:
            max_tokens, max_path = tokens, rel
        if tokens > skill_warn_tokens:
            oversized.append(DocTokens(rel, tokens))
        if (smell := _bullet_smell(rel, text, bullet_warn_words, bullet_warn_chars)) is not None:
            bullets.append(smell)
    return max_tokens, max_path, oversized, bullets


def _scan_skills(
    repo: Path,
    *,
    skill_warn_tokens: int,
    bullet_warn_words: int,
    bullet_warn_chars: int | None = None,
    visible_files: frozenset[str] | None = None,
) -> tuple[int, int, str | None, list[DocTokens], list[BulletSmell]]:
    count = 0
    max_tokens, max_path = 0, None
    oversized: list[DocTokens] = []
    bullets: list[BulletSmell] = []
    seen_dirs: set[Path] = set()
    for root in _skill_roots(repo):
        try:
            children = sorted(root.iterdir())
        except OSError:
            continue
        for skill_dir in children:
            skill_md = skill_dir / "SKILL.md"
            if skill_dir.is_symlink() or not skill_dir.is_dir() or skill_md.is_symlink() or not skill_md.is_file():
                continue
            if visible_files is not None and skill_md.relative_to(repo).as_posix() not in visible_files:
                continue
            resolved = skill_dir.resolve()
            if resolved in seen_dirs:
                continue
            seen_dirs.add(resolved)
            count += 1
            dir_max, dir_path, dir_over, dir_bullets = _scan_skill_dir(
                repo,
                skill_dir,
                skill_warn_tokens=skill_warn_tokens,
                bullet_warn_words=bullet_warn_words,
                bullet_warn_chars=bullet_warn_chars,
                visible_files=visible_files,
            )
            if dir_max > max_tokens:
                max_tokens, max_path = dir_max, dir_path
            oversized.extend(dir_over)
            bullets.extend(dir_bullets)
    return count, max_tokens, max_path, oversized, bullets


def _skill_markdown_docs(skill_dir: Path) -> list[Path]:
    docs = [skill_dir / "SKILL.md"]
    refs = skill_dir / "references"
    if refs.is_dir() and not refs.is_symlink():
        for path in sorted(refs.rglob("*.md")):
            if path.is_symlink() or not path.is_file():
                continue
            if "templates" in path.relative_to(skill_dir).parts[:-1]:
                continue
            docs.append(path)
    return docs


def _scan_supagents(
    repo: Path, *, subagent_warn_tokens: int, visible_files: frozenset[str] | None = None
) -> tuple[int, int, str | None, list[DocTokens]]:
    count = 0
    max_tokens, max_path = 0, None
    oversized: list[DocTokens] = []
    seen: set[Path] = set()
    for rel_dir in (".agents/supagents", "dot_agents/supagents"):
        root = repo / rel_dir
        if root.is_symlink() or not root.is_dir():
            continue
        try:
            entries = sorted(root.iterdir())
        except OSError:
            continue
        for path in entries:
            if path.is_symlink() or not path.is_file() or path.suffix != ".md" or path.name.startswith("_"):
                continue
            rel = path.relative_to(repo).as_posix()
            if visible_files is not None and rel not in visible_files:
                continue
            resolved = path.resolve()
            if resolved in seen:
                continue
            seen.add(resolved)
            if (text := read_bounded_utf8(path)[1]) is None:
                continue
            count += 1
            tokens = estimated_tokens(len(text))
            if tokens > max_tokens:
                max_tokens, max_path = tokens, rel
            if tokens > subagent_warn_tokens:
                oversized.append(DocTokens(rel, tokens))
    return count, max_tokens, max_path, oversized


def _is_skill_script(rel: Path) -> bool:
    parts = rel.parts
    return len(parts) >= 3 and parts[0] == "skills" and "scripts" in parts[1:-1]


def _is_skipped_source_dir(parts: tuple[str, ...]) -> bool:
    return any(part.startswith(".") or part in _SKIP_SOURCE_DIRS for part in parts)


def _has_symlink_parent(repo: Path, rel: Path, cache: dict[Path, bool]) -> bool:
    for parent in reversed(rel.parents[:-1]):
        is_link = cache.get(parent)
        if is_link is None:
            try:
                is_link = (repo / parent).is_symlink()
            except OSError:
                is_link = True
            cache[parent] = is_link
        if is_link:
            return True
    return False


def _iter_git_source_files(repo: Path, visible_files: frozenset[str]) -> Iterator[tuple[Path, Path]]:
    symlink_cache: dict[Path, bool] = {}
    for rel_str in sorted(visible_files):
        rel = Path(rel_str)
        if rel.is_absolute() or ".." in rel.parts:
            continue
        if _is_skipped_source_dir(rel.parts[:-1]):
            continue
        if _has_symlink_parent(repo, rel, symlink_cache):
            continue
        path = repo / rel
        if not _is_source_candidate(path, rel):
            continue
        yield path, rel


def _iter_walk_source_files(repo: Path) -> Iterator[tuple[Path, Path]]:
    for dirpath, dirnames, filenames in os.walk(repo, followlinks=False):
        dirnames[:] = sorted(
            d
            for d in dirnames
            if not d.startswith(".") and d not in _SKIP_SOURCE_DIRS and not (Path(dirpath) / d).is_symlink()
        )
        base = Path(dirpath)
        for name in sorted(filenames):
            path = base / name
            rel = path.relative_to(repo)
            if not _is_source_candidate(path, rel):
                continue
            yield path, rel


def _scan_source_files(
    repo: Path, *, file_warn_lines: int, visible_files: frozenset[str] | None = None
) -> tuple[int, int, list[FileLoc]]:
    files = 0
    total_loc = 0
    large: list[FileLoc] = []
    candidates = (
        _iter_git_source_files(repo, visible_files) if visible_files is not None else _iter_walk_source_files(repo)
    )
    for path, rel in candidates:
        if (text := read_bounded_utf8(path)[1]) is None:
            continue
        loc = len(text.splitlines())
        files += 1
        total_loc += loc
        if loc > file_warn_lines and not _is_skill_script(rel):
            large.append(FileLoc(rel.as_posix(), loc))
    large.sort(key=lambda item: (-item.loc, item.path))
    return files, total_loc, large


def scan_repo_smells(
    repo: Path,
    *,
    agents_tokens: int | None,
    agents_text: str | None,
    workflows: int,
    skill_warn_tokens: int,
    subagent_warn_tokens: int,
    bullet_warn_words: int,
    bullet_warn_chars: int | None = None,
    file_warn_lines: int,
    runner: Runner | None = None,
) -> SmellScan:
    """Collect non-blocking complexity metrics and agent/source smell candidates."""
    visible_files = _git_visible_files(repo, runner=runner)
    skills, max_sk_tok, max_sk_path, over_skills, bullets = _scan_skills(
        repo,
        skill_warn_tokens=skill_warn_tokens,
        bullet_warn_words=bullet_warn_words,
        bullet_warn_chars=bullet_warn_chars,
        visible_files=visible_files,
    )
    if (
        agents_text is not None
        and (smell := _bullet_smell("AGENTS.md", agents_text, bullet_warn_words, bullet_warn_chars)) is not None
    ):
        bullets.insert(0, smell)
    supagents, max_sub_tok, max_sub_path, over_supagents = _scan_supagents(
        repo, subagent_warn_tokens=subagent_warn_tokens, visible_files=visible_files
    )
    source_files, source_loc, large_files = _scan_source_files(
        repo, file_warn_lines=file_warn_lines, visible_files=visible_files
    )
    metrics = RepoMetrics(
        agents_tokens=agents_tokens,
        skills=skills,
        max_skill_tokens=max_sk_tok,
        max_skill_path=max_sk_path,
        supagents=supagents,
        max_supagent_tokens=max_sub_tok,
        max_supagent_path=max_sub_path,
        workflows=workflows,
        source_files=source_files,
        source_loc=source_loc,
        large_files=tuple(large_files),
    )
    return SmellScan(metrics, tuple(over_skills), tuple(over_supagents), tuple(bullets))
