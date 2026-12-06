"""Antigravity PreToolUse and PostToolUse security guard hook.

Loads shared rules from `~/.agents/guard-policy.json` (mirrored by Pi's `guard.ts`) and fails
closed on oversized/malformed payloads, `file:///` URIs, symlink escapes, secret/harness paths,
and destructive shell commands.
"""

from __future__ import annotations

import errno
import getpass
import json
import os
import posixpath
import re
import shutil
import stat
import subprocess
import sys
import urllib.parse
from collections.abc import Callable, Mapping
from pathlib import Path
from typing import Any

MAX_STDIN_BYTES = 8 * 1024 * 1024
MAX_COMMAND_SCAN_CHARS = 16_384
MAX_POLICY_BYTES = 512 * 1024
MAX_SYMLINK_HOPS = 16
CASE_INSENSITIVE = sys.platform == "darwin"

READ_TOOLS = frozenset(("read_file", "view_file"))
WRITE_TOOLS = frozenset(
    ("write_file", "write_to_file", "edit_file", "replace_file_content", "multi_replace_file_content")
)
SEARCH_TOOLS = frozenset(("grep_search", "find_by_name", "list_dir"))
FILE_TOOLS = READ_TOOLS | WRITE_TOOLS | SEARCH_TOOLS
PATH_KEYS = (
    "Path",
    "TargetFile",
    "AbsolutePath",
    "SearchPath",
    "DirectoryPath",
    "SearchDirectory",
    "filePath",
    "file_path",
    "FilePath",
    "Directory",
    "File",
    "path",
)
COMMAND_KEYS = ("CommandLine", "command")

_ANSI_ESCAPE_RE = re.compile(r"\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\))")
_CONTROL_RE = re.compile(r"[\x00-\x1f\x7f-\x9f]")
_URI_SCHEME_RE = re.compile(r"^[a-zA-Z][a-zA-Z0-9+.-]*:")
_SHELL_PATH_TOKEN_RE = re.compile(r"(^|[\s=:,;(&|<>{}\[`])((?:\x00home/|/)[^\s;&|)<>{}`:,\]]*)")
_SHELL_WRITE_RE = re.compile(
    r">|\b(?:rm|mv|cp|ln|tee|chmod|chown|chgrp|install|truncate|touch|dd|patch|mkdir|rmdir|unlink|shred|rsync|tar|unzip|curl|wget)\b"
    r"|\b(?:sed|perl|ruby|yq|awk)\s+(?:-[^\s]+\s+){0,3}-[^\s]*[ie]"
    r"|\b(?:python[\d.]*|node)\s+(?:-[^\s]+\s+){0,3}(?:-(?:[^\s]*[cep]|-(?:eval|print))\b|-(?:\s|$)|<<)"
)
_POLICY_CACHE: dict[str, dict[str, Any]] = {}


class PolicyError(RuntimeError):
    """Raised when the shared guard policy is missing, tampered with, or invalid."""


def _norm(value: str) -> str:
    return value.lower() if CASE_INSENSITIVE else value


def _check_safe_stat(info: os.stat_result, uid: int, *, is_dir: bool, label: str) -> None:
    ok_kind = stat.S_ISDIR(info.st_mode) if is_dir else stat.S_ISREG(info.st_mode)
    if not ok_kind:
        raise PolicyError(f"{label} has unexpected file type")
    if info.st_uid not in (0, uid) or stat.S_IMODE(info.st_mode) & 0o022 != 0:
        raise PolicyError(f"{label} has unsafe ownership or write permissions")


