"""Validate first-party skill packages; lychee checks Markdown links in `check:skills`."""

from __future__ import annotations

import argparse
import re
import stat
import sys
from collections.abc import Sequence
from pathlib import Path
from typing import Any

import fmind_dot.context_budget as cb
from dot_tasks import ROOT
from dot_tasks.skill_resources import (
    MARKDOWN_TOKEN_LIMIT,
    ROUTER_TOKEN_LIMIT,
    SKILL_TOKEN_LIMIT,
    document_targets,
    read_utf8,
    relative_posix,
    resource_findings,
    supagent_names,
    supagent_ref_findings,
    token_ceiling_findings,
)
from fmind_dot.context_discovery import parse_frontmatter
from fmind_dot.errors import DotError
from fmind_dot.private_files import write_atomic_file

__all__ = [
    "FRONTMATTER_FIELDS",
    "GUIDE_END",
    "GUIDE_START",
    "MARKDOWN_TOKEN_LIMIT",
    "MAX_DESCRIPTION",
    "MAX_NAME",
    "NAME_PATTERN",
    "ROUTER_TOKEN_LIMIT",
    "SKILL_TOKEN_LIMIT",
    "main",
    "repository_findings",
]

MAX_DESCRIPTION = 180
MAX_NAME = 64
GUIDE_START = "<!-- guides:start -->"
GUIDE_END = "<!-- guides:end -->"
NAME_PATTERN = re.compile(r"^[a-z0-9]+(?:-[a-z0-9]+)*$")
FRONTMATTER_FIELDS = {
    "allowed-tools",
    "compatibility",
    "description",
    "disable-model-invocation",
    "name",
}
_BUDGET_HINT = "reduce instructions or discovery without losing task triggers"
_MISSING_GUIDE = f"add {GUIDE_START} and {GUIDE_END} markers for the guide index"


def _discover_skills(root: Path) -> tuple[list[tuple[str, Path]], list[str]]:
    skills, by_name, findings = [], {}, []
    for catalog in (p for rel in ("skills", ".agents/skills") if (p := root / rel).is_dir()):
        for d in sorted(catalog.iterdir()):
            skill = d / "SKILL.md"
            if d.is_symlink() or (d.is_dir() and skill.is_symlink()):
                findings.append(f"{relative_posix(root, d if d.is_symlink() else skill)}: symbolic link is not allowed")
            elif d.is_dir() and not skill.exists():
                if any(p.is_symlink() or (p.is_file() and p.suffix not in {".pyc", ".pyo"}) for p in d.rglob("*")):
                    findings.append(f"{relative_posix(root, d)}: skill root has files but no SKILL.md")
            elif d.is_dir():
                if prior := by_name.get(d.name):
                    a, b = relative_posix(root, prior), relative_posix(root, skill)
                    findings.append(f"duplicate skill directory {d.name!r} in {a} and {b}; {cb.DUPLICATE_GUIDANCE}")
                else:
                    by_name[d.name] = skill
                skills.append((d.name, skill))
    return skills, findings


def _frontmatter(path: Path, root: Path) -> tuple[dict[str, Any] | None, str, str, list[str]]:
    rel = relative_posix(root, path)
    text, errors = read_utf8(path, rel)
    if text is None or errors:
        return None, text or "", text or "", errors
    try:
        meta, body = parse_frontmatter(text, rel)
        return meta, body, text, []
    except DotError as error:
        return None, text, text, [str(error)]


def _guides(directory: Path) -> list[Path]:
    """Guide metadata is authoritative; no parallel metadata.guides inventory."""
    refs = directory / "references"
    if refs.is_symlink() or not refs.is_dir():
        return []
    guides: list[Path] = []
    for path in sorted(refs.rglob("*.md")):
        if path.is_symlink() or not path.is_file() or "templates" in path.relative_to(directory).parts[:-1]:
            continue
        data = path.read_bytes().removeprefix(b"\xef\xbb\xbf").replace(b"\r\n", b"\n")
        hdr = data.split(b"\n---", 1)[0]
        if path.name == "GUIDE.md" or (data.startswith(b"---\n") and b"\nname:" in hdr):
            guides.append(path)
    return guides


def _bad_markers(text: str) -> bool:
    starts, ends = text.count(GUIDE_START), text.count(GUIDE_END)
    if starts == 0 and ends == 0:
        return False
    return starts != 1 or ends != 1 or text.index(GUIDE_START) > text.index(GUIDE_END)


