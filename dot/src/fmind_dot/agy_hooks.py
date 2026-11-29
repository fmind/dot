"""Antigravity global hook command validation helpers."""

from __future__ import annotations

import re
import shlex
from collections.abc import Callable, Sequence
from pathlib import Path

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
_DANGEROUS_HOOK_ENV = frozenset({"BASH_ENV", "ENV", "HOME", "NODE_OPTIONS", "PATH", "VIRTUAL_ENV", "XDG_CONFIG_HOME"})
_DANGEROUS_HOOK_ENV_PREFIXES = ("DYLD_", "LD_", "PYTHON", "UV_")
_SHELL_OP_CHARS = frozenset({";", "&", "|", "<", ">", "(", ")", "{", "}", "*", "?", "["})
_HOOK_ENV_NAME = re.compile(r"^[A-Za-z_][A-Za-z0-9_]*$")
_HOOK_PATH_FLAGS = frozenset(
    {
        "--script",
        "--gui-script",
        "--project",
        "--file",
        "--config",
        "--config-file",
        "--directory",
        "--env-file",
        "--env-file-if-exists",
        "--with-editable",
        "--with-requirements",
        "--require",
        "--import",
        "--loader",
        "--experimental-loader",
        "-C",
        "-f",
        "-s",
        "-r",
    }
)
_HOOK_INTERPRETER_RE = re.compile(
    r"^(?:python(?:\d+(?:\.\d+)*)?|node(?:\d+)?|ruby(?:\d+(?:\.\d+)*)?|perl(?:\d+)?|bun|deno)$"
)
_HOOK_INLINE_SHORT = frozenset({"c", "e", "E", "p"})
_PYTHON_VALUE_FLAGS = frozenset({"-W", "-X", "--check-hash-based-pycs"})
_UV_PATH_FLAGS = frozenset(
    {
        "--config-file",
        "--directory",
        "--env-file",
        "--gui-script",
        "--project",
        "--script",
        "--with-editable",
        "--with-requirements",
        "-C",
        "-s",
    }
)
_UV_ISOLATION_FLAGS = frozenset({"--no-project", "--project", "--directory", "-C", "--script", "--gui-script", "-s"})
_UV_SCRIPT_FLAGS = frozenset({"--script", "--gui-script", "-s"})
_UV_VALUE_FLAGS = frozenset({"-p", "--python", "-w", "--with", "--python-preference", "--index", "--default-index"})
_UV_PREFIX_PATH_FLAGS = frozenset({"--config-file", "--directory", "--project", "-C"})
_UV_SIMPLE_FLAGS = frozenset({"--isolated", "--locked", "--quiet", "-q", "--offline", "--no-sync", "--frozen"})

SafePathFn = Callable[[str, int], bool]


def _looks_like_path(value: str) -> bool:
    return value.startswith(("~", "/")) or "/" in value or value in {".", ".."}


def _is_safe_arg_token(tok: str, uid: int, is_safe_path: SafePathFn) -> bool:
    if tok.startswith(("-C", "-f", "-s", "-r")) and len(tok) > 2:
        return is_safe_path(tok[2:], uid)
    if "=" in tok and tok.startswith("-"):
        flag, _, val = tok.partition("=")
        if flag in _HOOK_PATH_FLAGS:
            return is_safe_path(val, uid)
        return val.startswith(("http://", "https://")) or not _looks_like_path(val) or is_safe_path(val, uid)
    return tok.startswith(("http://", "https://")) or not _looks_like_path(tok) or is_safe_path(tok, uid)


def _are_safe_trailing_args(tokens: Sequence[str], uid: int, is_safe_path: SafePathFn) -> bool:
    expect_path = False
    for tok in tokens:
        if expect_path:
            if not is_safe_path(tok, uid):
                return False
            expect_path = False
            continue
        if tok in _HOOK_PATH_FLAGS or tok in _UV_PATH_FLAGS:
            expect_path = True
            continue
        if not _is_safe_arg_token(tok, uid, is_safe_path):
            return False
    return not expect_path


def _step_uv_prefix(tokens: list[str], idx: int, uid: int, is_safe_path: SafePathFn) -> tuple[int, bool, bool] | None:
    tok = tokens[idx]
    if tok == "--no-config":
        return idx + 1, True, False
    if tok in _UV_PREFIX_PATH_FLAGS:
        if idx + 1 >= len(tokens) or not is_safe_path(tokens[idx + 1], uid):
            return None
        return idx + 2, tok == "--config-file", tok in _UV_ISOLATION_FLAGS
    if "=" in tok:
        flag, _, val = tok.partition("=")
        if flag in {"--config-file", "--directory", "--project"} and is_safe_path(val, uid):
            return idx + 1, flag == "--config-file", flag in _UV_ISOLATION_FLAGS
    return None


