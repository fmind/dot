"""Resource reachability, script portability, UTF-8 safety, and prose checks for skill packages."""

from __future__ import annotations

import ast
import os
import re
import stat
import unicodedata
from collections.abc import Mapping
from pathlib import Path
from urllib.parse import unquote, urlsplit

from markdown_it import MarkdownIt

import fmind_dot.context_discovery as cd
from fmind_dot.audit_metrics import long_bullets
from fmind_dot.config import AUDIT_BULLET_WARN_CHARS, AUDIT_BULLET_WARN_WORDS, AUDIT_SKILL_WARN_TOKENS

MAX_BULLET_WORDS = AUDIT_BULLET_WARN_WORDS
MAX_BULLET_CHARS = AUDIT_BULLET_WARN_CHARS
MAX_MARKDOWN_TOKENS = AUDIT_SKILL_WARN_TOKENS
RESOURCE_DIRECTORIES = {"assets", "references", "scripts", "templates"}
MARKDOWN = MarkdownIt("commonmark")

_SUPAGENT_REF = re.compile(r"\bfmind-review-[a-z0-9-]+\b")
_TASK_GUIDES_HEADING = re.compile(r"^## Task guides\b", re.MULTILINE)
_SCRIPT_MIN_PY = (3, 10)


def relative_posix(root: Path, path: Path) -> str:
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
    try:
        text = path.read_bytes().decode("utf-8")
    except (OSError, UnicodeDecodeError) as error:
        return None, [f"{rel}: {'is not UTF-8' if isinstance(error, UnicodeDecodeError) else verb}: {error}"]
    if not (unsafe := [c for c in set(text) if _is_unsafe_char(c)]):
        return text, []
    ch = min(unsafe, key=text.index)
    kind = "unsafe control character" if ch.isascii() else "bidirectional or invisible Unicode"
    return text, [f"{rel}: {kind} U+{ord(ch):04X}"]


def token_warnings(rel: str, text: str) -> list[str]:
    if (tokens := cd.estimated_tokens(len(text))) > MAX_MARKDOWN_TOKENS:
        return [f"{rel}: has {tokens} estimated tokens (target <= {MAX_MARKDOWN_TOKENS})"]
    return []


def document_targets(content: str) -> tuple[str, ...]:
    return tuple(
        val
        for token in MARKDOWN.parse(content)
        for cand in (token, *(token.children or ()))
        if (attr := "href" if cand.type == "link_open" else "src" if cand.type == "image" else "")
        and isinstance(val := cand.attrGet(attr), str)
    )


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


def _script_findings(rel: str, path: Path, text: str) -> list[str]:
    """Enforce Python 3.10+ portability and bytecode hygiene on bundled stdlib scripts."""
    findings: list[str] = []
    try:
        tree = ast.parse(text, filename=rel, feature_version=_SCRIPT_MIN_PY)
    except SyntaxError as error:
        return [f"{rel}: requires Python >3.10 syntax (line {error.lineno}): {error.msg}"]
    for node in ast.walk(tree):
        if isinstance(node, ast.Call):
            fn = node.func
            name = fn.attr if isinstance(fn, ast.Attribute) else fn.id if isinstance(fn, ast.Name) else ""
            if name == "ArgumentParser" and any(kw.arg == "suggest_on_error" for kw in node.keywords):
                findings.append(
                    f"{rel}: avoid ArgumentParser(suggest_on_error=True) directly; guard via hasattr(parser, 'suggest_on_error') for Python 3.10+ portability"
                )
    siblings = {p.stem for p in path.parent.glob("*.py") if p != path and p.stem != "__init__"}
    if not siblings:
        return findings
    sibling_import_lines = [
        node.lineno
        for node in ast.walk(tree)
        if (isinstance(node, ast.Import) and any(alias.name.split(".", 1)[0] in siblings for alias in node.names))
        or (isinstance(node, ast.ImportFrom) and node.module and node.module.split(".", 1)[0] in siblings)
    ]
    sibling_import_line = min(sibling_import_lines, default=None)
    bytecode_disabled_line: int | None = None
    for stmt in tree.body:
        if isinstance(stmt, ast.Assign):
            for tgt in stmt.targets:
                if (
                    isinstance(tgt, ast.Attribute)
                    and isinstance(tgt.value, ast.Name)
                    and tgt.value.id == "sys"
                    and tgt.attr == "dont_write_bytecode"
                    and isinstance(stmt.value, ast.Constant)
                    and stmt.value.value is True
                ):
                    bytecode_disabled_line = bytecode_disabled_line or stmt.lineno
    if sibling_import_line is not None and (
        bytecode_disabled_line is None or bytecode_disabled_line > sibling_import_line
    ):
        findings.append(f"{rel}: set sys.dont_write_bytecode = True before importing sibling scripts")
    return findings