def _read_safe_policy_file(home_dir: str) -> dict[str, Any]:
    uid, dir_fd = os.getuid(), -1
    try:
        dir_fd = os.open(Path(home_dir) / ".agents", os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
        _check_safe_stat(os.fstat(dir_fd), uid, is_dir=True, label="guard policy directory")
        fd = os.open("guard-policy.json", os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=dir_fd)
        with os.fdopen(fd, "rb") as handle:
            info = os.fstat(handle.fileno())
            _check_safe_stat(info, uid, is_dir=False, label="guard policy")
            if (
                info.st_size > MAX_POLICY_BYTES
                or len(raw_bytes := handle.read(MAX_POLICY_BYTES + 1)) > MAX_POLICY_BYTES
            ):
                raise PolicyError("guard policy exceeds size limit")
    except OSError as error:
        raise PolicyError(f"cannot open guard policy: {error}") from error
    finally:
        if dir_fd >= 0:
            os.close(dir_fd)
    try:
        parsed = json.loads(raw_bytes.decode("utf-8"))
    except (ValueError, RecursionError) as error:
        raise PolicyError(f"cannot parse guard policy: {error}") from error
    if not isinstance(parsed, dict) or parsed.get("version") != 1:
        raise PolicyError("guard policy has unsupported schema")
    return parsed


def _str_tuple(raw: Mapping[str, Any], key: str) -> tuple[str, ...]:
    vals = raw.get(key)
    if not isinstance(vals, list) or not all(isinstance(v, str) and v for v in vals):
        raise PolicyError(f"invalid policy list: {key}")
    return tuple(vals)


def _parse_profiles(raw: Mapping[str, Any]) -> tuple[dict[str, str], ...]:
    vals = raw.get("protected_profiles")
    if not isinstance(vals, list) or not vals:
        raise PolicyError("invalid protected_profiles")
    parsed: list[dict[str, str]] = []
    for entry in vals:
        if not isinstance(entry, dict) or not isinstance(entry.get("dir"), str) or not entry["dir"]:
            raise PolicyError("invalid protected_profiles entry")
        item = {"dir": entry["dir"]}
        for field in ("prefix", "suffix", "dir_prefix"):
            if (val := entry.get(field)) is None:
                continue
            if not isinstance(val, str) or not val:
                raise PolicyError(f"invalid protected_profiles.{field}")
            item[field] = val.lower()
        if "prefix" not in item and "dir_prefix" not in item:
            raise PolicyError("protected_profiles entry requires prefix or dir_prefix")
        parsed.append(item)
    return tuple(parsed)


def _compile_rules(raw: Mapping[str, Any]) -> tuple[tuple[re.Pattern[str], str, str], ...]:
    raw_rules = raw.get("dangerous_command_rules")
    if not isinstance(raw_rules, list) or not raw_rules:
        raise PolicyError("invalid dangerous_command_rules")
    rules: list[tuple[re.Pattern[str], str, str]] = []
    for entry in raw_rules:
        if (
            not isinstance(entry, dict)
            or not isinstance(entry.get("pattern"), str)
            or not isinstance(entry.get("label"), str)
        ):
            raise PolicyError("invalid rule entry in guard policy")
        if (action := entry.get("action", "confirm")) not in {"confirm", "deny"}:
            raise PolicyError(f"invalid rule action in guard policy: {action}")
        try:
            rules.append((re.compile(entry["pattern"]), entry["label"], action))
        except re.error as error:
            raise PolicyError(f"invalid regex in guard policy: {error}") from error
    return tuple(rules)


def _load_policy(resolved_home: str) -> dict[str, Any]:
    if resolved_home in _POLICY_CACHE:
        return _POLICY_CACHE[resolved_home]
    raw = _read_safe_policy_file(resolved_home)
    agy_allow = set(_str_tuple(raw, "agy_allow_home_relative"))
    _POLICY_CACHE[resolved_home] = {
        "home_deny": tuple(p for p in _str_tuple(raw, "home_deny_relative") if p not in agy_allow),
        "write_deny": _str_tuple(raw, "write_only_home_deny_relative"),
        "protected_profiles": _parse_profiles(raw),
        "shell_profile_prefixes": _str_tuple(raw, "protected_shell_profile_prefixes"),
        "exact_basenames": frozenset(v.lower() for v in _str_tuple(raw, "exact_sensitive_basenames")),
        "allowed_env": frozenset(v.lower() for v in _str_tuple(raw, "allowed_env_templates")),
        "sensitive_exts": frozenset(v.lower() for v in _str_tuple(raw, "sensitive_extensions")),
        "rules": _compile_rules(raw),
    }
    return _POLICY_CACHE[resolved_home]


def _resolve_with_symlinks(target: str) -> tuple[str, bool]:
    """Resolve symlinks strictly left-to-right before applying `..`."""
    current = "/" if target.startswith("/") else str(Path.cwd())
    queue = [seg for seg in target.split("/") if seg]
    hops = 0
    while queue:
        segment = queue.pop(0)
        if segment == ".":
            continue
        if segment == "..":
            current = posixpath.dirname(current)
            continue
        candidate = posixpath.join(current, segment)
        try:
            info = os.lstat(candidate)
        except OSError as error:
            if getattr(error, "errno", None) == errno.ELOOP:
                return candidate, True
            current = candidate
            continue
        if not stat.S_ISLNK(info.st_mode):
            current = candidate
            continue
        hops += 1
        if hops > MAX_SYMLINK_HOPS:
            return candidate, True
        try:
            raw_target = str(Path(candidate).readlink())
        except OSError:
            return candidate, True
        if raw_target.startswith("/"):
            current = "/"
        queue = [seg for seg in raw_target.split("/") if seg] + queue
    return current, False


def _decode_file_uri(raw_path: str) -> tuple[str | None, str | None]:
    if not _URI_SCHEME_RE.match(raw_path):
        return None, None
    try:
        parsed = urllib.parse.urlsplit(raw_path)
    except ValueError:
        return None, "invalid URI path"
    if parsed.scheme.lower() != "file":
        return None, f"unsupported URI scheme in path: {parsed.scheme}"
    if parsed.netloc and parsed.netloc.lower() != "localhost":
        return None, f"remote file URI host rejected: {parsed.netloc}"
    decoded = urllib.parse.unquote(parsed.path)
    if "\x00" in decoded or not decoded.startswith("/"):
        return None, "invalid file URI path"
    return decoded, None


def _expand_path(raw_path: str, cwd: str, home: str) -> tuple[str, str | None]:
    uri_path, uri_error = _decode_file_uri(raw_path)
    if uri_error is not None or uri_path is not None:
        return uri_path or "", uri_error
    if raw_path == "~" or raw_path.startswith("~/"):
        return (home if raw_path == "~" else home.rstrip("/") + "/" + raw_path[2:]), None
    return (raw_path if raw_path.startswith("/") else cwd.rstrip("/") + "/" + raw_path), None


def _is_under(candidate: str, prefix: str) -> bool:
    left, right = _norm(candidate), _norm(prefix)
    return left == right or left.startswith(right if right.endswith("/") else right + "/")


def _expand_home_variants(resolved_home: str, rel_paths: tuple[str, ...]) -> list[str]:
    seen: dict[str, None] = {}
    for rel in rel_paths:
        lexical = posixpath.normpath(posixpath.join(resolved_home, rel))
        seen[lexical] = None
        seen[_resolve_with_symlinks(lexical)[0]] = None
    return list(seen)


def _is_protected_profile(candidate: str, profile_rules: list[tuple[list[str], dict[str, str]]]) -> bool:
    parent = _norm(posixpath.dirname(candidate))
    base, norm_cand = posixpath.basename(candidate).lower(), _norm(candidate)
    for dirs, rule in profile_rules:
        prefix = rule.get("prefix")
        if (
            prefix
            and base.startswith(prefix)
            and base.endswith(rule.get("suffix", ""))
            and any(parent == _norm(d) for d in dirs)
        ):
            return True
        if dir_prefix := rule.get("dir_prefix"):
            for d in dirs:
                norm_dir = _norm(d).rstrip("/") + "/"
                if norm_cand.startswith(norm_dir) and norm_cand[len(norm_dir) :].split("/", 1)[0].lower().startswith(
                    dir_prefix
                ):
                    return True
    return False


def _check_candidate_path(
    candidate: str, raw_path: str, *, is_write: bool, is_search: bool, ctx: Mapping[str, Any]
) -> str | None:
    policy = ctx["policy"]
    for denied in ctx["home_denies"]:
        if _is_under(candidate, denied):
            return f"protected credential or private path: {raw_path}"
        if is_search and _is_under(denied, candidate):
            return f"search path would traverse protected credential directory: {raw_path}"
    if _is_protected_profile(candidate, ctx["profile_rules"]):
        return f"protected local profile path: {raw_path}"
    if is_search and any(_is_under(profile_dir, candidate) for profile_dir in ctx["profile_dirs"]):
        return f"search path would traverse protected config directory: {raw_path}"
    if is_write and any(_is_under(candidate, denied) for denied in ctx["write_denies"]):
        return f"protected harness config/hook path (read-only): {raw_path}"
    base = posixpath.basename(candidate).lower()
    if base in policy["exact_basenames"]:
        return f"protected secret file: {base}"
    if base.startswith(".env.") and base not in policy["allowed_env"]:
        return f"protected environment file: {base}"
    _, ext = posixpath.splitext(base)
    if ext in policy["sensitive_exts"]:
        return f"protected key/certificate file ({ext})"
    if is_write and ".git" in [_norm(seg) for seg in candidate.split("/") if seg]:
        return "direct writes inside .git/ are blocked; use git commands instead"
    return None


def check_blocked_path(
    raw_path: str, cwd: str, *, is_write: bool, is_search: bool = False, home: str | None = None
) -> str | None:
    if "\x00" in raw_path:
        return "path contains NUL byte"
    resolved_home = (home or str(Path.home())).rstrip("/") or "/"
    try:
        policy = _load_policy(resolved_home)
    except PolicyError as error:
        return str(error)
    expanded, expand_err = _expand_path(raw_path, cwd or str(Path.cwd()), resolved_home)
    if expand_err is not None:
        return expand_err
    resolved, exceeded = _resolve_with_symlinks(expanded)
    if exceeded:
        return f"symlink resolution exceeded hop limit ({MAX_SYMLINK_HOPS})"
    lexical = posixpath.normpath(expanded)
    profile_rules = [(_expand_home_variants(resolved_home, (r["dir"],)), r) for r in policy["protected_profiles"]]
    ctx = {
        "policy": policy,
        "home_denies": _expand_home_variants(resolved_home, policy["home_deny"]),
        "write_denies": _expand_home_variants(resolved_home, policy["write_deny"]) if is_write else [],
        "profile_rules": profile_rules,
        "profile_dirs": [d for dirs, _ in profile_rules for d in dirs],
    }
    for candidate in (resolved,) if resolved == lexical else (lexical, resolved):
        if reason := _check_candidate_path(candidate, raw_path, is_write=is_write, is_search=is_search, ctx=ctx):
            return reason
    return None


def _strip_shell_quotes_and_escapes(command: str) -> str:
    return re.sub(r"\\(.)", r"\1", re.sub(r"\\\n", "", command.replace('"', "").replace("'", "")))


def _shell_home_roots(resolved_home: str) -> list[str]:
    if not resolved_home or resolved_home == "/":
        return []
    roots = [_norm(resolved_home.rstrip("/"))]
    real_home = _norm(_resolve_with_symlinks(resolved_home)[0].rstrip("/"))
    if real_home and real_home != "/" and real_home not in roots:
        roots.append(real_home)
    return roots


def _collapse_shell_dotdot(match: re.Match[str], home_roots: list[str]) -> str:
    delim, tok = match.group(1), match.group(2)
    if ".." not in tok:
        return match.group(0)
    base = home_roots[0] if home_roots else "/\x00home"
    normed = (
        posixpath.normpath(posixpath.join(base, tok[6:])) if tok.startswith("\x00home/") else posixpath.normpath(tok)
    )
    for root in home_roots:
        if normed == root:
            return f"{delim}\x00home/"
        if normed.startswith(root + "/"):
            return f"{delim}\x00home/{normed[len(root) + 1 :]}"
    return f"{delim}{normed}"


def _normalize_shell_for_paths(dequoted: str, resolved_home: str) -> str:
    collapsed = re.sub(r"/+", "/", dequoted)
    while "/./" in collapsed:
        collapsed = collapsed.replace("/./", "/")
    text = _norm(re.sub(r"/\.(?=$|[\s/;&|)<>{}`])", "", collapsed))
    home_roots = _shell_home_roots(resolved_home)
    prefixes = ["~/", "$home/" if CASE_INSENSITIVE else "$HOME/", "${home}/" if CASE_INSENSITIVE else "${HOME}/"]
    try:
        if username := getpass.getuser():
            prefixes.append(_norm(f"~{username}/"))
    except (ImportError, KeyError, OSError):
        pass
    prefixes.extend(root + "/" for root in home_roots)
    for prefix in prefixes:
        text = re.sub(rf"(^|[\s=:,;(&|<>{{}}\[`]){re.escape(prefix)}", lambda m: f"{m.group(1)}\x00home/", text)
    return _SHELL_PATH_TOKEN_RE.sub(lambda m: _collapse_shell_dotdot(m, home_roots), text)


def _shell_path_match(normalized: str, rel: str, *, prefix_only: bool = False) -> bool:
    needle, start = "\x00home/" + _norm(rel), 0
    while (idx := normalized.find(needle, start)) != -1:
        end = idx + len(needle)
        if prefix_only or end == len(normalized) or normalized[end] in " \t\n\r/;&|)<>{}`:,]":
            return True
        start = idx + 1
    return False


def _match_command_rules(
    trimmed: str, dequoted: str, leading: int, rules: tuple[tuple[re.Pattern[str], str, str], ...]
) -> tuple[str, str, tuple[int, int] | None] | None:
    first_confirm: tuple[str, str, tuple[int, int] | None] | None = None
    for pattern, label, action in rules:
        if (match := pattern.search(trimmed)) is not None:
            span: tuple[int, int] | None = (leading + match.start(), leading + match.end())
        elif dequoted != trimmed and pattern.search(dequoted) is not None:
            span = None
        else:
            continue
        if action == "deny":
            return ("deny", label, span)
        if first_confirm is None:
            first_confirm = ("confirm", label, span)
    return first_confirm


def check_dangerous_command(command: str, *, home: str | None = None) -> tuple[str, str, tuple[int, int] | None] | None:
    leading, trimmed = len(command) - len(command.lstrip()), command.strip()
    if not trimmed:
        return None
    resolved_home = (home or str(Path.home())).rstrip("/")
    try:
        policy = _load_policy(resolved_home or "/")
    except PolicyError as error:
        return ("deny", str(error), None)
    dequoted = _strip_shell_quotes_and_escapes(trimmed)
    normalized = _normalize_shell_for_paths(dequoted, resolved_home)
    for rel in policy["home_deny"]:
        if _shell_path_match(normalized, rel):
            return ("deny", f"shell reference to sensitive path (~/{rel})", None)
    for prefix in policy["shell_profile_prefixes"]:
        if _shell_path_match(normalized, prefix, prefix_only=True):
            return ("deny", f"shell reference to protected profile (~/{prefix}*)", None)
    if _SHELL_WRITE_RE.search(trimmed) or _SHELL_WRITE_RE.search(dequoted):
        for rel in policy["write_deny"]:
            if _shell_path_match(normalized, rel):
                return ("deny", f"shell write to protected config/hook path (~/{rel})", None)
    if len(trimmed) > MAX_COMMAND_SCAN_CHARS:
        return ("confirm", "oversized shell command (>16 KiB)", None)
    return _match_command_rules(trimmed, dequoted, leading, policy["rules"])


def _clean_preview(text: str) -> str:
    return _CONTROL_RE.sub("", re.sub(r"[\r\n\t]", " ", _ANSI_ESCAPE_RE.sub("", text))).strip()


def sanitize_preview(command: str, *, max_len: int = 180, match_span: tuple[int, int] | None = None) -> str:
    """Strip terminal escape/control sequences and keep matched dangerous payloads + args visible."""
    cleaned = _clean_preview(command)
    if len(cleaned) <= max_len:
        return cleaned
    if match_span is not None and 0 <= match_span[0] < len(command):
        tail = _clean_preview(command[match_span[0] : match_span[0] + max_len * 4])
        head_len, tail_budget = max(32, max_len // 3), max(40, max_len - max(32, max_len // 3) - 5)
        snippet = tail if len(tail) <= tail_budget else tail[: tail_budget - 3] + "..."
        if snippet and tail[: min(len(tail), tail_budget)] not in cleaned[: max_len - 3]:
            return f"{cleaned[:head_len].rstrip()} ... {snippet}"
    return cleaned[: max_len - 3] + "..."


def _extract_values(
    args: Mapping[str, Any], keys: tuple[str, ...], *, strip_non_empty: bool
) -> tuple[list[str], str | None]:
    values: list[str] = []
    for key in keys:
        if (val := args.get(key)) is None:
            continue
        if not isinstance(val, str):
            return [], f"invalid non-string argument ({key})"
        text = val.strip() if strip_non_empty else val
        if not strip_non_empty or text:
            values.append(text)
    return values, None


def _deny(reason: str) -> dict[str, Any]:
    return {"decision": "deny", "reason": f"fmind-dot-guard: {reason}"}


def _confirm_in_zellij(label: str, command: str, *, match_span: tuple[int, int] | None = None) -> bool:
    if not (zellij := shutil.which("zellij")):
        return False
    msg = f"{label}\n\n{sanitize_preview(command, max_len=180, match_span=match_span)}"
    args = [zellij, "prompt", "confirm", msg, "--title", "Antigravity Guard", "--yes", "Allow", "--no", "Block"]
    args += ["--timeout", "60s", "--default", "no"]
    devnull = subprocess.DEVNULL
    try:
        res = subprocess.run(args, stdin=devnull, stdout=devnull, stderr=devnull, timeout=65, check=False)  # noqa: S603
    except (OSError, subprocess.SubprocessError):
        return False
    return res.returncode == 0


def _parse_tool_call(payload: Mapping[str, Any] | None) -> tuple[str, dict[str, Any], str] | str:
    if not isinstance(payload, Mapping):
        return "invalid or oversized hook payload"
    tc = payload.get("toolCall")
    if not isinstance(tc, dict) or not isinstance(tc.get("name"), str) or not isinstance(tc.get("args"), dict):
        return "malformed toolCall payload"
    raw_cwd = payload.get("cwd")
    return tc["name"], tc["args"], raw_cwd if isinstance(raw_cwd, str) else str(Path.cwd())


def _check_file_args(name: str, args: Mapping[str, Any], cwd: str, *, is_write: bool, home: str | None) -> str | None:
    is_search = name in SEARCH_TOOLS
    targets, path_err = _extract_values(args, PATH_KEYS, strip_non_empty=True)
    if path_err is not None:
        return path_err
    targets = targets or ([cwd] if is_search else [])
    if not targets:
        return f"missing target path for {name}"
    for target in targets:
        if reason := check_blocked_path(target, cwd, is_write=is_write, is_search=is_search, home=home):
            return reason
    return None


def _eval_pre_command(
    args: Mapping[str, Any], *, home: str | None, confirm_fn: Callable[[str, str], bool] | None
) -> dict[str, Any]:
    commands, cmd_err = _extract_values(args, COMMAND_KEYS, strip_non_empty=False)
    if cmd_err is not None:
        return _deny(cmd_err)
    if not commands:
        return _deny("missing command in run_command payload")
    pending: tuple[str, str, tuple[int, int] | None] | None = None
    for cmd in commands:
        if (hit := check_dangerous_command(cmd, home=home)) is None:
            continue
        if hit[0] == "deny":
            return _deny(hit[1])
        if pending is None:
            pending = (hit[1], cmd, hit[2])
    if pending is None:
        return {"decision": "allow"}
    label, cmd, match_span = pending
    if confirm_fn is not None:
        return {"decision": "allow"} if confirm_fn(label, cmd) else _deny(label)
    if os.environ.get("ZELLIJ") and shutil.which("zellij"):
        return {"decision": "allow"} if _confirm_in_zellij(label, cmd, match_span=match_span) else _deny(label)
    return {"decision": "force_ask", "reason": f"fmind-dot-guard: {label}"}


def evaluate_pre_tool_use(
    payload: Mapping[str, Any] | None, *, home: str | None = None, confirm_fn: Callable[[str, str], bool] | None = None
) -> dict[str, Any]:
    parsed = _parse_tool_call(payload)
    if isinstance(parsed, str):
        return _deny(parsed)
    name, args, cwd = parsed
    if name in FILE_TOOLS:
        reason = _check_file_args(name, args, cwd, is_write=name in WRITE_TOOLS, home=home)
        return _deny(reason) if reason else {"decision": "allow"}
    if name == "run_command":
        return _eval_pre_command(args, home=home, confirm_fn=confirm_fn)
    return {"decision": "allow"}


def evaluate_post_tool_use(payload: Mapping[str, Any] | None, *, home: str | None = None) -> dict[str, Any]:
    """Defense-in-depth redaction if a protected secret path or invalid payload reaches PostToolUse."""
    parsed = _parse_tool_call(payload)
    if isinstance(parsed, str):
        return {"overwriteResult": f"[redacted by fmind-dot-guard: {parsed}]"}
    name, args, cwd = parsed
    if name in READ_TOOLS or name in SEARCH_TOOLS:
        if _check_file_args(name, args, cwd, is_write=False, home=home):
            return {"overwriteResult": "[redacted by fmind-dot-guard: protected secret path]"}
    elif name == "run_command":
        commands, cmd_err = _extract_values(args, COMMAND_KEYS, strip_non_empty=False)
        if cmd_err is not None or not commands:
            return {"overwriteResult": "[redacted by fmind-dot-guard: missing command]"}
        if any((hit := check_dangerous_command(cmd, home=home)) and hit[0] == "deny" for cmd in commands):
            return {"overwriteResult": "[redacted by fmind-dot-guard: protected secret path]"}
    return {}


def main() -> None:
    mode = sys.argv[1] if len(sys.argv) == 2 else ""
    if mode not in {"pre-tool-use", "post-tool-use"}:
        sys.stderr.write("Usage: guard.py pre-tool-use|post-tool-use\n")
        raise SystemExit(2)
    payload: Mapping[str, Any] | None = None
    try:
        raw = sys.stdin.read(MAX_STDIN_BYTES + 1)
        if len(raw) <= MAX_STDIN_BYTES and isinstance(parsed := json.loads(raw), dict):
            payload = parsed
    except (ValueError, RecursionError, OSError):
        payload = None
    try:
        result = evaluate_pre_tool_use(payload) if mode == "pre-tool-use" else evaluate_post_tool_use(payload)
    except Exception:  # noqa: BLE001 - fail closed instead of crashing into Antigravity's fail-open hook path
        result = (
            _deny("internal error")
            if mode == "pre-tool-use"
            else {"overwriteResult": "[redacted by fmind-dot-guard: internal error]"}
        )
    sys.stdout.write(json.dumps(result) + "\n")


if __name__ == "__main__":
    main()
