"""Catalog discovery, strict frontmatter parsing, and host subagent shadowing checks."""

from __future__ import annotations

import json
import re
from collections.abc import Iterator
from dataclasses import asdict, dataclass
from pathlib import Path
from typing import Any, Literal

import yaml
from yaml.constructor import ConstructorError
from yaml.resolver import BaseResolver

from fmind_dot.errors import DotError

MAX_INPUT_BYTES = 1 << 20
Scope = Literal["global", "local"]
EntryKind = Literal["agents", "skill", "subagent"]
_FRONTMATTER_FENCE_RE = re.compile(r"---[ \t]*")


def estimated_tokens(characters: int) -> int:
    return (characters + 3) // 4


@dataclass(frozen=True)
class ContextEntry:
    scope: Scope
    kind: EntryKind
    name: str
    path: str
    characters: int
    discovery_characters: int = 0

    def to_dict(self) -> dict[str, Any]:
        return asdict(self) | {
            "estimated_tokens": estimated_tokens(self.characters),
            "discovery_estimated_tokens": estimated_tokens(self.discovery_characters),
        }


def read_context_input(path: Path) -> str:
    try:
        if not path.is_file():
            raise DotError(f"context input is not a regular file: {path}; repair the file or link")
        with path.open("rb") as stream:
            data = stream.read(MAX_INPUT_BYTES + 1)
        if len(data) > MAX_INPUT_BYTES:
            raise DotError(f"context input exceeds 1 MiB: {path}; split it before measuring")
        return data.decode("utf-8")
    except (OSError, UnicodeError) as error:
        raise DotError(f"cannot read context input: {path}; check its link, permissions, and UTF-8 encoding") from error


class UniqueKeySafeLoader(yaml.SafeLoader):
    """Reject duplicate YAML mapping keys so shadowed frontmatter names fail closed."""


def _construct_unique_mapping(loader: UniqueKeySafeLoader, node: yaml.Node, deep: bool = False) -> dict[Any, Any]:
    if not isinstance(node, yaml.MappingNode):
        raise ConstructorError(None, None, f"expected a mapping node, but found {type(node).__name__}", node.start_mark)
    loader.flatten_mapping(node)
    mapping: dict[Any, Any] = {}
    for key_node, value_node in node.value:
        key = loader.construct_object(key_node, deep=True)
        try:
            seen = key in mapping
        except TypeError as error:
            raise ConstructorError(
                "while constructing a mapping", node.start_mark, "found unhashable key", key_node.start_mark
            ) from error
        if seen:
            raise ConstructorError(
                "while constructing a mapping", node.start_mark, f"duplicate YAML key {key!r}", key_node.start_mark
            )
        mapping[key] = loader.construct_object(value_node, deep=deep)
    return mapping


UniqueKeySafeLoader.add_constructor(BaseResolver.DEFAULT_MAPPING_TAG, _construct_unique_mapping)


def parse_frontmatter(text: str, path: Path | str) -> tuple[dict[str, Any], str]:
    lines = text.removeprefix("\ufeff").replace("\r\n", "\n").splitlines()
    if not lines or _FRONTMATTER_FENCE_RE.fullmatch(lines[0]) is None:
        raise DotError(f"{path}: frontmatter must be bounded by --- lines")
    closing = next((i for i in range(1, len(lines)) if _FRONTMATTER_FENCE_RE.fullmatch(lines[i])), None)
    if closing is None:
        raise DotError(f"{path}: frontmatter must be bounded by --- lines")
    raw, body = "\n".join(lines[1:closing]), "\n".join(lines[closing + 1 :])
    try:
        metadata = yaml.load(raw, Loader=UniqueKeySafeLoader)  # noqa: S506 - SafeLoader subclass
    except (yaml.YAMLError, RecursionError) as error:
        raise DotError(f"{path}: invalid frontmatter; repair its YAML") from error
    if not isinstance(metadata, dict) or not all(isinstance(key, str) for key in metadata):
        raise DotError(f"{path}: frontmatter must be a string-keyed mapping")
    return metadata, body


def _skill_entry(path: Path, scope: Scope, catalog: Path) -> ContextEntry:
    text = read_context_input(path)
    metadata, _ = parse_frontmatter(text, path)
    name, description = metadata.get("name"), metadata.get("description")
    if not isinstance(name, str) or name != path.parent.name:
        raise DotError(f"invalid skill name: {path}; match its directory name")
    if not isinstance(description, str) or not description.strip():
        raise DotError(f"missing skill description: {path}; describe its capability and trigger")
    prefix = "~/.agents/skills" if scope == "global" else ".agents/skills"
    index_line = f"- {name}: {' '.join(description.split())} (file: {prefix}/{path.relative_to(catalog).as_posix()})\n"
    return ContextEntry(scope, "skill", name, str(path), len(text), len(index_line))


