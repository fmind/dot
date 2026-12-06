"""Antigravity global manifest and hook command isolation checks."""

from __future__ import annotations

import json
import os
import re
import shlex
import shutil
import stat
from pathlib import Path

from fmind_dot.config import expand_path

_AGY_MANIFESTS = (
    ("~/.gemini/config/skills.json", "skills.json", "skills", True),
    ("~/.gemini/config/plugins.json", "plugins.json", "plugins", False),
    ("~/.gemini/config/agents.json", "agents.json", "agents", False),
    ("~/.gemini/config/rules.json", "rules.json", "rules", False),
)
_AGY_HOOKS_JSON = "~/.gemini/config/hooks.json"
_SKILL_PATH_KEYS = frozenset({"path", "paths", "inherits", "directories", "dirs", "entries"})
_MANIFEST_IGNORED_KEYS = frozenset({"$schema", "include_only", "exclude"})
_MAX_AGY_JSON_BYTES = 1024 * 1024
_FORBIDDEN_CMD_CHARS = frozenset("\x00\n\r`$;|&<>(){}[]*?")
_DISALLOWED_HEADS = frozenset(
    {".", "bash", "command", "dash", "env", "eval", "exec", "fish", "ksh", "sh", "source", "xargs", "zsh"}
)
_INTERPRETER_RE = re.compile(
    r"^(?:python(?:\d+(?:\.\d+)*)?|node(?:\d+)?|ruby(?:\d+(?:\.\d+)*)?|perl(?:\d+)?|bun|deno)$"
)
_EVAL_FLAGS = frozenset({"-c", "-e", "-m", "-p", "--eval", "--print"})


def same_file(path: Path, target: Path) -> bool:
    """Return True when two paths resolve to the same inode without raising on OSError."""
    try:
        return path.samefile(target)
    except OSError:
        return False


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
        values, has_unknown = [], False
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
    return [], node not in (None, False)


def _collect_hook_commands(node: object) -> list[object]:
    if isinstance(node, dict):
        out: list[object] = []
        if "url" in node or (isinstance(node.get("type"), str) and node["type"] != "command"):
            out.append(None)
        for k, v in node.items():
            if k == "command":
                out.append(v)
            elif k not in {"type", "url"}:
                out.extend(_collect_hook_commands(v))
        return out
    if isinstance(node, list):
        return [cmd for item in node for cmd in _collect_hook_commands(item)]
    return []


def _load_agy_json(path: Path, label: str, expected_types: type | tuple[type, ...]) -> tuple[object | None, list[str]]:
    issues: list[str] = []
    try:
        info = path.lstat()
    except FileNotFoundError:
        return None, []
    except OSError:
        return None, [f"{label} unreadable or symlink"]
    if stat.S_ISLNK(info.st_mode):
        return None, [f"{label} unreadable or symlink"]
    if not stat.S_ISREG(info.st_mode):
        return None, [f"{label} is not a regular file"]
    if info.st_uid != os.getuid():
        return None, [f"{label} not owned by current user"]
    if stat.S_IMODE(info.st_mode) & ~0o600 != 0:
        issues.append(f"{label} permissions too open (expected 0600)")
    if info.st_size > _MAX_AGY_JSON_BYTES:
        return None, [*issues, f"{label} exceeds size limit"]
    try:
        parsed = json.loads(path.read_text(encoding="utf-8"))
    except OSError, UnicodeDecodeError, json.JSONDecodeError, RecursionError:
        return None, [*issues, f"{label} unreadable or invalid JSON"]
    if not isinstance(parsed, expected_types):
        return None, [*issues, f"{label} unreadable or invalid JSON"]
    return parsed, issues


def _is_safe_dir_stat(pinfo: os.stat_result, uid: int, *, write_mask: int = 0o022) -> bool:
    if pinfo.st_uid not in (0, uid):
        return False
    return not (
        stat.S_IMODE(pinfo.st_mode) & write_mask != 0 and not (pinfo.st_uid == 0 and pinfo.st_mode & stat.S_ISVTX)
    )


