"""Antigravity global manifest and hook command isolation checks."""

from __future__ import annotations

import json
import os
import re
import shlex
import stat
from collections.abc import Sequence
from pathlib import Path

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

_DISALLOWED_HOOK_BINARIES = frozenset(
    {
        ".",
        "bash",
        "command",
        "dash",
        "env",
        "eval",
        "exec",
        "fish",
        "ksh",
        "nice",
        "nohup",
        "npx",
        "pipx",
        "sh",
        "source",
        "stdbuf",
        "timeout",
        "uvx",
        "xargs",
        "zsh",
    }
)
_DANGEROUS_HOOK_ENV = frozenset(
    {
        "BASH_ENV",
        "ENV",
        "HOME",
        "NODE_OPTIONS",
        "NODE_PATH",
        "PATH",
        "PERL5LIB",
        "PERL5OPT",
        "RUBYLIB",
        "RUBYOPT",
        "VIRTUAL_ENV",
        "XDG_CONFIG_HOME",
    }
)
_DANGEROUS_HOOK_ENV_PREFIXES = ("DYLD_", "LD_", "PYTHON", "UV_")
_FORBIDDEN_CMD_CHARS = ("\x00", "\n", "\r", "`", "$")
_SHELL_OP_CHARS = frozenset({";", "&", "|", "<", ">", "(", ")", "{", "}", "*", "?", "["})
_HOOK_ENV_NAME = re.compile(r"^[A-Za-z_][A-Za-z0-9_]*$")
_HOOK_INTERPRETER_RE = re.compile(
    r"^(?:python(?:\d+(?:\.\d+)*)?|node(?:\d+)?|ruby(?:\d+(?:\.\d+)*)?|perl(?:\d+)?|bun|deno)$"
)
_HOOK_PATH_FLAGS = frozenset(
    {
        "--config",
        "--config-file",
        "--directory",
        "--env-file",
        "--env-file-if-exists",
        "--experimental-loader",
        "--file",
        "--gui-script",
        "--import",
        "--loader",
        "--project",
        "--require",
        "--script",
        "--with-editable",
        "--with-requirements",
        "-C",
        "-f",
        "-r",
        "-s",
    }
)
_INTERP_BLOCKED_SHORT = frozenset({"c", "e", "E", "m", "p"})
_INTERP_BLOCKED_LONG = frozenset({"--eval", "--print"})
# Explicit zero-argument Python CLI flags; excludes option-taking flags (-W, -X) that consume the next token.
_PYTHON_ZERO_ARG_FLAGS = frozenset("BbIOqSsPuv")
_UV_ALLOWED_SIMPLE = frozenset(
    {"--frozen", "--isolated", "--locked", "--no-config", "--no-project", "--no-sync", "--offline", "--quiet", "-q"}
)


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
    if "\x00" in raw or not (raw.startswith(("/", "~/")) or raw == "~"):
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
    except OSError, ValueError:
        return False


def _looks_like_path(value: str) -> bool:
    return value.startswith(("~", "/")) or "/" in value or value in {".", ".."}


def _is_safe_arg(tok: str, uid: int) -> bool:
    if tok.startswith(("-C", "-f", "-s", "-r", "-I")) and len(tok) > 2:
        val = tok[2:]
        return (not _looks_like_path(val) and tok[:2] == "-I") or _is_safe_path(val, uid)
    if "=" in tok and tok.startswith("-"):
        flag, _, val = tok.partition("=")
        if flag in _HOOK_PATH_FLAGS:
            return _is_safe_path(val, uid)
        return val.startswith(("http://", "https://")) or not _looks_like_path(val) or _is_safe_path(val, uid)
    return tok.startswith(("http://", "https://")) or not _looks_like_path(tok) or _is_safe_path(tok, uid)


def _are_safe_args(tokens: Sequence[str], uid: int) -> bool:
    expect_path = False
    for tok in tokens:
        if expect_path:
            if not _is_safe_path(tok, uid):
                return False
            expect_path = False
        elif tok in _HOOK_PATH_FLAGS:
            expect_path = True
        elif not _is_safe_arg(tok, uid):
            return False
    return not expect_path


