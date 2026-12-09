"""Shared security seatbelt guard for Antigravity hooks, Pi extensions, and Copilot hooks.

Loads `~/.agents/guard-policy.json` and gates secret paths, protected harness files, and
destructive shell commands across Antigravity (`pre-tool-use`, `post-tool-use`), Pi (`pi`),
and Copilot (`copilot`).
"""

from __future__ import annotations

import errno
import getpass
import json
import os
import posixpath
import re
import shutil
import subprocess
import sys
import urllib.parse
from collections.abc import Callable, Mapping
from pathlib import Path
from typing import Any

MAX_STDIN_BYTES = 8 * 1024 * 1024
MAX_COMMAND_SCAN_CHARS = 16_384
CASE_INSENSITIVE = sys.platform == "darwin"

AGY_READ_TOOLS = frozenset(("read_file", "view_file"))
AGY_WRITE_TOOLS = frozenset(
    ("write_file", "write_to_file", "edit_file", "replace_file_content", "multi_replace_file_content")
)
AGY_SEARCH_TOOLS = frozenset(("grep_search", "find_by_name", "list_dir"))
AGY_FILE_TOOLS = AGY_READ_TOOLS | AGY_WRITE_TOOLS | AGY_SEARCH_TOOLS

PI_WRITE_TOOLS = frozenset(("write", "edit"))
PI_SEARCH_TOOLS = frozenset(("grep", "find", "ls"))
PI_FILE_TOOLS = frozenset(("read", "write", "edit", "grep", "find", "ls", "transcribe_file"))

COPILOT_SHELL_TOOLS = frozenset(("bash", "powershell", "shell"))
COPILOT_READ_TOOLS = frozenset(("view", "read", "read_file"))
COPILOT_WRITE_TOOLS = frozenset(("create", "edit", "write", "write_file", "str_replace_editor", "apply_patch"))
COPILOT_SEARCH_TOOLS = frozenset(("grep", "glob", "rg", "search"))
COPILOT_FILE_TOOLS = COPILOT_READ_TOOLS | COPILOT_WRITE_TOOLS | COPILOT_SEARCH_TOOLS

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
    "directory",
)
COMMAND_KEYS = ("CommandLine", "command")
CWD_KEYS = ("Cwd", "cwd")

_ANSI_ESCAPE_RE = re.compile(r"\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\))")
_CONTROL_RE = re.compile(r"[\x00-\x1f\x7f-\x9f\u200e\u200f\u202a-\u202e\u2066-\u2069]")
_URI_SCHEME_RE = re.compile(r"^[a-zA-Z][a-zA-Z0-9+.-]*:")
_SHELL_PATH_TOKEN_RE = re.compile(r"(^|[\s=:,;(&|<>{}\[`])((?:\x00home/|/)[^\s;&|)<>{}`:,\]]*)")
_SHELL_TOKEN_SPLIT_RE = re.compile(r"[\s;|&()<>{}`=,:@]+")
_PATCH_FILE_RE = re.compile(r"^\*\*\* (?:(?:Update|Add|Delete) File|Move to):\s*(.+)$", re.MULTILINE)
_SHELL_WRITE_RE = re.compile(
    r"(?<!>)>>?(?!>|\s*(?:&(?:\d+|-)|/dev/null(?=$|[\s;&|)])))"
    r"|\b(?:rm|mv|cp|ln|tee|chmod|chown|chgrp|install|truncate|touch|dd|patch|mkdir|rmdir|unlink|shred|rsync|tar|unzip|curl|wget)\b"
    r"|\b(?:sed|perl|ruby|yq|awk)\s+(?:-[^\s]+\s+){0,3}-[^\s]*[ie]"
    r"|\b(?:python[\d.]*|node)\s+(?:-[^\s]+\s+){0,3}(?:-(?:[^\s]*[cep]|-(?:eval|print))\b|-(?:\s|$)|<<)"
)
_POLICY_CACHE: dict[str, dict[str, Any]] = {}


def _norm(value: str) -> str:
    return value.lower() if CASE_INSENSITIVE else value


def _is_under(candidate: str, prefix: str) -> bool:
    left, right = _norm(candidate), _norm(prefix)
    return left == right or left.startswith(right if right.endswith("/") else right + "/")


def _expand_home_variants(home: str, rel_paths: tuple[str, ...]) -> list[str]:
    seen: dict[str, None] = {}
    for rel in rel_paths:
        lexical = posixpath.normpath(posixpath.join(home, rel))
        seen[lexical] = None
        seen[os.path.realpath(lexical)] = None
    return list(seen)