def _is_safe_path(raw: str, uid: int, *, require_file: bool = False, write_mask: int = 0o022) -> bool:
    if "\x00" in raw or not (raw.startswith(("/", "~/")) or raw == "~"):
        return False
    path = expand_path(raw)
    if ".." in path.parts:
        return False
    try:
        resolved = path.resolve(strict=True)
        info = resolved.stat()
        parents = [parent.stat() for parent in dict.fromkeys((*path.parents, *resolved.parents))]
    except OSError, ValueError:
        return False
    if require_file:
        if not stat.S_ISREG(info.st_mode):
            return False
    elif not (stat.S_ISREG(info.st_mode) or stat.S_ISDIR(info.st_mode)):
        return False
    if info.st_uid not in (0, uid) or stat.S_IMODE(info.st_mode) & write_mask != 0:
        return False
    return all(_is_safe_dir_stat(pinfo, uid, write_mask=write_mask) for pinfo in parents)


def _parse_hook_tokens(cmd: object) -> list[str] | None:
    if isinstance(cmd, list):
        if cmd and all(isinstance(t, str) and t and not (_FORBIDDEN_CMD_CHARS & set(t)) for t in cmd):
            return list(cmd)
        return None
    if isinstance(cmd, str) and cmd.strip() and not (_FORBIDDEN_CMD_CHARS & set(cmd)):
        try:
            return shlex.split(cmd) or None
        except ValueError:
            return None
    return None


def _is_blocked_interp_flag(tok: str) -> bool:
    return (
        tok == "-"
        or tok in _EVAL_FLAGS
        or tok.startswith(("--eval=", "--print="))
        or (tok.startswith("-") and not tok.startswith("--") and bool(set(tok[1:]) & {"c", "e", "m"}))
    )


def _is_safe_hook_arg(tok: str, uid: int) -> bool:
    if tok.startswith(("http://", "https://", "@")) or tok in {".", ".."}:
        return False
    if "=" in tok and tok.startswith("-"):
        _, _, val = tok.partition("=")
        return not ("/" in val or val.startswith("~") or val in {".", ".."}) or _is_safe_path(val, uid)
    return not ("/" in tok or tok.startswith("~")) or _is_safe_path(tok, uid)


def _is_safe_hook_command(cmd: object, uid: int) -> bool:
    """Validate a global hook command: no shell wrappers, eval flags, relative scripts, URLs, or writable targets."""
    tokens = _parse_hook_tokens(cmd)
    if not tokens:
        return False
    head = tokens[0]
    if head.startswith(("-", "+")) or "=" in head:
        return False
    explicit_head = "/" in head or head.startswith("~")
    head_path = head if explicit_head else shutil.which(head)
    if head_path is None or not _is_safe_path(
        head_path, uid, require_file=True, write_mask=0o022 if explicit_head else 0o002
    ):
        return False
    head_name = Path(head).name
    if head_name in _DISALLOWED_HEADS:
        return False
    is_interp = bool(_INTERPRETER_RE.match(head_name))
    seen_script = False
    for tok in tokens[1:]:
        if is_interp and not seen_script:
            if _is_blocked_interp_flag(tok):
                return False
            if not tok.startswith("-"):
                if not _is_safe_path(tok, uid, require_file=True):
                    return False
                seen_script = True
        elif not _is_safe_hook_arg(tok, uid):
            return False
    return not is_interp or seen_script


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
    issues: list[str] = []
    for raw_path, label, kind, allow_shared in _AGY_MANIFESTS:
        issues.extend(
            _inspect_agy_manifest(
                expand_path(raw_path), label, kind, allowed_target=shared_skills if allow_shared else None
            )
        )
    parsed_hooks, hook_issues = _load_agy_json(expand_path(_AGY_HOOKS_JSON), "hooks.json", dict)
    issues.extend(hook_issues)
    if parsed_hooks is not None:
        uid = os.getuid()
        bad_hooks = sum(1 for cmd in _collect_hook_commands(parsed_hooks) if not _is_safe_hook_command(cmd, uid))
        if bad_hooks:
            issues.append(f"hooks.json references {bad_hooks} invalid, relative, missing, or writable command(s)")
    return issues
