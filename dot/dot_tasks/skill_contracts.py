"""Validate first-party skill packages; lychee checks Markdown links in `check:skills`."""

from __future__ import annotations

import argparse
import re
import stat
import sys
from collections.abc import Sequence
from datetime import date
from pathlib import Path
from typing import Any

import fmind_dot.context_budget as cb
from dot_tasks import ROOT
from dot_tasks.skill_resources import (
    bullet_density_warnings,
    document_targets,
    read_utf8,
    relative_posix,
    resource_findings,
    supagent_names,
    supagent_ref_findings,
    token_warnings,
)
from dot_tasks.template_sync import plan_starter_sync, starter_template_findings
from fmind_dot.context_discovery import parse_frontmatter
from fmind_dot.errors import DotError
from fmind_dot.private_files import write_atomic_file

__all__ = [
    "FRONTMATTER_FIELDS",
    "GUIDE_END",
    "GUIDE_START",
    "MAX_DESCRIPTION",
    "MAX_NAME",
    "MAX_SKILL_LINES",
    "NAME_PATTERN",
    "SKILL_KINDS",
    "main",
    "repository_findings",
    "repository_report",
    "repository_warnings",
]

MAX_DESCRIPTION = 180
MAX_NAME = 64
MAX_SKILL_LINES = 500
SKILL_KINDS = ("connector", "task", "collection")
GUIDE_START = "<!-- guides:start -->"
GUIDE_END = "<!-- guides:end -->"
_REQ_META = ("author", "source", "created", "updated")
NAME_PATTERN = re.compile(r"^[a-z0-9]+(?:-[a-z0-9]+)*$")
_ISO_DATE = re.compile(r"^\d{4}-\d{2}-\d{2}$")
_DOT_SOURCE_PREFIX = "github.com/fmind/dot/tree/main/"
FRONTMATTER_FIELDS = {
    "allowed-tools",
    "compatibility",
    "description",
    "disable-model-invocation",
    "license",
    "metadata",
    "name",
}
_BUDGET_HINT = "reduce instructions or discovery without losing task triggers"
_MISSING_GUIDE = f"add {GUIDE_START} and {GUIDE_END} markers for the guide index"


def _discover_skills(root: Path) -> tuple[list[tuple[str, Path]], list[str]]:
    skills, by_name, findings = [], {}, []
    for catalog in (p for rel in ("skills", ".agents/skills") if (p := root / rel).is_dir()):
        for d in sorted(catalog.iterdir()):
            if d.is_symlink() or (d.is_dir() and (skill := d / "SKILL.md").is_symlink()):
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


def _frontmatter(path: Path, root: Path) -> tuple[dict[str, Any] | None, str, list[str], list[str]]:
    rel = relative_posix(root, path)
    text, errors = read_utf8(path, rel)
    if text is None or errors:
        return None, text or "", errors, []
    warnings: list[str] = []
    if len(text.splitlines()) > MAX_SKILL_LINES:
        warnings.append(f"{rel}: exceeds the {MAX_SKILL_LINES}-line guideline")
    warnings.extend(token_warnings(rel, text))
    if path.name == "SKILL.md":
        warnings.extend(bullet_density_warnings(rel, text))
    try:
        meta, body = parse_frontmatter(text, rel)
        return meta, body, [], warnings
    except DotError as error:
        return None, text, [str(error)], warnings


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
        if path.name == "GUIDE.md" or (data.startswith(b"---\n") and b"\nname:" in hdr and b"\nlicense:" not in hdr):
            guides.append(path)
    return guides


def _bad_markers(text: str) -> bool:
    starts, ends = text.count(GUIDE_START), text.count(GUIDE_END)
    if starts == 0 and ends == 0:
        return False
    return starts != 1 or ends != 1 or text.index(GUIDE_START) > text.index(GUIDE_END)