def _load_policy(home: str) -> dict[str, Any]:
    if home in _POLICY_CACHE:
        return _POLICY_CACHE[home]
    raw = json.loads((Path(home) / ".agents/guard-policy.json").read_text(encoding="utf-8"))
    if not isinstance(raw, dict) or raw.get("version") != 1:
        raise ValueError("guard policy has unsupported schema")
    prefix = str(raw.get("command_prefix", ""))
    home_deny = tuple(raw["home_deny_relative"])
    write_deny = tuple(raw["write_only_home_deny_relative"])
    profiles = tuple(raw["protected_profiles"])
    profile_rules = [(_expand_home_variants(home, (r["dir"],)), r) for r in profiles]
    shell_prefixes = tuple(f"{r['dir']}/{r.get('prefix') or r['dir_prefix']}" for r in profiles)
    rules = tuple(
        (re.compile(r["pattern"].replace("{cmd}", prefix)), str(r["label"]), str(r.get("action", "confirm")))
        for r in raw["dangerous_command_rules"]
    )
    policy = {
        "home_deny": home_deny,
        "home_denies": _expand_home_variants(home, home_deny),
        "write_deny": write_deny,
        "write_denies": _expand_home_variants(home, write_deny),
        "profile_rules": profile_rules,
        "profile_dirs": [d for dirs, _ in profile_rules for d in dirs],
        "shell_profile_prefixes": shell_prefixes,
        "exact_basenames": frozenset(v.lower() for v in raw["exact_sensitive_basenames"]),
        "allowed_env": frozenset(v.lower() for v in raw["allowed_env_templates"]),
        "sensitive_exts": frozenset(v.lower() for v in raw["sensitive_extensions"]),
        "rules": rules,
    }
    _POLICY_CACHE[home] = policy
    return policy


def _expand_path(raw_path: str, cwd: str, home: str) -> tuple[str, str | None]:
    if _URI_SCHEME_RE.match(raw_path):
        try:
            parsed = urllib.parse.urlsplit(raw_path)
        except ValueError:
            return "", "invalid URI path"
        if parsed.scheme.lower() != "file":
            return "", f"unsupported URI scheme in path: {parsed.scheme}"
        if parsed.netloc and parsed.netloc.lower() != "localhost":
            return "", f"remote file URI host rejected: {parsed.netloc}"
        decoded = urllib.parse.unquote(parsed.path)
        if "\x00" in decoded or not decoded.startswith("/"):
            return "", "invalid file URI path"
        return decoded, None
    if raw_path == "~" or raw_path.startswith("~/"):
        return (home if raw_path == "~" else home.rstrip("/") + "/" + raw_path[2:]), None
    return (raw_path if raw_path.startswith("/") else cwd.rstrip("/") + "/" + raw_path), None


def _is_protected_profile(candidate: str, profile_rules: list[tuple[list[str], dict[str, str]]]) -> bool:
    parent, base, norm_cand = (
        _norm(posixpath.dirname(candidate)),
        posixpath.basename(candidate).lower(),
        _norm(candidate),
    )
    for dirs, rule in profile_rules:
        if (
            (prefix := rule.get("prefix"))
            and base.startswith(prefix.lower())
            and base.endswith(rule.get("suffix", "").lower())
            and any(parent == _norm(d) for d in dirs)
        ):
            return True
        if dir_prefix := rule.get("dir_prefix"):
            for d in dirs:
                norm_dir = _norm(d).rstrip("/") + "/"
                if norm_cand.startswith(norm_dir) and norm_cand[len(norm_dir) :].split("/", 1)[0].lower().startswith(
                    dir_prefix.lower()
                ):
                    return True
    return False


def _check_candidate_path(
    candidate: str, raw_path: str, *, is_write: bool, is_search: bool, policy: Mapping[str, Any]
) -> str | None:
    for denied in policy["home_denies"]:
        if _is_under(candidate, denied):
            return f"protected credential or private path: {raw_path}"
        if is_search and _is_under(denied, candidate):
            return f"search path would traverse protected credential directory: {raw_path}"
    if _is_protected_profile(candidate, policy["profile_rules"]):
        return f"protected local profile path: {raw_path}"
    if is_search and any(_is_under(d, candidate) for d in policy["profile_dirs"]):
        return f"search path would traverse protected config directory: {raw_path}"
    if is_write and any(_is_under(candidate, d) for d in policy["write_denies"]):
        return f"protected harness config/hook path (read-only): {raw_path}"
    if is_write and is_search and any(_is_under(d, candidate) for d in policy["write_denies"]):
        return f"write-capable directory overlaps protected harness config/hook path: {raw_path}"
    base = posixpath.basename(candidate).lower()
    if base in policy["exact_basenames"]:
        return f"protected secret file: {base}"
    if base.startswith(".env.") and base not in policy["allowed_env"]:
        return f"protected environment file: {base}"
    if posixpath.splitext(base)[1] in policy["sensitive_exts"]:
        return f"protected key/certificate file: {base}"
    if is_write and ".git" in [_norm(seg) for seg in candidate.split("/") if seg]:
        return "direct writes inside .git/ are blocked; use git commands instead"
    return None


