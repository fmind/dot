"""Resource reachability, sibling bytecode hygiene, and UTF-8 safety for skill packages."""

from __future__ import annotations

import ast
import os
import re
import stat
import unicodedata
from collections.abc import Mapping
from pathlib import Path
from urllib.parse import unquote, urlsplit

from fmind_dot.context_discovery import estimated_tokens

RESOURCE_DIRECTORIES = {"assets", "references", "scripts", "templates"}
MARKDOWN_TOKEN_LIMIT = 1_500
ROUTER_TOKEN_LIMIT = 1_000
SKILL_TOKEN_LIMIT = 1_200

_SUPAGENT_REF = re.compile(r"\bfmind-review-[a-z0-9-]+\b")
_TASK_GUIDES_HEADING = re.compile(r"^## Task guides\b", re.MULTILINE)
_FENCE_RE = re.compile(r"^\s*(`{3,}|~{3,})")
_INLINE_CODE_RE = re.compile(r"(`+)(?!`).*?\1")
_MD_LINK_RE = re.compile(r"!?\[(?:[^\[\]]|\[[^\]]*\])*\]\(\s*(?:<([^>\n]+)>|([^)\s]+))")
_MD_REF_DEF_RE = re.compile(r"^\s{0,3}\[([^\]\n]+)\]:\s*(?:<([^>\n]+)>|([^\s]+))")


def relative_posix(root: Path, path: Path) -> str:
    """Return `path` relative to `root` as a POSIX string, falling back to `str(path)`."""
    try:
        return path.relative_to(root).as_posix()
    except ValueError:
        return str(path)


def _is_unsafe_char(ch: str) -> bool:
    n = ord(ch)
    lo = (n < 32 and ch not in "\n\r\t") or n == 127
    # Reject non-whitespace control chars, Unicode format chars (Cf), and variation selectors (VS1-VS256).
    return lo or unicodedata.category(ch) == "Cf" or 0xFE00 <= n <= 0xFE0F or 0xE0100 <= n <= 0xE01EF


def read_utf8(path: Path, rel: str, verb: str = "cannot read") -> tuple[str | None, list[str]]:
    """Read a UTF-8 file and flag unsafe control or bidirectional Unicode characters."""
    try:
        text = path.read_bytes().decode("utf-8")
    except (OSError, UnicodeDecodeError) as error:
        return None, [f"{rel}: {'is not UTF-8' if isinstance(error, UnicodeDecodeError) else verb}: {error}"]
    if not (unsafe := [c for c in set(text) if _is_unsafe_char(c)]):
        return text, []
    ch = min(unsafe, key=text.index)
    kind = "unsafe control character" if ch.isascii() else "bidirectional or invisible Unicode"
    return text, [f"{rel}: {kind} U+{ord(ch):04X}"]


def document_targets(content: str) -> tuple[str, ...]:
    """Extract inline and reference-style Markdown link/image targets outside fenced and inline code."""
    targets: list[str] = []
    fence: tuple[str, int] | None = None
    for line in content.splitlines():
        if m := _FENCE_RE.match(line):
            marker = m.group(1)
            if fence is None:
                fence = (marker[0], len(marker))
                continue
            if marker[0] == fence[0] and len(marker) >= fence[1] and not line[m.end() :].strip():
                fence = None
                continue
        if fence is not None:
            continue
        if ref := _MD_REF_DEF_RE.match(line):
            targets.append(ref.group(2) or ref.group(3))
            continue
        cleaned = _INLINE_CODE_RE.sub("", line)
        targets.extend(lm.group(1) or lm.group(2) for lm in _MD_LINK_RE.finditer(cleaned))
    return tuple(targets)