def _subagent_entry(path: Path, scope: Scope) -> ContextEntry:
    text = read_context_input(path)
    metadata, _ = parse_frontmatter(text, path)
    name, description = metadata.get("name"), metadata.get("description")
    if not isinstance(name, str) or name != path.stem:
        raise DotError(f"invalid subagent name: {path}; match its file stem")
    if not isinstance(description, str) or not description.strip():
        raise DotError(f"missing subagent description: {path}; describe its role and scope")
    return ContextEntry(
        scope, "subagent", name, str(path), len(text), len(f"- {name}: {' '.join(description.split())}\n")
    )


def walk_catalog(
    root: Path,
    label: str,
    *,
    skip_dirs: frozenset[str] = frozenset(),
    skip_underscore: bool = False,
    include_hidden: bool = False,
) -> Iterator[Path]:
    if not root.exists() and not root.is_symlink():
        return
    if not root.is_dir():
        raise DotError(f"invalid {label} directory: {root}; repair or remove the broken link")
    pending: list[tuple[Path, frozenset[Path]]] = [(root, frozenset())]
    while pending:
        directory, ancestors = pending.pop()
        if (resolved := directory.resolve()) in ancestors:
            raise DotError(f"cyclic {label} directory: {directory}; remove the recursive link")
        try:
            children = sorted(directory.iterdir())
        except OSError as error:
            raise DotError(f"cannot inspect {label} directory: {directory}; check its permissions") from error
        for path in children:
            if (not include_hidden and path.name.startswith(".")) or path.name in skip_dirs:
                continue
            if path.is_symlink() and not path.exists():
                raise DotError(f"broken {label} link: {path}; repair or remove the retired link")
            if skip_underscore and path.name.startswith("_"):
                continue
            if path.is_dir():
                pending.append((path, ancestors | {resolved}))
            else:
                yield path


def scope_entries(agents: Path | None, skills: Path, subagents: Path, scope: Scope) -> list[ContextEntry]:
    entries = (
        [ContextEntry(scope, "agents", "AGENTS.md", str(agents), len(read_context_input(agents)))]
        if agents is not None and (agents.exists() or agents.is_symlink())
        else []
    )
    entries.extend(
        _skill_entry(path, scope, skills)
        for path in walk_catalog(skills, "skill", skip_dirs=frozenset({"synced"}))
        if path.name == "SKILL.md"
    )
    entries.extend(
        _subagent_entry(path, scope)
        for path in walk_catalog(subagents, "subagent", skip_underscore=True)
        if path.suffix == ".md"
    )
    return entries


def dedupe_entries(entries: list[ContextEntry]) -> list[ContextEntry]:
    """Keep the first entry for each resolved path while preserving original order."""
    seen: set[Path] = set()
    unique: list[ContextEntry] = []
    for entry in entries:
        resolved = Path(entry.path).resolve()
        if resolved not in seen:
            seen.add(resolved)
            unique.append(entry)
    return unique


def duplicate_entries(entries: list[ContextEntry], kind: EntryKind) -> list[dict[str, Any]]:
    """Return sorted duplicate names and paths for one catalog entry kind."""
    by_name: dict[str, list[str]] = {}
    for entry in entries:
        if entry.kind == kind:
            by_name.setdefault(entry.name, []).append(entry.path)
    return [{"name": name, "paths": paths} for name, paths in sorted(by_name.items()) if len(paths) > 1]


def _host_agent_names(path: Path, root: Path) -> set[str]:
    names: set[str] = set()
    lower_name = path.name.lower()
    if lower_name.endswith(".agent.md"):
        names.add(path.name[: -len(".agent.md")])
    elif lower_name == "agent.md" and path.parent != root:
        names.add(path.parent.name)
    else:
        names.add(path.stem)
    text = read_context_input(path)
    lines = text.removeprefix("\ufeff").replace("\r\n", "\n").splitlines()
    if lines and _FRONTMATTER_FENCE_RE.fullmatch(lines[0]):
        meta, _ = parse_frontmatter(text, path)
        declared = meta.get("name")
        if isinstance(declared, str) and declared.strip():
            names.add(declared.strip())
    return names


def _reject_duplicate_json_keys(pairs: list[tuple[str, Any]]) -> dict[str, Any]:
    obj: dict[str, Any] = {}
    for key, value in pairs:
        if key in obj:
            raise DotError(f"duplicate JSON key {key!r} in agents manifest")
        obj[key] = value
    return obj


def _parse_manifest_raw_items(manifest: Path, parsed: object) -> list[Any]:
    if isinstance(parsed, list):
        return parsed
    if not isinstance(parsed, dict):
        raise DotError(f"{manifest}: agents.json must be a JSON object or array")
    if unknown := set(parsed) - {"entries", "directories"}:
        raise DotError(f"{manifest}: unsupported agents.json keys ({', '.join(sorted(unknown))}); inspect it")
    raw_items: list[Any] = []
    for key in ("entries", "directories"):
        if (val := parsed.get(key)) is not None:
            if not isinstance(val, list):
                raise DotError(f"{manifest}: {key} must be a list")
            raw_items.extend(val)
    return raw_items