def check_blocked_path(
    raw_path: str,
    cwd: str,
    *,
    is_write: bool,
    is_search: bool = False,
    home: str | None = None,
) -> str | None:
    if "\x00" in raw_path:
        return "path contains NUL byte"
    resolved_home = (home or str(Path.home())).rstrip("/") or "/"
    try:
        policy = _load_policy(resolved_home)
    except (OSError, ValueError, KeyError, re.error) as error:
        return f"guard policy unavailable: {error}"
    expanded, expand_err = _expand_path(raw_path, cwd or str(Path.cwd()), resolved_home)
    if expand_err is not None:
        return expand_err
    try:
        Path(expanded).stat()
    except OSError as error:
        if error.errno == errno.ELOOP:
            return f"symlink loop: {raw_path}"
    lexical, resolved = posixpath.normpath(expanded), os.path.realpath(expanded)
    for candidate in (resolved,) if resolved == lexical else (lexical, resolved):
        if reason := _check_candidate_path(candidate, raw_path, is_write=is_write, is_search=is_search, policy=policy):
            return reason
    return None


def _normalize_shell(dequoted: str, home: str) -> str:
    collapsed = re.sub(r"/+", "/", dequoted)
    while "/./" in collapsed:
        collapsed = collapsed.replace("/./", "/")
    text = _norm(re.sub(r"/\.(?=$|[\s/;&|)<>{}`])", "", collapsed))
    roots = [_norm(r) for r in dict.fromkeys((home.rstrip("/"), os.path.realpath(home).rstrip("/"))) if r and r != "/"]
    prefixes = ["~/", "$home/" if CASE_INSENSITIVE else "$HOME/", "${home}/" if CASE_INSENSITIVE else "${HOME}/"]
    try:
        if username := getpass.getuser():
            prefixes.append(_norm(f"~{username}/"))
    except (ImportError, KeyError, OSError):
        pass
    prefixes.extend(root + "/" for root in roots)
    for prefix in prefixes:
        text = re.sub(rf"(^|[\s=:,;(&|<>{{}}\[`]){re.escape(prefix)}", lambda m: f"{m.group(1)}\x00home/", text)

    def _collapse_dotdot(match: re.Match[str]) -> str:
        delim, tok = match.group(1), match.group(2)
        if ".." not in tok:
            return match.group(0)
        base = roots[0] if roots else "/\x00home"
        normed = (
            posixpath.normpath(posixpath.join(base, tok[6:]))
            if tok.startswith("\x00home/")
            else posixpath.normpath(tok)
        )
        for root in roots:
            if normed == root:
                return f"{delim}\x00home/"
            if normed.startswith(root + "/"):
                return f"{delim}\x00home/{normed[len(root) + 1 :]}"
        return f"{delim}{normed}"

    return _SHELL_PATH_TOKEN_RE.sub(_collapse_dotdot, text)


def _resolve_relative_shell_paths(normalized: str, home: str, cwd: str) -> str:
    roots = [_norm(r) for r in dict.fromkeys((home.rstrip("/"), os.path.realpath(home).rstrip("/"))) if r and r != "/"]
    if not roots:
        return normalized
    expanded_cwd, err = _expand_path(cwd, str(Path.cwd()), home)
    if err is not None:
        return normalized
    bases = list(dict.fromkeys((_norm(posixpath.normpath(expanded_cwd)), _norm(os.path.realpath(expanded_cwd)))))

    def _map_token(raw_tok: str) -> list[str]:
        tok = raw_tok.strip("[]")
        if not tok or tok.startswith(("\x00home/", "/", "-")) or "://" in tok:
            return []
        mapped: list[str] = []
        for base in bases:
            normed = _norm(posixpath.normpath(posixpath.join(base, tok)))
            for root in roots:
                if normed == root:
                    mapped.append("\x00home/")
                elif normed.startswith(root + "/"):
                    mapped.append(f"\x00home/{normed[len(root) + 1 :]}")
        return mapped

    extra: list[str] = []
    for raw_tok in _SHELL_TOKEN_SPLIT_RE.split(normalized):
        extra.extend(_map_token(raw_tok))
    return f"{normalized} {' '.join(extra)}" if extra else normalized