def _reachable_resources(
    skill: Path,
    texts: dict[Path, str],
    resources: set[Path],
    *,
    cached_targets: Mapping[Path, tuple[str, ...]] | None = None,
) -> set[Path]:
    """Follow document-relative disclosures; disconnected reference cycles stay orphaned."""
    resolved_resources = {res: res.resolve() for res in resources}
    reached, pending = {skill}, [skill]
    while pending:
        doc = pending.pop()
        doc_text = texts[doc]
        targets = cached_targets[doc] if cached_targets and doc in cached_targets else document_targets(doc_text)
        urls = (urlsplit(t) for t in targets)
        linked = {(doc.parent / unquote(u.path)).resolve() for u in urls if not u.scheme and not u.netloc and u.path}
        for res in resources - reached:
            if resolved_resources[res] in linked:
                hit = True
            else:
                rel_str = Path(os.path.relpath(res, doc.parent)).as_posix()
                pat = rf"(?<![A-Za-z0-9_.+\-/])(?:\./)?{re.escape(rel_str)}(?![A-Za-z0-9_.+\-/])"
                hit = rel_str in doc_text and bool(re.search(pat, doc_text))
            if hit:
                reached.add(res)
                if res in texts and res.suffix == ".md" and "templates" not in res.relative_to(skill.parent).parts[:-1]:
                    pending.append(res)
    return reached


def _script_bytecode_findings(rel: str, path: Path, text: str) -> list[str]:
    """Ensure scripts importing sibling modules set sys.dont_write_bytecode = True first."""
    siblings = {p.stem for p in path.parent.glob("*.py") if p != path and p.stem != "__init__"}
    if not siblings:
        return []
    try:
        tree = ast.parse(text, filename=rel)
    except SyntaxError as error:
        return [f"{rel}: syntax error (line {error.lineno}): {error.msg}"]
    sibling_lines = [
        node.lineno
        for node in ast.walk(tree)
        if (isinstance(node, ast.Import) and any(a.name.split(".", 1)[0] in siblings for a in node.names))
        or (isinstance(node, ast.ImportFrom) and node.module and node.module.split(".", 1)[0] in siblings)
    ]
    if not sibling_lines:
        return []
    disabled_line = next(
        (
            stmt.lineno
            for stmt in tree.body
            if isinstance(stmt, ast.Assign)
            and isinstance(stmt.value, ast.Constant)
            and stmt.value.value is True
            and any(
                isinstance(t, ast.Attribute)
                and isinstance(t.value, ast.Name)
                and t.value.id == "sys"
                and t.attr == "dont_write_bytecode"
                for t in stmt.targets
            )
        ),
        None,
    )
    if disabled_line is None or disabled_line > min(sibling_lines):
        return [f"{rel}: set sys.dont_write_bytecode = True before importing sibling scripts"]
    return []


def supagent_names(root: Path) -> set[str] | None:
    """Collect defined `fmind-review-*` supagent stems in a checkout, or None if absent."""
    found: set[str] = set()
    has_dir = False
    for rel in ("dot_agents/supagents", ".agents/supagents"):
        if (d := root / rel).is_dir():
            has_dir = True
            found.update(p.stem for p in d.glob("fmind-review-*.md") if p.is_file())
    return found if has_dir else None


def supagent_ref_findings(rel: str, text: str, valid_supagents: set[str] | None) -> list[str]:
    """Report any `fmind-review-*` references not present in the repository catalog."""
    if valid_supagents is None:
        return []
    unknown = sorted({m.group(0) for m in _SUPAGENT_REF.finditer(text) if m.group(0) not in valid_supagents})
    return [f"{rel}: unknown reviewer supagent reference {name!r}" for name in unknown]


def middot_line_findings(rel: str, text: str) -> list[str]:
    """Reject middot-packed prose lines outside fenced and inline code."""
    fence: tuple[str, int] | None = None
    for lineno, line in enumerate(text.splitlines(), 1):
        if m := _FENCE_RE.match(line):
            marker = m.group(1)
            if fence is None:
                fence = (marker[0], len(marker))
                continue
            if marker[0] == fence[0] and len(marker) >= fence[1] and not line[m.end() :].strip():
                fence = None
                continue
        if fence is not None:
            continue
        if "\u00b7" in _INLINE_CODE_RE.sub("", line):
            return [f"{rel}: middot-packed line {lineno}; list items as separate bullets"]
    return []


