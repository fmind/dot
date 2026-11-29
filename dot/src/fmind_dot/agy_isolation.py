"""Antigravity global manifest and hook command isolation checks."""

import json
import os
import stat
from pathlib import Path

from fmind_dot.agy_hooks import is_safe_hook_command
from fmind_dot.config import expand_path

_AGY_SKILLS_JSON = "~/.gemini/config/skills.json"
_AGY_PLUGINS_JSON = "~/.gemini/config/plugins.json"
_AGY_AGENTS_JSON = "~/.gemini/config/agents.json"
_AGY_RULES_JSON = "~/.gemini/config/rules.json"
_AGY_HOOKS_JSON = "~/.gemini/config/hooks.json"

_SKILL_PATH_KEYS = frozenset({"path", "paths", "inherits", "directories", "dirs", "entries"})
_MANIFEST_IGNORED_KEYS = frozenset({"$schema", "include_only", "exclude"})
_MAX_SYMLINK_HOPS = 40
_MAX_AGY_JSON_BYTES = 1024 * 1024


def same_file(path: Path, target: Path) -> bool:
    """Return True when two paths resolve to the same inode without raising on OSError."""
    try:
        return path.samefile(target)
    except OSError:
        return False


def _collect_dict_paths(node: dict[object, object], *, under_path_key: bool) -> tuple[list[str], bool]:
    values: list[str] = []
    has_unknown = False
    for k, v in node.items():
        if k in _MANIFEST_IGNORED_KEYS:
            continue
        if k in _SKILL_PATH_KEYS or under_path_key:
            sub_vals, sub_unknown = _collect_manifest_paths(v, under_path_key=True)
            values.extend(sub_vals)
            has_unknown = has_unknown or sub_unknown
        elif v not in (None, "", [], {}):
            has_unknown = True
    return values, has_unknown


def _collect_manifest_paths(node: object, *, under_path_key: bool = False) -> tuple[list[str], bool]:
    """Collect registered paths and report whether unrecognized non-empty global entries exist."""
    if isinstance(node, str):
        stripped = node.strip()
        return ([stripped], False) if (stripped and under_path_key) else ([], bool(stripped))
    if isinstance(node, list):
        values: list[str] = []
        has_unknown = False
        for item in node:
            sub_vals, sub_unknown = _collect_manifest_paths(item, under_path_key=under_path_key)
            values.extend(sub_vals)
            has_unknown = has_unknown or sub_unknown
        return values, has_unknown
    if isinstance(node, dict):
        return _collect_dict_paths(node, under_path_key=under_path_key)
    return [], node not in (None, False)


def _collect_hook_commands(node: object) -> list[object]:
    values: list[object] = []
    if isinstance(node, dict):
        for k, v in node.items():
            if k == "command":
                values.append(v)
            else:
                values.extend(_collect_hook_commands(v))
    elif isinstance(node, list):
        for item in node:
            values.extend(_collect_hook_commands(item))
    return values


def _load_agy_json(path: Path, label: str, expected_types: type | tuple[type, ...]) -> tuple[object | None, list[str]]:
    issues: list[str] = []
    try:
        fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    except FileNotFoundError:
        return None, []
    except OSError:
        return None, [f"{label} unreadable or symlink"]
    try:
        with os.fdopen(fd, "rb") as stream:
            info = os.fstat(stream.fileno())
            if not stat.S_ISREG(info.st_mode):
                return None, [f"{label} is not a regular file"]
            if info.st_uid != os.getuid():
                return None, [f"{label} not owned by current user"]
            if stat.S_IMODE(info.st_mode) & ~0o600 != 0:
                issues.append(f"{label} permissions too open (expected 0600)")
            raw = stream.read(_MAX_AGY_JSON_BYTES + 1)
    except OSError:
        return None, [f"{label} unreadable"]
    if len(raw) > _MAX_AGY_JSON_BYTES:
        return None, [*issues, f"{label} exceeds size limit"]
    try:
        parsed = json.loads(raw.decode("utf-8"))
    except UnicodeDecodeError, json.JSONDecodeError, RecursionError:
        return None, [*issues, f"{label} unreadable or invalid JSON"]
    if not isinstance(parsed, expected_types):
        return None, [*issues, f"{label} unreadable or invalid JSON"]
    return parsed, issues