def _shell_path_match(normalized: str, rel: str, *, prefix_only: bool = False) -> bool:
    needle, start = "\x00home/" + _norm(rel), 0
    while (idx := normalized.find(needle, start)) != -1:
        end = idx + len(needle)
        if prefix_only or end == len(normalized) or normalized[end] in " \t\n\r/;&|)<>{}`:,]":
            return True
        start = idx + 1
    return False


def _check_shell_sensitive_files(normalized: str, policy: Mapping[str, Any]) -> str | None:
    for raw_tok in _SHELL_TOKEN_SPLIT_RE.split(normalized):
        tok = raw_tok.strip("[]")
        if not tok:
            continue
        base = posixpath.basename(tok.rstrip("/")).lower()
        if not base:
            continue
        if base in policy["exact_basenames"]:
            return f"shell reference to sensitive file ({base})"
        if base.startswith(".env.") and base not in policy["allowed_env"]:
            return f"shell reference to sensitive environment file ({base})"
        if ("/" in tok or not base.startswith(".")) and posixpath.splitext(base)[1] in policy["sensitive_exts"]:
            return f"shell reference to sensitive key/certificate ({base})"
    return None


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
        first_confirm = first_confirm or ("confirm", label, span)
    return first_confirm


def _check_oversized_command(dequoted: str, policy: Mapping[str, Any]) -> tuple[str, str, tuple[int, int] | None]:
    if "with-secret" in dequoted:
        return ("deny", "oversized shell command referencing with-secret", None)
    deny_rules = tuple(r for r in policy["rules"] if r[2] == "deny")
    if deny_rules:
        for seg in re.split(r"[;\n&|]+", dequoted):
            part = seg.strip()
            if (
                part
                and len(part) <= MAX_COMMAND_SCAN_CHARS
                and (hit := _match_command_rules(part, part, 0, deny_rules)) is not None
            ):
                return ("deny", hit[1], None)
    return ("confirm", "oversized shell command (>16 KiB)", None)


def check_dangerous_command(
    command: str, *, home: str | None = None, cwd: str | None = None
) -> tuple[str, str, tuple[int, int] | None] | None:
    leading, trimmed = len(command) - len(command.lstrip()), command.strip()
    if not trimmed:
        return None
    resolved_home = (home or str(Path.home())).rstrip("/")
    try:
        policy = _load_policy(resolved_home or "/")
    except (OSError, ValueError, KeyError, re.error) as error:
        return ("deny", f"guard policy unavailable: {error}", None)
    dequoted = re.sub(r"\\(.)", r"\1", re.sub(r"\\\n", "", trimmed.replace('"', "").replace("'", "")))
    normalized = _normalize_shell(dequoted, resolved_home)
    path_haystack = _resolve_relative_shell_paths(normalized, resolved_home, cwd) if cwd else normalized
    for rel in policy["home_deny"]:
        if _shell_path_match(path_haystack, rel):
            return ("deny", f"shell reference to sensitive path (~/{rel})", None)
    for prefix in policy["shell_profile_prefixes"]:
        if _shell_path_match(path_haystack, prefix, prefix_only=True):
            return ("deny", f"shell reference to protected profile (~/{prefix}*)", None)
    if (_SHELL_WRITE_RE.search(trimmed) or _SHELL_WRITE_RE.search(dequoted)) and any(
        _shell_path_match(path_haystack, rel) for rel in policy["write_deny"]
    ):
        return ("deny", "shell write to protected config/hook path", None)
    if reason := _check_shell_sensitive_files(normalized, policy):
        return ("deny", reason, None)
    if len(trimmed) > MAX_COMMAND_SCAN_CHARS:
        return _check_oversized_command(dequoted, policy)
    return _match_command_rules(trimmed, dequoted, leading, policy["rules"])


def _clean_preview(text: str) -> str:
    return _CONTROL_RE.sub("", re.sub(r"[\r\n\t]", " ", _ANSI_ESCAPE_RE.sub("", text))).strip()