def token_ceiling_findings(rel: str, text: str, limit: int, *, label: str = "file") -> list[str]:
    """Reject Markdown documents at or above their estimated token ceiling."""
    if (tokens := estimated_tokens(len(text))) >= limit:
        return [f"{rel}: {label} contains {tokens:,} estimated tokens; must be below {limit:,}"]
    return []


def _inspect_resource_text(
    path: Path,
    *,
    rel: str,
    first: str,
    parent_parts: tuple[str, ...],
    guide_paths: set[Path],
    valid_supagents: set[str] | None,
) -> tuple[str | None, list[str]]:
    text, findings = read_utf8(path, rel, "cannot read resource")
    if text is None:
        return None, findings
    if first == "references" and path.suffix == ".md" and "templates" not in parent_parts:
        findings.extend(supagent_ref_findings(rel, text, valid_supagents))
        findings.extend(token_ceiling_findings(rel, text, MARKDOWN_TOKEN_LIMIT))
        if _TASK_GUIDES_HEADING.search(text):
            findings.append(f"{rel}: reserve '## Task guides' for synced SKILL.md indexes; use '## References'")
        if path in guide_paths:
            findings.extend(middot_line_findings(rel, text))
        elif text.startswith(("---\n", "---\r\n")):
            findings.append(
                f"{rel}: supporting reference must not include YAML frontmatter; index it as a guide or remove frontmatter"
            )
    elif "scripts" in parent_parts and "templates" not in parent_parts and path.suffix == ".py":
        findings.extend(_script_bytecode_findings(rel, path, text))
    return text, findings


def resource_findings(
    root: Path,
    skill: Path,
    *,
    skill_body: str,
    skill_targets: tuple[str, ...],
    guide_paths: set[Path],
    valid_supagents: set[str] | None = None,
) -> list[str]:
    """Audit all resource files under a skill package for reachability, permissions, and hygiene."""
    directory, rel_skill = skill.parent, relative_posix(root, skill)
    texts, resources, findings = {skill: skill_body}, set(), []
    for path in sorted(directory.rglob("*")):
        if path == skill or path.name == "__pycache__" or path.suffix in {".pyc", ".pyo"}:
            continue
        rel_pkg = path.relative_to(directory)
        rendered, rel, parent_parts = rel_pkg.as_posix(), relative_posix(root, path), rel_pkg.parts[:-1]
        try:
            mode = path.stat(follow_symlinks=False).st_mode
        except OSError as error:
            findings.append(f"{rel}: cannot inspect resource: {error}")
            continue
        if stat.S_ISLNK(mode):
            findings.append(f"{rel_skill}: symbolic link {rendered!r} is not allowed")
            continue
        if stat.S_ISDIR(mode):
            continue
        if (first := rel_pkg.parts[0]) not in RESOURCE_DIRECTORIES:
            findings.append(f"{rel}: unsupported package path; use a standard resource directory")
            continue
        if not stat.S_ISREG(mode):
            findings.append(f"{rel_skill}: non-regular resource {rendered!r} is not allowed")
            continue
        if path.name == "SKILL.md":
            findings.append(f"{rel}: nested SKILL.md enters host discovery; use a guide instead")
        if mode & 0o111 and "scripts" not in parent_parts:
            findings.append(f"{rel_skill}: executable outside scripts/ at {rendered!r}")
        resources.add(path)
        if first != "assets":
            text, text_findings = _inspect_resource_text(
                path,
                rel=rel,
                first=first,
                parent_parts=parent_parts,
                guide_paths=guide_paths,
                valid_supagents=valid_supagents,
            )
            findings.extend(text_findings)
            if text is not None:
                texts[path] = text
    # Shared helper modules (e.g. _gws.py) imported by scripts in the same directory stay reachable via sibling imports.
    unreachable = sorted(
        p
        for p in resources - _reachable_resources(skill, texts, resources, cached_targets={skill: skill_targets})
        if not (p.parent.name == "scripts" and p.name.startswith("_") and p.suffix == ".py")
    )
    findings.extend(f"{relative_posix(root, p)}: resource is not reachable from SKILL.md" for p in unreachable)
    return findings