def supagent_names(root: Path) -> set[str] | None:
    found: set[str] = set()
    has_dir = False
    for rel in ("dot_agents/supagents", ".agents/supagents"):
        d = root / rel
        if d.is_dir():
            has_dir = True
            found.update(p.stem for p in d.glob("fmind-review-*.md") if p.is_file())
    return found if has_dir else None


def supagent_ref_findings(rel: str, text: str, valid_supagents: set[str] | None) -> list[str]:
    if valid_supagents is None:
        return []
    unknown = sorted({m.group(0) for m in _SUPAGENT_REF.finditer(text) if m.group(0) not in valid_supagents})
    return [f"{rel}: unknown reviewer supagent reference {name!r}" for name in unknown]


def bullet_density_warnings(relative: str, text: str) -> list[str]:
    warnings: list[str] = []
    for lineno, words, chars in long_bullets(text, MAX_BULLET_WORDS, max_chars=MAX_BULLET_CHARS):
        if words > MAX_BULLET_WORDS:
            warnings.append(
                f"{relative}:{lineno}: bullet has {words} words (target <= {MAX_BULLET_WORDS} words for scannability)"
            )
        else:
            warnings.append(
                f"{relative}:{lineno}: bullet has {chars} visible chars "
                f"(target <= {MAX_BULLET_CHARS} chars for scannability)"
            )
    return warnings


def _inspect_resource_text(
    path: Path,
    *,
    rel: str,
    first: str,
    parent_parts: tuple[str, ...],
    guide_paths: set[Path],
    valid_supagents: set[str] | None,
) -> tuple[str | None, list[str], list[str]]:
    text, findings = read_utf8(path, rel, "cannot read resource")
    warnings: list[str] = []
    if text is None:
        return None, findings, warnings
    if first == "references" and path.suffix == ".md" and "templates" not in parent_parts:
        findings.extend(supagent_ref_findings(rel, text, valid_supagents))
        if _TASK_GUIDES_HEADING.search(text):
            findings.append(f"{rel}: reserve '## Task guides' for synced SKILL.md indexes; use '## References'")
        if path not in guide_paths:
            if text.startswith(("---\n", "---\r\n")):
                findings.append(
                    f"{rel}: supporting reference must not include YAML frontmatter; index it as a guide or remove frontmatter"
                )
            warnings.extend(token_warnings(rel, text))
            warnings.extend(bullet_density_warnings(rel, text))
    elif "scripts" in parent_parts and "templates" not in parent_parts and path.suffix == ".py":
        findings.extend(_script_findings(rel, path, text))
    return text, findings, warnings


def resource_findings(
    root: Path,
    skill: Path,
    *,
    skill_body: str,
    skill_targets: tuple[str, ...],
    guide_paths: set[Path],
    valid_supagents: set[str] | None = None,
) -> tuple[list[str], list[str]]:
    directory, rel_skill = skill.parent, relative_posix(root, skill)
    texts, resources, findings, warnings = {skill: skill_body}, set(), [], []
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
            text, text_findings, text_warnings = _inspect_resource_text(
                path,
                rel=rel,
                first=first,
                parent_parts=parent_parts,
                guide_paths=guide_paths,
                valid_supagents=valid_supagents,
            )
            findings.extend(text_findings)
            warnings.extend(text_warnings)
            if text is not None:
                texts[path] = text
    unreachable = sorted(
        resources - _reachable_resources(skill, texts, resources, cached_targets={skill: skill_targets})
    )
    findings.extend(f"{relative_posix(root, p)}: resource is not reachable from SKILL.md" for p in unreachable)
    return findings, warnings