def _guide_entries(
    directory: Path, root: Path
) -> tuple[list[tuple[Path, dict[str, Any] | None]], list[str], list[str]]:
    entries: list[tuple[Path, dict[str, Any] | None]] = []
    errors: list[str] = []
    warnings: list[str] = []
    for path in _guides(directory):
        meta, _, guide_errors, guide_warnings = _frontmatter(path, root)
        errors.extend(guide_errors)
        warnings.extend(guide_warnings)
        entries.append((path, meta))
    return entries, errors, warnings


def _guide_index(
    directory: Path,
    root: Path,
    errors: list[str] | None = None,
    *,
    entries: Sequence[tuple[Path, dict[str, Any] | None]] | None = None,
) -> str:
    if entries is None:
        entries, guide_errors, _ = _guide_entries(directory, root)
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
    elif (entries or has_start or "## Task guides" in body) and _guide_index(
        skill.parent, root, entries=entries
    ) not in body:
        hint = "stale guide index; run mise run format:skills" if has_start and has_end else _MISSING_GUIDE
        findings.append(f"{rel_skill}: {hint}")
    return findings


def _parse_iso_date(value: Any) -> date | None:
    if not isinstance(value, str) or _ISO_DATE.fullmatch(value.strip()) is None:
        return None
    try:
        return date.fromisoformat(value.strip())
    except ValueError:
        return None


def _metadata_findings(relative: str, metadata: Any, *, expected_dir: str | None = None) -> list[str]:
    if not isinstance(metadata, dict):
        return [f"{relative}: metadata must be a mapping"]
    findings: list[str] = []
    if not all(isinstance(k, str) and isinstance(v, str) for k, v in metadata.items()):
        findings.append(f"{relative}: metadata keys and values must be strings")
    if metadata.get("kind") not in SKILL_KINDS:
        findings.append(f"{relative}: metadata.kind must be connector, task, or collection")
    bad = [f for f in _REQ_META if not isinstance(v := metadata.get(f), str) or not v.strip()]
    findings.extend(f"{relative}: metadata.{f} must be a non-empty string" for f in bad)
    source = metadata.get("source")
    if (
        expected_dir
        and isinstance(source, str)
        and source.startswith(_DOT_SOURCE_PREFIX)
        and source != (expected_source := f"{_DOT_SOURCE_PREFIX}{expected_dir}")
    ):
        findings.append(f"{relative}: metadata.source ({source!r}) must match {expected_source!r}")
    dates: dict[str, date] = {}
    for field in ("created", "updated"):
        if field not in bad:
            if (parsed := _parse_iso_date(metadata.get(field))) is None:
                findings.append(f"{relative}: metadata.{field} must be a valid YYYY-MM-DD date")
            else:
                dates[field] = parsed
    if "created" in dates and "updated" in dates and dates["updated"] < dates["created"]:
        findings.append(
            f"{relative}: metadata.updated ({metadata['updated']!r}) precedes metadata.created ({metadata['created']!r})"
        )
    return findings


def _skill_findings(
    root: Path, name: str, path: Path, *, valid_supagents: set[str] | None = None
) -> tuple[list[str], list[str]]:
    rel = relative_posix(root, path)
    meta, body, findings, warnings = _frontmatter(path, root)
    if meta is None:
        return findings, warnings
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
    if meta.get("license") != "MIT":
        findings.append(f"{rel}: license must be MIT")
    findings.extend(_metadata_findings(rel, meta.get("metadata"), expected_dir=relative_posix(root, path.parent)))
    findings.extend(supagent_ref_findings(rel, body, valid_supagents))
    targets = document_targets(body)
    entries, entry_errors, entry_warnings = _guide_entries(path.parent, root)
    warnings.extend(entry_warnings)
    findings.extend(_guide_findings(root, path, body, targets=targets, entries=entries, entry_errors=entry_errors))
    res_errors, res_warnings = resource_findings(
        root,
        path,
        skill_body=body,
        skill_targets=targets,
        guide_paths={p for p, _ in entries},
        valid_supagents=valid_supagents,
    )
    findings.extend(res_errors)
    warnings.extend(res_warnings)
    return findings, warnings