def _guide_entries(directory: Path, root: Path) -> tuple[list[tuple[Path, dict[str, Any] | None]], list[str]]:
    entries: list[tuple[Path, dict[str, Any] | None]] = []
    errors: list[str] = []
    for path in _guides(directory):
        meta, _, _, guide_errors = _frontmatter(path, root)
        errors.extend(guide_errors)
        entries.append((path, meta))
    return entries, errors


def guide_index(
    directory: Path,
    root: Path,
    errors: list[str] | None = None,
    *,
    entries: Sequence[tuple[Path, dict[str, Any] | None]] | None = None,
) -> str:
    """Render the synced Markdown task-guides block for one skill directory."""
    if entries is None:
        entries, guide_errors = _guide_entries(directory, root)
        if errors is not None:
            errors.extend(guide_errors)
    lines = [GUIDE_START, ""]
    for path, meta in entries:
        if meta is not None:
            lines.append(f"- [{meta.get('name')}]({path.relative_to(directory).as_posix()}): {meta.get('description')}")
    return "\n".join([*lines, "", GUIDE_END])


def _guide_findings(
    root: Path,
    skill: Path,
    body: str,
    *,
    targets: tuple[str, ...],
    entries: list[tuple[Path, dict[str, Any] | None]],
    entry_errors: list[str],
) -> list[str]:
    findings: list[str] = list(entry_errors)
    rel_skill, names = relative_posix(root, skill), set()
    for path, meta in entries:
        if meta is None:
            continue
        rel, name = relative_posix(root, path), path.parent.name if path.name == "GUIDE.md" else path.stem
        if NAME_PATTERN.fullmatch(name) is None or len(name) > MAX_NAME:
            findings.append(f"{rel}: invalid guide name")
        if set(meta) != {"name", "description"}:
            findings.append(f"{rel}: first-party guide frontmatter requires only name and description")
        if meta.get("name") != name:
            findings.append(f"{rel}: guide name must match {name!r}")
        if f"-{skill.parent.name}-" in f"-{name}-":
            findings.append(f"{rel}: guide name {name!r} must not repeat its parent skill")
        if name in names:
            findings.append(f"{rel_skill}: duplicate guide {name!r}")
        names.add(name)
        desc = meta.get("description")
        if not isinstance(desc, str) or not 1 <= len(desc.strip()) <= MAX_DESCRIPTION:
            findings.append(f"{rel}: guide description must contain 1-{MAX_DESCRIPTION} characters")
        if path.relative_to(skill.parent).as_posix() not in targets:
            findings.append(f"{rel}: guide needs a direct link from SKILL.md")
    has_start, has_end = GUIDE_START in body, GUIDE_END in body
    if _bad_markers(body):
        findings.append(f"{rel_skill}: malformed or inverted {GUIDE_START} / {GUIDE_END} markers")
    elif (entries or has_start or "## Task guides" in body) and guide_index(
        skill.parent, root, entries=entries
    ) not in body:
        hint = "stale guide index; run mise run format:skills" if has_start and has_end else _MISSING_GUIDE
        findings.append(f"{rel_skill}: {hint}")
    return findings


def _skill_findings(root: Path, name: str, path: Path, *, valid_supagents: set[str] | None = None) -> list[str]:
    rel = relative_posix(root, path)
    meta, body, raw_text, findings = _frontmatter(path, root)
    if meta is None:
        return findings
    if unknown := sorted(set(meta) - FRONTMATTER_FIELDS):
        findings.append(f"{rel}: unknown frontmatter fields: {', '.join(unknown)}")
    if "disable-model-invocation" in meta and not isinstance(meta["disable-model-invocation"], bool):
        findings.append(f"{rel}: disable-model-invocation must be a boolean")
    if (declared := meta.get("name")) != name:
        findings.append(f"{rel}: frontmatter name {declared!r} must match its directory {name!r}")
    if not isinstance(declared, str) or len(declared) > MAX_NAME or NAME_PATTERN.fullmatch(declared) is None:
        findings.append(f"{rel}: name must be a lowercase hyphenated identifier of at most {MAX_NAME} characters")
    desc = meta.get("description")
    if not isinstance(desc, str) or not 1 <= len(desc.strip()) <= MAX_DESCRIPTION:
        findings.append(f"{rel}: description must contain 1-{MAX_DESCRIPTION} characters")
    findings.extend(token_ceiling_findings(rel, raw_text, SKILL_TOKEN_LIMIT, label="SKILL.md"))
    has_valid_index = GUIDE_START in body and GUIDE_END in body and not _bad_markers(body)
    if has_valid_index:
        without_index = raw_text.split(GUIDE_START, 1)[0] + raw_text.split(GUIDE_END, 1)[1]
        findings.extend(
            token_ceiling_findings(
                rel, without_index, ROUTER_TOKEN_LIMIT, label="router SKILL.md (excluding guide index)"
            )
        )
    findings.extend(supagent_ref_findings(rel, body, valid_supagents))
    targets = document_targets(body)
    entries, entry_errors = _guide_entries(path.parent, root)
    findings.extend(_guide_findings(root, path, body, targets=targets, entries=entries, entry_errors=entry_errors))
    findings.extend(
        resource_findings(
            root,
            path,
            skill_body=body,
            skill_targets=targets,
            guide_paths={p for p, _ in entries},
            valid_supagents=valid_supagents,
        )
    )
    return findings


