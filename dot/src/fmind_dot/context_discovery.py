"""Catalog discovery, strict frontmatter parsing, and host subagent shadowing checks."""

from __future__ import annotations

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
    """Estimate token count using a 4-characters-per-token ceiling."""
    return (characters + 3) // 4


@dataclass(frozen=True)
class ContextEntry:
    """One measured AGENTS.md, skill, or subagent file in a scope."""

    scope: Scope
    kind: EntryKind
    name: str
    path: str
    characters: int
    discovery_characters: int = 0

    def to_dict(self) -> dict[str, Any]:
        """Serialize the entry with estimated body and discovery token counts."""
        return asdict(self) | {
            "estimated_tokens": estimated_tokens(self.characters),
            "discovery_estimated_tokens": estimated_tokens(self.discovery_characters),
        }


def read_context_input(path: Path) -> str:
    """Read a bounded UTF-8 file up to MAX_INPUT_BYTES, failing closed on bad links or size."""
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


def _construct_unique_mapping(loader: UniqueKeySafeLoader, node: yaml.Node, *, deep: bool = False) -> dict[Any, Any]:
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
    """Parse strict YAML frontmatter bounded by --- fences and return metadata plus body."""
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
    """Yield regular files under a catalog directory while detecting cycles and broken links."""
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
    """Collect AGENTS.md, skill, and subagent entries for one scope."""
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
    """Return sorted case-insensitive duplicate names and paths for one catalog entry kind."""
    display_by_lower: dict[str, str] = {}
    by_lower: dict[str, list[str]] = {}
    for entry in entries:
        if entry.kind == kind:
            low = entry.name.lower()
            display_by_lower.setdefault(low, entry.name)
            by_lower.setdefault(low, []).append(entry.path)
    return [
        {"name": display_by_lower[low], "paths": paths}
        for low, paths in sorted(by_lower.items(), key=lambda pair: display_by_lower[pair[0]])
        if len(paths) > 1
    ]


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


def duplicate_subagents(project: Path, entries: list[ContextEntry]) -> list[dict[str, Any]]:
    """Detect duplicate subagent names across supagents/ catalogs and repo-local host agent directories."""
    manifest = project / ".agents/agents.json"
    if manifest.exists() or manifest.is_symlink():
        raise DotError(f"{manifest}: unsupported project agents.json manifest; inspect or remove it")
    display_by_lower: dict[str, str] = {}
    by_lower: dict[str, list[str]] = {}
    resolved_by_lower: dict[str, set[Path]] = {}
    for entry in entries:
        if entry.kind == "subagent":
            low = entry.name.lower()
            display_by_lower.setdefault(low, entry.name)
            by_lower.setdefault(low, []).append(entry.path)
            resolved_by_lower.setdefault(low, set()).add(Path(entry.path).resolve())
    global_lowers = {entry.name.lower() for entry in entries if entry.kind == "subagent" and entry.scope == "global"}
    if global_lowers:
        for host_dir in (project / ".agents/agents", project / ".github/agents", project / ".pi/agents"):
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