def sanitize_preview(command: str, *, max_len: int = 180, match_span: tuple[int, int] | None = None) -> str:
    cleaned = _clean_preview(command)
    if len(cleaned) <= max_len:
        return cleaned
    if match_span is not None and 0 <= match_span[0] < len(command):
        tail = _clean_preview(command[match_span[0] : match_span[0] + max_len * 4])
        head_len = max(32, max_len // 3)
        tail_budget = max(40, max_len - head_len - 5)
        snippet = tail if len(tail) <= tail_budget else tail[: tail_budget - 3] + "..."
        if snippet and tail[: min(len(tail), tail_budget)] not in cleaned[: max_len - 3]:
            return f"{cleaned[:head_len].rstrip()} ... {snippet}"
    return cleaned[: max_len - 3] + "..."


def _extract_values(args: Mapping[str, Any], keys: tuple[str, ...], *, strip: bool) -> tuple[list[str], str | None]:
    values: list[str] = []
    for key in keys:
        if (val := args.get(key)) is None:
            continue
        if not isinstance(val, str):
            return [], f"invalid non-string argument ({key})"
        text = val.strip() if strip else val
        if not strip or text:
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
    try:
        res = subprocess.run(  # noqa: S603 - fixed zellij binary and controlled confirm arguments
            args,
            stdin=subprocess.DEVNULL,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            timeout=65,
            check=False,
        )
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


def _check_file_args(
    name: str,
    args: Mapping[str, Any],
    cwd: str,
    *,
    is_write: bool,
    is_search: bool,
    home: str | None,
    strip_at: bool = False,
) -> str | None:
    targets, err = _extract_values(args, PATH_KEYS, strip=True)
    if err is not None:
        return err
    targets = targets or ([cwd] if is_search else [])
    if not targets:
        return f"missing target path for {name}"
    for raw in targets:
        variants = [raw, raw[1:].strip()] if strip_at and raw.startswith("@") and len(raw) > 1 else [raw]
        for target in variants:
            if reason := check_blocked_path(target, cwd, is_write=is_write, is_search=is_search, home=home):
                return reason
    return None


def _confirm_or_ask(
    label: str,
    cmd: str,
    span: tuple[int, int] | None,
    confirm_fn: Callable[[str, str], bool] | None,
) -> dict[str, Any]:
    if confirm_fn is not None:
        return {"decision": "allow"} if confirm_fn(label, cmd) else _deny(label)
    if os.environ.get("ZELLIJ") and shutil.which("zellij"):
        return {"decision": "allow"} if _confirm_in_zellij(label, cmd, match_span=span) else _deny(label)
    return {"decision": "force_ask", "reason": f"fmind-dot-guard: {label}"}


def _is_shell_write(command: str) -> bool:
    trimmed = command.strip()
    if not trimmed:
        return False
    dequoted = re.sub(r"\\(.)", r"\1", re.sub(r"\\\n", "", trimmed.replace('"', "").replace("'", "")))
    return bool(_SHELL_WRITE_RE.search(trimmed) or _SHELL_WRITE_RE.search(dequoted))


def _is_home_or_ancestor(candidate: str, home: str | None) -> bool:
    resolved_home = (home or str(Path.home())).rstrip("/") or "/"
    expanded, err = _expand_path(candidate, str(Path.cwd()), resolved_home)
    if err is not None:
        return False
    return _is_under(posixpath.normpath(resolved_home), posixpath.normpath(expanded)) and _is_under(
        os.path.realpath(resolved_home), os.path.realpath(expanded)
    )


def _evaluate_shell_args(
    args: Mapping[str, Any], cwd: str, *, tool_label: str, home: str | None, check_base_cwd: bool = False
) -> tuple[str, str, str, tuple[int, int] | None] | None:
    commands, err = _extract_values(args, COMMAND_KEYS, strip=False)
    if err or not commands:
        return ("deny", err or f"missing command in {tool_label} payload", "", None)
    shell_cwds, cwd_err = _extract_values(args, CWD_KEYS, strip=True)
    if cwd_err is not None:
        return ("deny", cwd_err, "", None)
    any_write = any(_is_shell_write(cmd) for cmd in commands) if (shell_cwds or check_base_cwd) else False
    if check_base_cwd and (
        reason := check_blocked_path(
            cwd, cwd, is_write=any_write, is_search=not _is_home_or_ancestor(cwd, home), home=home
        )
    ):
        return ("deny", reason, "", None)
    for shell_cwd in shell_cwds:
        if reason := check_blocked_path(shell_cwd, cwd, is_write=any_write, is_search=True, home=home):
            return ("deny", reason, "", None)
    resolved_home = (home or str(Path.home())).rstrip("/") or "/"
    effective_cwds: list[str] = [cwd]
    for shell_cwd in shell_cwds:
        expanded, exp_err = _expand_path(shell_cwd, cwd or str(Path.cwd()), resolved_home)
        if exp_err is None and expanded not in effective_cwds:
            effective_cwds.append(expanded)
    pending: tuple[str, str, str, tuple[int, int] | None] | None = None
    for cmd in commands:
        for cmd_cwd in effective_cwds:
            if (hit := check_dangerous_command(cmd, home=home, cwd=cmd_cwd)) is None:
                continue
            if hit[0] == "deny":
                return ("deny", hit[1], cmd, hit[2])
            pending = pending or ("confirm", hit[1], cmd, hit[2])
    return pending


def _resolve_workflow_cwd(args: Mapping[str, Any], cwd: str, *, home: str | None) -> tuple[str, str | None]:
    wf_cwds, err = _extract_values(args, CWD_KEYS, strip=True)
    if err is not None:
        return "", err
    for wf_cwd in wf_cwds:
        if reason := check_blocked_path(wf_cwd, cwd, is_write=True, is_search=True, home=home):
            return "", reason
    if not wf_cwds:
        return cwd, None
    resolved_home = (home or str(Path.home())).rstrip("/") or "/"
    return _expand_path(wf_cwds[0], cwd or str(Path.cwd()), resolved_home)


def _evaluate_workflow(
    args: Mapping[str, Any], cwd: str, *, home: str | None
) -> tuple[str, str, str, tuple[int, int] | None] | None:
    script_base_cwd, err = _resolve_workflow_cwd(args, cwd, home=home)
    if err is not None:
        return ("deny", err, "", None)
    script_paths, err = _extract_values(args, ("ScriptPath",), strip=True)
    if err is not None:
        return ("deny", err, "", None)
    for script_path in script_paths:
        if reason := check_blocked_path(script_path, script_base_cwd, is_write=False, home=home):
            return ("deny", reason, "", None)
    scripts, err = _extract_values(args, ("Script",), strip=False)
    if err is not None:
        return ("deny", err, "", None)
    non_empty_scripts = [s for s in scripts if s.strip()]
    if not script_paths and not non_empty_scripts:
        return ("deny", "missing Script or ScriptPath in run_workflow payload", "", None)
    for script in non_empty_scripts:
        if (hit := check_dangerous_command(script, home=home, cwd=script_base_cwd)) is not None:
            return (hit[0], hit[1], script, hit[2])
    return None


def evaluate_pre_tool_use(
    payload: Mapping[str, Any] | None, *, home: str | None = None, confirm_fn: Callable[[str, str], bool] | None = None
) -> dict[str, Any]:
    parsed = _parse_tool_call(payload)
    if isinstance(parsed, str):
        return _deny(parsed)
    name, args, cwd = parsed
    if name in AGY_FILE_TOOLS:
        reason = _check_file_args(
            name, args, cwd, is_write=name in AGY_WRITE_TOOLS, is_search=name in AGY_SEARCH_TOOLS, home=home
        )
        return _deny(reason) if reason else {"decision": "allow"}
    if name == "run_workflow":
        hit = _evaluate_workflow(args, cwd, home=home)
        if hit is None:
            return {"decision": "allow"}
        if hit[0] == "deny":
            return _deny(hit[1])
        return _confirm_or_ask(hit[1], hit[2], hit[3], confirm_fn)
    if name == "run_command":
        hit = _evaluate_shell_args(args, cwd, tool_label="run_command", home=home)
        if hit is None:
            return {"decision": "allow"}
        if hit[0] == "deny":
            return _deny(hit[1])
        return _confirm_or_ask(hit[1], hit[2], hit[3], confirm_fn)
    return {"decision": "allow"}


def evaluate_post_tool_use(payload: Mapping[str, Any] | None, *, home: str | None = None) -> dict[str, Any]:
    parsed = _parse_tool_call(payload)
    if isinstance(parsed, str):
        return {"overwriteResult": f"[redacted by fmind-dot-guard: {parsed}]"}
    name, args, cwd = parsed
    if name in AGY_READ_TOOLS or name in AGY_SEARCH_TOOLS:
        if _check_file_args(name, args, cwd, is_write=False, is_search=name in AGY_SEARCH_TOOLS, home=home):
            return {"overwriteResult": "[redacted by fmind-dot-guard: protected secret path]"}
    elif name == "run_workflow":
        if (hit := _evaluate_workflow(args, cwd, home=home)) is not None and hit[0] == "deny":
            return {"overwriteResult": "[redacted by fmind-dot-guard: protected secret path]"}
    elif (
        name == "run_command"
        and (hit := _evaluate_shell_args(args, cwd, tool_label="run_command", home=home)) is not None
        and hit[0] == "deny"
    ):
        return {"overwriteResult": "[redacted by fmind-dot-guard: protected secret path]"}
    return {}


def _collect_subagent_cwds(args: Mapping[str, Any]) -> tuple[list[str], str | None]:
    entries: list[tuple[str, Any]] = [("cwd", args.get("cwd"))]
    for list_key in ("tasks", "chain"):
        raw_list = args.get(list_key)
        if raw_list is None:
            continue
        if not isinstance(raw_list, list):
            return [], f"invalid non-list {list_key}"
        for idx, item in enumerate(raw_list):
            if isinstance(item, Mapping) and "cwd" in item:
                entries.append((f"{list_key}[{idx}].cwd", item.get("cwd")))
    cwds: list[str] = []
    for field, val in entries:
        if val is None:
            continue
        if not isinstance(val, str):
            return [], f"invalid non-string {field}"
        if text := val.strip():
            cwds.append(text)
    return cwds, None


def _check_pi_subagent_args(args: Mapping[str, Any], cwd: str, *, home: str | None) -> str | None:
    cwds, err = _collect_subagent_cwds(args)
    if err is not None:
        return err
    for target_cwd in cwds:
        if reason := check_blocked_path(target_cwd, cwd, is_write=True, is_search=True, home=home):
            return reason
    return None


def _check_pi_search_glob(name: str, args: Mapping[str, Any], cwd: str, *, home: str | None) -> str | None:
    key = "pattern" if name == "find" else "glob"
    if (raw := args.get(key)) is None:
        return None
    if not isinstance(raw, str):
        return f"invalid non-string argument ({key})"
    glob_pat = raw.strip()
    if not glob_pat or (name == "grep" and glob_pat.startswith("!")):
        return None
    targets, err = _extract_values(args, PATH_KEYS, strip=True)
    if err is not None:
        return err
    resolved_home = (home or str(Path.home())).rstrip("/") or "/"
    base_dirs = [cwd]
    if targets:
        base_dirs = []
        for raw_target in targets:
            cleaned = raw_target[1:].strip() if raw_target.startswith("@") and len(raw_target) > 1 else raw_target
            expanded, exp_err = _expand_path(cleaned, cwd or str(Path.cwd()), resolved_home)
            if exp_err is not None:
                return exp_err
            base_dirs.append(expanded)
    for base_dir in base_dirs:
        if reason := _check_glob_pattern(glob_pat, base_dir, home=home):
            return reason
    return None


def evaluate_pi_tool_call(payload: Mapping[str, Any] | None, *, home: str | None = None) -> dict[str, Any]:
    if (
        not isinstance(payload, Mapping)
        or not isinstance(payload.get("tool"), str)
        or not isinstance(payload.get("input"), dict)
    ):
        return {"decision": "deny", "reason": "malformed Pi tool payload"}
    name, args = payload["tool"], payload["input"]
    raw_cwd = payload.get("cwd")
    if raw_cwd is not None and not isinstance(raw_cwd, str):
        return {"decision": "deny", "reason": "invalid non-string cwd in Pi tool payload"}
    cwd = raw_cwd if isinstance(raw_cwd, str) and raw_cwd else str(Path.cwd())
    if name == "powershell":
        return {
            "decision": "deny",
            "label": "unsupported shell tool",
            "reason": "Blocked unsupported Pi shell tool: powershell",
        }
    if name == "subagent":
        if reason := _check_pi_subagent_args(args, cwd, home=home):
            return {"decision": "deny", "label": reason, "reason": f"Blocked subagent cwd ({reason})"}
        return {"decision": "allow"}
    if name == "bash":
        hit = _evaluate_shell_args(args, cwd, tool_label="bash", home=home, check_base_cwd=True)
        if hit is None:
            return {"decision": "allow"}
        if hit[0] == "deny":
            return {"decision": "deny", "label": hit[1], "reason": f"Blocked bash command ({hit[1]})"}
        return {
            "decision": "confirm",
            "label": hit[1],
            "preview": sanitize_preview(hit[2], max_len=240, match_span=hit[3]),
        }
    if name in PI_FILE_TOOLS:
        if name in {"find", "grep"} and (glob_reason := _check_pi_search_glob(name, args, cwd, home=home)):
            return {"decision": "deny", "reason": glob_reason}
        reason = _check_file_args(
            name,
            args,
            cwd,
            is_write=name in PI_WRITE_TOOLS,
            is_search=name in PI_SEARCH_TOOLS,
            home=home,
            strip_at=True,
        )
        return {"decision": "deny", "reason": reason} if reason else {"decision": "allow"}
    return {"decision": "allow"}


def _copilot_deny(reason: str) -> dict[str, Any]:
    return {"permissionDecision": "deny", "permissionDecisionReason": f"fmind-dot-guard: {reason}"}


def _copilot_ask(reason: str) -> dict[str, Any]:
    return {"permissionDecision": "ask", "permissionDecisionReason": f"fmind-dot-guard: {reason}"}


def _check_glob_pattern(pattern: str, cwd: str, *, home: str | None) -> str | None:
    raw_static = re.split(r"[*?\[\]{}]", pattern, maxsplit=1)[0]
    static = raw_static.rstrip("/")
    if static and (reason := check_blocked_path(static, cwd, is_write=False, is_search=True, home=home)):
        return reason
    if raw_static and not raw_static.endswith("/") and "/" in raw_static:
        parent = posixpath.dirname(raw_static) or "/"
        if reason := check_blocked_path(parent, cwd, is_write=False, is_search=True, home=home):
            return reason
    base = posixpath.basename(pattern.rstrip("/"))
    if base and not any(ch in base for ch in "*?[]{}"):
        return check_blocked_path(base, cwd, is_write=False, is_search=False, home=home)
    return None


def _parse_copilot_call(payload: Mapping[str, Any] | None) -> tuple[str, dict[str, Any], str] | str:
    if not isinstance(payload, Mapping):
        return "invalid or oversized hook payload"
    raw_name = payload.get("toolName") if "toolName" in payload else payload.get("tool_name")
    if not isinstance(raw_name, str) or not raw_name.strip():
        return "malformed Copilot hook payload"
    raw_args = payload.get("toolArgs") if "toolArgs" in payload else payload.get("tool_input")
    if isinstance(raw_args, str):
        try:
            raw_args = json.loads(raw_args) if raw_args.strip() else {}
        except (ValueError, RecursionError):
            return "invalid JSON in Copilot toolArgs"
    if not isinstance(raw_args, dict):
        return "malformed Copilot toolArgs"
    raw_cwd = payload.get("cwd")
    cwd = raw_cwd if isinstance(raw_cwd, str) and raw_cwd else str(Path.cwd())
    return raw_name.strip(), raw_args, cwd


def _check_copilot_patch(raw_name: str, args: Mapping[str, Any], cwd: str, *, home: str | None) -> str | None:
    patch_text = args.get("patch") if "patch" in args else args.get("input")
    if isinstance(patch_text, str) and (paths := [m.group(1).strip() for m in _PATCH_FILE_RE.finditer(patch_text)]):
        for target in paths:
            if reason := check_blocked_path(target, cwd, is_write=True, home=home):
                return reason
        return None
    return _check_file_args(raw_name, args, cwd, is_write=True, is_search=False, home=home)


def evaluate_copilot_tool_call(payload: Mapping[str, Any] | None, *, home: str | None = None) -> dict[str, Any]:
    parsed = _parse_copilot_call(payload)
    if isinstance(parsed, str):
        return _copilot_deny(parsed)
    raw_name, raw_args, cwd = parsed
    tool = raw_name.lower()
    if tool in COPILOT_SHELL_TOOLS:
        hit = _evaluate_shell_args(raw_args, cwd, tool_label=raw_name, home=home)
        if hit is None:
            return {}
        return _copilot_deny(hit[1]) if hit[0] == "deny" else _copilot_ask(hit[1])
    if tool == "apply_patch":
        reason = _check_copilot_patch(raw_name, raw_args, cwd, home=home)
        return _copilot_deny(reason) if reason else {}
    if tool in COPILOT_FILE_TOOLS:
        if (
            tool == "glob"
            and isinstance(pattern := raw_args.get("pattern"), str)
            and pattern.strip()
            and (reason := _check_glob_pattern(pattern.strip(), cwd, home=home))
        ):
            return _copilot_deny(reason)
        reason = _check_file_args(
            raw_name,
            raw_args,
            cwd,
            is_write=tool in COPILOT_WRITE_TOOLS,
            is_search=tool in COPILOT_SEARCH_TOOLS,
            home=home,
        )
        return _copilot_deny(reason) if reason else {}
    return {}


def main() -> None:
    mode = sys.argv[1] if len(sys.argv) == 2 else ""
    if mode not in {"pre-tool-use", "post-tool-use", "pi", "copilot"}:
        sys.stderr.write("Usage: guard.py pre-tool-use|post-tool-use|pi|copilot\n")
        raise SystemExit(2)
    payload: Mapping[str, Any] | None = None
    try:
        raw = sys.stdin.read(MAX_STDIN_BYTES + 1)
        if len(raw) <= MAX_STDIN_BYTES and isinstance(parsed := json.loads(raw), dict):
            payload = parsed
    except (ValueError, RecursionError, OSError):
        payload = None
    try:
        if mode == "pre-tool-use":
            result = evaluate_pre_tool_use(payload)
        elif mode == "post-tool-use":
            result = evaluate_post_tool_use(payload)
        elif mode == "pi":
            result = evaluate_pi_tool_call(payload)
        else:
            result = evaluate_copilot_tool_call(payload)
    except Exception:  # noqa: BLE001 - fail closed instead of crashing into fail-open hooks
        if mode == "post-tool-use":
            result = {"overwriteResult": "[redacted by fmind-dot-guard: internal error]"}
        elif mode == "copilot":
            result = _copilot_deny("internal error")
        else:
            result = _deny("internal error")
    sys.stdout.write(json.dumps(result) + "\n")


if __name__ == "__main__":
    main()