def _repository_check(root: Path) -> tuple[list[str], list[str], int]:
    root = root.resolve()
    discovered, findings = _discover_skills(root)
    warnings: list[str] = []
    valid_supagents = supagent_names(root)
    for name, path in sorted(discovered):
        skill_errors, skill_warnings = _skill_findings(root, name, path, valid_supagents=valid_supagents)
        findings.extend(skill_errors)
        warnings.extend(skill_warnings)
    for agents_rel in ("AGENTS.md", "dot_agents/AGENTS.md"):
        if (agents_path := root / agents_rel).is_file():
            agents_text, read_errors = read_utf8(agents_path, agents_rel)
            findings.extend(read_errors)
            if agents_text is not None:
                warnings.extend(bullet_density_warnings(agents_rel, agents_text))
    try:
        context = cb.context_report(root, source=root)
        for scope, b in context["budgets"].items():
            if not b["passed"]:
                head = f"{scope} AGENTS.md + skill discovery contains {b['estimated_tokens']} estimated tokens"
                findings.append(f"{head}; must be below {cb.CONTEXT_TOKEN_LIMIT}; {_BUDGET_HINT}")
        for scope, b in context["subagent_budgets"].items():
            if not b["passed"]:
                head = f"{scope} subagent discovery contains {b['estimated_tokens']} estimated tokens"
                findings.append(f"{head}; must be below {cb.SUBAGENT_TOKEN_LIMIT}; {_BUDGET_HINT}")
        for item in context["duplicates"]:
            paths = ", ".join(relative_posix(root, Path(p)) for p in item["paths"])
            findings.append(f"agent context: duplicate skill name {item['name']!r} in {paths}; {cb.DUPLICATE_GUIDANCE}")
        for item in context["duplicate_subagents"]:
            paths = ", ".join(relative_posix(root, Path(p)) for p in item["paths"])
            findings.append(
                f"agent context: duplicate subagent name {item['name']!r} in {paths}; {cb.DUPLICATE_SUBAGENT_GUIDANCE}"
            )
    except DotError as error:
        findings.append(f"agent context: {error}")
    findings.extend(starter_template_findings(root))
    return sorted(set(findings)), sorted(set(warnings)), len(discovered)


def repository_report(root: Path) -> tuple[list[str], list[str]]:
    """Return `(errors, warnings)` for deterministic invariants and advisory length smells."""
    errors, warnings, _ = _repository_check(root)
    return errors, warnings


def repository_findings(root: Path) -> list[str]:
    """Return blocking catalog, package, and discovery-budget findings."""
    return _repository_check(root)[0]


def repository_warnings(root: Path) -> list[str]:
    """Return non-blocking advisory length and density warnings."""
    return _repository_check(root)[1]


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
            before, index = len(errors), _guide_index(path.parent, root, errors)
            new = text.split(GUIDE_START, 1)[0] + index + text.split(GUIDE_END, 1)[1]
            if len(errors) == before and new != text:
                updates.append((path, new, mode, relative_posix(root, path)))
    starter_updates, starter_errors = plan_starter_sync(root)
    errors.extend(starter_errors)
    for path, updated, mode, rel in () if errors else (*updates, *starter_updates):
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
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False, suggest_on_error=True)
    parser.add_argument(
        "--sync", action="store_true", help="refresh marked guide indexes and shared repo-core starter blocks"
    )
    if parser.parse_args().sync:
        return _sync_guides(ROOT)
    findings, warnings, count = _repository_check(ROOT)
    if warnings:
        sys.stderr.write("".join(f"warning: {w}\n" for w in warnings))
    if findings:
        sys.stderr.write("".join(f"error: {f}\n" for f in findings))
        return 1
    suffix = f" ({len(warnings)} advisory warning(s))" if warnings else ""
    sys.stdout.write(f"Validated {count} first-party skills{suffix}.\n")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