def _skip_safe_env_prefix(tokens: list[str], uid: int) -> int | None:
    idx = 0
    while idx < len(tokens) and "=" in tokens[idx]:
        name, _, val = tokens[idx].partition("=")
        if not _HOOK_ENV_NAME.fullmatch(name):
            break
        upper = name.upper()
        if upper in _DANGEROUS_HOOK_ENV or upper.startswith(_DANGEROUS_HOOK_ENV_PREFIXES):
            return None
        if _looks_like_path(val) and not _is_safe_path(val, uid):
            return None
        idx += 1
    return idx


def _validate_uv_hook(tokens: list[str], uid: int) -> bool:
    """Require isolated `uv run --no-config` with either `--script <safe-path>` or `--no-project <cmd>`."""
    if len(tokens) < 3 or tokens[1] != "run":
        return False
    no_config = no_project = False
    idx = 2
    while idx < len(tokens) and tokens[idx].startswith("-"):
        tok = tokens[idx]
        if tok == "--":
            idx += 1
            break
        if tok in _UV_ALLOWED_SIMPLE:
            no_config = no_config or tok == "--no-config"
            no_project = no_project or tok == "--no-project"
            idx += 1
        elif tok in {"--script", "--gui-script", "-s"}:
            return (
                no_config
                and idx + 1 < len(tokens)
                and _is_safe_path(tokens[idx + 1], uid)
                and _are_safe_args(tokens[idx + 2 :], uid)
            )
        elif tok.startswith(("--script=", "--gui-script=")):
            _, _, val = tok.partition("=")
            return no_config and _is_safe_path(val, uid) and _are_safe_args(tokens[idx + 1 :], uid)
        else:
            return False
    return no_config and no_project and idx < len(tokens) and _validate_hook_tokens(tokens[idx:], uid)


def _validate_interpreter_args(args: Sequence[str], *, is_python: bool, uid: int) -> bool:
    """Require interpreters to invoke an explicit safe script path; reject inline code and unknown flags."""
    for idx, tok in enumerate(args):
        if tok == "-":
            return False
        if tok.startswith("-"):
            if tok in _INTERP_BLOCKED_LONG or tok.startswith(("--eval=", "--print=")):
                return False
            if tok in _HOOK_PATH_FLAGS or (not is_python and tok == "-I"):
                return False
            if not tok.startswith("--") and any(ch in _INTERP_BLOCKED_SHORT for ch in tok[1:]):
                return False
            if not is_python or len(tok) < 2 or tok.startswith("--") or not set(tok[1:]) <= _PYTHON_ZERO_ARG_FLAGS:
                return False
            continue
        return _is_safe_path(tok, uid) and _are_safe_args(args[idx + 1 :], uid)
    return False


def _validate_hook_tokens(tokens: list[str], uid: int) -> bool:
    idx = _skip_safe_env_prefix(tokens, uid)
    if idx is None or idx >= len(tokens):
        return False
    head = tokens[idx]
    head_name = Path(head).name
    if head.startswith(("-", "+")) or head_name in _DISALLOWED_HOOK_BINARIES:
        return False
    if _looks_like_path(head) and not _is_safe_path(head, uid):
        return False
    if head_name == "uv":
        return _validate_uv_hook(tokens[idx:], uid)
    if _HOOK_INTERPRETER_RE.fullmatch(head_name):
        return _validate_interpreter_args(tokens[idx + 1 :], is_python=head_name.startswith("python"), uid=uid)
    return _are_safe_args(tokens[idx + 1 :], uid)


def _is_safe_hook_command(cmd: object, uid: int) -> bool:
    """Validate a global hook command: no shell operators, dangerous env overrides, relative paths, or writable targets."""
    if isinstance(cmd, list):
        if not cmd or not all(isinstance(t, str) and t for t in cmd):
            return False
        if any(any(ch in t for ch in _FORBIDDEN_CMD_CHARS) or any(ch in _SHELL_OP_CHARS for ch in t) for t in cmd):
            return False
        tokens = list(cmd)
    elif isinstance(cmd, str) and cmd.strip() and not any(ch in cmd for ch in _FORBIDDEN_CMD_CHARS):
        if any(ch in cmd for ch in _SHELL_OP_CHARS):
            return False
        try:
            tokens = shlex.split(cmd)
        except ValueError:
            return False
    else:
        return False
    if not tokens or not all(tokens):
        return False
    return _validate_hook_tokens(tokens, uid)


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