def _step_uv_eq_flag(tok: str, idx: int, uid: int, is_safe_path: SafePathFn) -> tuple[int, bool, bool, bool] | None:
    flag, _, val = tok.partition("=")
    if flag in _UV_PATH_FLAGS:
        if not is_safe_path(val, uid):
            return None
        return idx + 1, flag == "--config-file", flag in _UV_ISOLATION_FLAGS, flag in _UV_SCRIPT_FLAGS
    if flag in _UV_VALUE_FLAGS and (not _looks_like_path(val) or is_safe_path(val, uid)):
        return idx + 1, False, False, False
    return None


def _step_uv_run_flag(
    tokens: list[str], idx: int, uid: int, is_safe_path: SafePathFn
) -> tuple[int, bool, bool, bool] | None:
    tok = tokens[idx]
    if tok == "--no-config":
        return idx + 1, True, False, False
    if tok in _UV_SIMPLE_FLAGS:
        return idx + 1, False, False, False
    if tok in _UV_ISOLATION_FLAGS and tok not in _UV_PATH_FLAGS:
        return idx + 1, False, True, False
    if tok in _UV_PATH_FLAGS:
        if idx + 1 >= len(tokens) or not is_safe_path(tokens[idx + 1], uid):
            return None
        return idx + 2, tok == "--config-file", tok in _UV_ISOLATION_FLAGS, tok in _UV_SCRIPT_FLAGS
    if tok.startswith(("-C", "-s")) and len(tok) > 2:
        return (idx + 1, False, True, tok.startswith("-s")) if is_safe_path(tok[2:], uid) else None
    if "=" in tok:
        return _step_uv_eq_flag(tok, idx, uid, is_safe_path)
    if tok in _UV_VALUE_FLAGS:
        if idx + 1 >= len(tokens) or (_looks_like_path(tokens[idx + 1]) and not is_safe_path(tokens[idx + 1], uid)):
            return None
        return idx + 2, False, False, False
    return None


def _validate_uv_hook(tokens: list[str], uid: int, is_safe_path: SafePathFn) -> bool:
    idx, config_isolated, isolated = 1, False, False
    while idx < len(tokens) and tokens[idx].startswith(("-", "+")):
        step = _step_uv_prefix(tokens, idx, uid, is_safe_path)
        if step is None:
            return False
        idx, cfg_hit, iso_hit = step
        config_isolated, isolated = config_isolated or cfg_hit, isolated or iso_hit
    if idx >= len(tokens) or tokens[idx] != "run":
        return False
    idx += 1
    while idx < len(tokens) and tokens[idx].startswith(("-", "+")):
        if tokens[idx] == "--":
            idx += 1
            break
        step = _step_uv_run_flag(tokens, idx, uid, is_safe_path)
        if step is None:
            return False
        idx, cfg_hit, iso_hit, is_script = step
        config_isolated, isolated = config_isolated or cfg_hit, isolated or iso_hit
        if is_script:
            return config_isolated and _are_safe_trailing_args(tokens[idx:], uid, is_safe_path)
    return config_isolated and isolated and idx < len(tokens) and _validate_hook_tokens(tokens[idx:], uid, is_safe_path)


def _skip_safe_env_prefix(tokens: list[str], uid: int, is_safe_path: SafePathFn) -> int | None:
    idx = 0
    while idx < len(tokens) and "=" in tokens[idx]:
        name, _, val = tokens[idx].partition("=")
        if not _HOOK_ENV_NAME.fullmatch(name):
            break
        upper = name.upper()
        if upper in _DANGEROUS_HOOK_ENV or upper.startswith(_DANGEROUS_HOOK_ENV_PREFIXES):
            return None
        if _looks_like_path(val) and not is_safe_path(val, uid):
            return None
        idx += 1
    return idx


def _check_interp_flag(
    tok: str, *, is_python: bool, isolated_sys_path: bool, uid: int, is_safe_path: SafePathFn
) -> tuple[str, bool] | None:
    if tok in {"--eval", "--print"} or tok.startswith(("--eval=", "--print=")):
        return None
    if is_python and tok in _PYTHON_VALUE_FLAGS:
        return "value", isolated_sys_path
    if is_python and tok.startswith(("-W", "-X")) and len(tok) > 2:
        return "ok", isolated_sys_path
    if not is_python and tok in {"-I", "-r"}:
        return "path", isolated_sys_path
    if not is_python and tok.startswith(("-I", "-r")) and len(tok) > 2:
        return ("ok", isolated_sys_path) if is_safe_path(tok[2:], uid) else None
    if not tok.startswith("--"):
        flags = tok[1:]
        isolated_sys_path = isolated_sys_path or (is_python and any(ch in {"I", "P"} for ch in flags))
        if any(ch in _HOOK_INLINE_SHORT for ch in flags):
            return None
    if tok == "-m":
        return ("module", isolated_sys_path) if (not is_python or isolated_sys_path) else None
    if tok.startswith("-m"):
        return ("done", isolated_sys_path) if (not is_python or isolated_sys_path) else None
    return "fallthrough", isolated_sys_path