def _is_safe_dir(info: os.stat_result, uid: int) -> bool:
    if not stat.S_ISDIR(info.st_mode) or info.st_uid not in (0, uid):
        return False
    return stat.S_IMODE(info.st_mode) & 0o022 == 0 or (info.st_uid == 0 and bool(info.st_mode & stat.S_ISVTX))


def _walk_safe_hops(path: Path, uid: int) -> bool:
    cur, pending, hops = Path(path.anchor), list(path.parts[1:]), 0
    while pending:
        part = pending.pop(0)
        if part in ("", "."):
            continue
        if part == "..":
            cur = cur.parent
            continue
        nxt = cur / part
        linfo = nxt.lstat()
        if stat.S_ISLNK(linfo.st_mode):
            hops += 1
            if linfo.st_uid not in (0, uid) or hops > _MAX_SYMLINK_HOPS:
                return False
            link_target = nxt.readlink()
            if link_target.is_absolute():
                cur, pending = Path(link_target.anchor), [*link_target.parts[1:], *pending]
            else:
                pending = [*link_target.parts, *pending]
            continue
        if pending and not _is_safe_dir(linfo, uid):
            return False
        cur = nxt
    return True


def _is_safe_path(raw: str, uid: int) -> bool:
    if not (raw.startswith(("/", "~/")) or raw == "~"):
        return False
    path = expand_path(raw)
    if ".." in path.parts:
        return False
    try:
        if not _walk_safe_hops(path, uid):
            return False
        resolved = path.resolve(strict=True)
        info = resolved.stat()
        if not (stat.S_ISREG(info.st_mode) or stat.S_ISDIR(info.st_mode)):
            return False
        if info.st_uid not in (0, uid) or stat.S_IMODE(info.st_mode) & 0o022 != 0:
            return False
        return all(_is_safe_dir(parent.stat(), uid) for parent in resolved.parents)
    except OSError:
        return False


def _is_safe_hook_command(cmd: object, uid: int) -> bool:
    return is_safe_hook_command(cmd, uid, _is_safe_path)


def _inspect_agy_manifest(path: Path, label: str, kind: str, *, allowed_target: Path | None) -> list[str]:
    parsed, issues = _load_agy_json(path, label, (dict, list))
    if parsed is None:
        return issues
    raw_paths, has_unknown = _collect_manifest_paths(parsed, under_path_key=isinstance(parsed, list))
    external = sum(1 for raw in raw_paths if allowed_target is None or not same_file(expand_path(raw), allowed_target))
    if external:
        issues.append(f"{label} registers {external} external path(s) globally (keep client {kind} project-local)")
    if has_unknown:
        issues.append(f"{label} contains unrecognized global entries (keep client {kind} project-local)")
    return issues


def inspect_agy_isolation(shared_skills: Path) -> list[str]:
    """Audit global Antigravity manifest and hook isolation under ~/.gemini/config."""
    issues = _inspect_agy_manifest(expand_path(_AGY_SKILLS_JSON), "skills.json", "skills", allowed_target=shared_skills)
    issues.extend(_inspect_agy_manifest(expand_path(_AGY_PLUGINS_JSON), "plugins.json", "plugins", allowed_target=None))
    issues.extend(_inspect_agy_manifest(expand_path(_AGY_AGENTS_JSON), "agents.json", "agents", allowed_target=None))
    issues.extend(_inspect_agy_manifest(expand_path(_AGY_RULES_JSON), "rules.json", "rules", allowed_target=None))

    parsed_hooks, hook_issues = _load_agy_json(expand_path(_AGY_HOOKS_JSON), "hooks.json", dict)
    issues.extend(hook_issues)
    if parsed_hooks is not None:
        uid = os.getuid()
        bad_hooks = sum(1 for cmd in _collect_hook_commands(parsed_hooks) if not _is_safe_hook_command(cmd, uid))
        if bad_hooks:
            issues.append(f"hooks.json references {bad_hooks} invalid, relative, missing, or writable command(s)")
    return issues