def _extract_manifest_path(manifest: Path, item: object) -> str:
    raw_path: object
    if isinstance(item, str):
        raw_path = item
    elif isinstance(item, dict):
        if extra := set(item) - {"path", "dir", "include_only", "exclude"}:
            raise DotError(f"{manifest}: unsupported entry keys ({', '.join(sorted(extra))})")
        if "path" in item and "dir" in item:
            raise DotError(f"{manifest}: entry must not specify both 'path' and 'dir'")
        raw_path = item.get("path") if "path" in item else item.get("dir")
    else:
        raise DotError(f"{manifest}: invalid entry in agents.json")
    if not isinstance(raw_path, str) or not raw_path.strip() or raw_path.startswith("~"):
        raise DotError(f"{manifest}: agents.json path must stay relative inside the repository")
    return raw_path


def _resolve_manifest_candidates(manifest: Path, project: Path, project_resolved: Path, raw_path: str) -> list[Path]:
    candidate = Path(raw_path)
    parts = tuple(p for p in candidate.parts if p != ".")
    pure_parent = bool(parts) and parts[0] == ".." and ".." not in parts[1:]
    manifest_dir = manifest.parent
    bases: tuple[Path | None, ...] = (manifest_dir, project) if not candidate.is_absolute() else (None,)
    manifest_exists = False
    resolved_list: list[Path] = []
    for base in bases:
        target = (base / candidate) if base is not None else candidate
        try:
            resolved = target.resolve(strict=False)
        except OSError as error:
            raise DotError(f"{manifest}: cannot resolve agents.json path") from error
        if not resolved.is_relative_to(project_resolved):
            if base != project or not pure_parent:
                raise DotError(f"{manifest}: agents.json points outside the repository; inspect or remove it")
            continue
        if base == manifest_dir:
            manifest_exists = target.exists() or target.is_symlink()
        elif manifest_exists and target.exists() and not target.is_dir():
            continue
        resolved_list.append(resolved)
    return resolved_list


def project_agents_manifest_dirs(project: Path) -> list[Path]:
    """Inspect .agents/agents.json fail-closed and return declared in-repo agent directories."""
    manifest = project / ".agents/agents.json"
    if not manifest.exists() and not manifest.is_symlink():
        return []
    if manifest.is_symlink() or not manifest.is_file():
        raise DotError(f"{manifest}: invalid or symlinked agents manifest; inspect or remove it")
    try:
        parsed = json.loads(read_context_input(manifest), object_pairs_hook=_reject_duplicate_json_keys)
    except json.JSONDecodeError as error:
        raise DotError(f"{manifest}: invalid JSON in agents manifest; inspect or remove it") from error
    project_resolved = project.resolve()
    dirs: list[Path] = []
    for item in _parse_manifest_raw_items(manifest, parsed):
        raw_path = _extract_manifest_path(manifest, item)
        for resolved in _resolve_manifest_candidates(manifest, project, project_resolved, raw_path):
            if resolved not in dirs:
                dirs.append(resolved)
    return dirs


def duplicate_subagents(project: Path, entries: list[ContextEntry]) -> list[dict[str, Any]]:
    """Detect duplicate subagent names across supagents/ catalogs and repo-local host agent directories/manifests."""
    display_by_lower: dict[str, str] = {}
    by_lower: dict[str, list[str]] = {}
    resolved_by_lower: dict[str, set[Path]] = {}
    for entry in entries:
        if entry.kind == "subagent":
            low = entry.name.lower()
            display_by_lower.setdefault(low, entry.name)
            by_lower.setdefault(low, []).append(entry.path)
            resolved_by_lower.setdefault(low, set()).add(Path(entry.path).resolve())
    manifest_dirs = project_agents_manifest_dirs(project)
    global_lowers = {entry.name.lower() for entry in entries if entry.kind == "subagent" and entry.scope == "global"}
    if global_lowers:
        for host_dir in (
            project / ".agents/agents",
            project / ".github/agents",
            project / ".pi/agents",
            *manifest_dirs,
        ):
            for path in walk_catalog(host_dir, "host agent", skip_underscore=False, include_hidden=True):
                if path.suffix.lower() != ".md":
                    continue
                resolved = path.resolve()
                for low in sorted({n.lower() for n in _host_agent_names(path, host_dir) if n.lower() in global_lowers}):
                    if resolved not in resolved_by_lower[low]:
                        resolved_by_lower[low].add(resolved)
                        by_lower[low].append(str(path))
    return [
        {"name": display_by_lower[low], "paths": paths}
        for low, paths in sorted(by_lower.items(), key=lambda pair: display_by_lower[pair[0]])
        if len(paths) > 1
    ]