def _repository_check(root: Path) -> tuple[list[str], int]:
    root = root.resolve()
    discovered, findings = _discover_skills(root)
    valid_supagents = supagent_names(root)
    for name, path in sorted(discovered):
        findings.extend(_skill_findings(root, name, path, valid_supagents=valid_supagents))
    for agents_rel in ("AGENTS.md", "dot_agents/AGENTS.md"):
        if (agents_path := root / agents_rel).is_file():
            findings.extend(read_utf8(agents_path, agents_rel)[1])
    try:
        context = cb.context_report(root, source=root)
        for key, label, limit in (
            ("budgets", "AGENTS.md + skill discovery", cb.CONTEXT_TOKEN_LIMIT),
            ("subagent_budgets", "subagent discovery", cb.SUBAGENT_TOKEN_LIMIT),
        ):
            for scope, b in context[key].items():
                if not b["passed"]:
                    findings.append(
                        f"{scope} {label} contains {b['estimated_tokens']} estimated tokens; must be below {limit}; {_BUDGET_HINT}"
                    )
        for key, label, guidance in (
            ("duplicates", "skill", cb.DUPLICATE_GUIDANCE),
            ("duplicate_subagents", "subagent", cb.DUPLICATE_SUBAGENT_GUIDANCE),
        ):
            for item in context[key]:
                paths = ", ".join(relative_posix(root, Path(p)) for p in item["paths"])
                findings.append(f"agent context: duplicate {label} name {item['name']!r} in {paths}; {guidance}")
    except DotError as error:
        findings.append(f"agent context: {error}")
    return sorted(set(findings)), len(discovered)


def repository_findings(root: Path) -> list[str]:
    """Return blocking catalog, package, and discovery-budget findings."""
    return _repository_check(root)[0]


def _sync_guides(root: Path) -> int:
    discovered, errors = _discover_skills(root)
    updates: list[tuple[Path, str, int, str]] = []
    for _, path in discovered:
        try:
            text, mode = path.read_text(encoding="utf-8"), stat.S_IMODE(path.lstat().st_mode)
        except (OSError, UnicodeDecodeError) as error:
            errors.append(f"{relative_posix(root, path)}: cannot read UTF-8 text ({error.__class__.__name__})")
            continue
        if _bad_markers(text):
            errors.append(f"{relative_posix(root, path)}: malformed or inverted {GUIDE_START} / {GUIDE_END} markers")
        elif GUIDE_START in text:
            before, index = len(errors), guide_index(path.parent, root, errors)
            new = text.split(GUIDE_START, 1)[0] + index + text.split(GUIDE_END, 1)[1]
            if len(errors) == before and new != text:
                updates.append((path, new, mode, relative_posix(root, path)))
    for path, updated, mode, rel in () if errors else updates:
        try:
            write_atomic_file(path, updated.encode("utf-8"), mode=mode)
        except OSError as error:
            errors.append(f"{rel}: cannot write synced file ({error})")
            break
    if errors:
        sys.stderr.write("\n".join(errors) + "\n")
        return 1
    return 0


def main() -> int:
    """Validate skill contracts or sync generated guide indexes."""
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False, suggest_on_error=True)
    parser.add_argument("--sync", action="store_true", help="refresh marked guide indexes")
    if parser.parse_args().sync:
        return _sync_guides(ROOT)
    findings, count = _repository_check(ROOT)
    if findings:
        sys.stderr.write("".join(f"error: {f}\n" for f in findings))
        return 1
    sys.stdout.write(f"Validated {count} first-party skills.\n")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