def _consume_pending_arg(pending: str, tok: str, uid: int, is_safe_path: SafePathFn) -> tuple[bool, bool] | None:
    if pending == "path":
        return is_safe_path(tok, uid), False
    if pending == "value":
        return (not _looks_like_path(tok) or is_safe_path(tok, uid)), False
    if pending == "module":
        return (not _looks_like_path(tok)), True
    return None


def _handle_flag_arg(
    tok: str,
    *,
    is_interp: bool,
    interp_done: bool,
    is_python: bool,
    isolated_sys_path: bool,
    uid: int,
    is_safe_path: SafePathFn,
) -> tuple[str, bool, bool] | None:
    if is_interp and not interp_done:
        res = _check_interp_flag(
            tok, is_python=is_python, isolated_sys_path=isolated_sys_path, uid=uid, is_safe_path=is_safe_path
        )
        if res is None:
            return None
        action, isolated_sys_path = res
        if action in {"path", "value", "module"}:
            return action, False, isolated_sys_path
        if action == "done":
            return "", True, isolated_sys_path
        if action == "ok":
            return "", False, isolated_sys_path
    if tok in _HOOK_PATH_FLAGS:
        return "path", interp_done, isolated_sys_path
    return ("", interp_done, isolated_sys_path) if _is_safe_arg_token(tok, uid, is_safe_path) else None


def _validate_hook_args(
    args: Sequence[str], *, is_interp: bool, is_python: bool, uid: int, is_safe_path: SafePathFn
) -> bool:
    isolated_sys_path = interp_done = False
    pending = ""
    for tok in args:
        if (consumed := _consume_pending_arg(pending, tok, uid, is_safe_path)) is not None:
            ok, done_now = consumed
            if not ok:
                return False
            pending, interp_done = "", interp_done or done_now
        elif tok == "-" and is_interp and not interp_done:
            return False
        elif tok.startswith("-"):
            step = _handle_flag_arg(
                tok,
                is_interp=is_interp,
                interp_done=interp_done,
                is_python=is_python,
                isolated_sys_path=isolated_sys_path,
                uid=uid,
                is_safe_path=is_safe_path,
            )
            if step is None:
                return False
            pending, interp_done, isolated_sys_path = step
        elif is_interp and not interp_done:
            interp_done = True
            if not is_safe_path(tok, uid):
                return False
        elif not _is_safe_arg_token(tok, uid, is_safe_path):
            return False
    return not pending


def _validate_hook_tokens(tokens: list[str], uid: int, is_safe_path: SafePathFn) -> bool:
    idx = _skip_safe_env_prefix(tokens, uid, is_safe_path)
    if idx is None or idx >= len(tokens):
        return False
    head = tokens[idx]
    head_name = Path(head).name
    if head.startswith(("-", "+")) or head_name in _DISALLOWED_HOOK_BINARIES:
        return False
    if _looks_like_path(head) and not is_safe_path(head, uid):
        return False
    if head_name == "uv":
        return _validate_uv_hook(tokens[idx:], uid, is_safe_path)
    is_interp = bool(_HOOK_INTERPRETER_RE.fullmatch(head_name))
    is_python = head_name == "python" or head_name.startswith("python3")
    return _validate_hook_args(
        tokens[idx + 1 :], is_interp=is_interp, is_python=is_python, uid=uid, is_safe_path=is_safe_path
    )


def is_safe_hook_command(cmd: object, uid: int, is_safe_path: SafePathFn) -> bool:
    """Validate a global hook command: no shell operators, dangerous env overrides, relative paths, or writable targets."""
    if isinstance(cmd, list):
        if not cmd or not all(isinstance(t, str) and t for t in cmd):
            return False
        if any(any(ch in t for ch in ("\n", "\r", "`", "$")) or any(ch in _SHELL_OP_CHARS for ch in t) for t in cmd):
            return False
        tokens = list(cmd)
    elif isinstance(cmd, str) and cmd.strip() and not any(ch in cmd for ch in ("\n", "\r", "`", "$")):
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
    return _validate_hook_tokens(tokens, uid, is_safe_path)
