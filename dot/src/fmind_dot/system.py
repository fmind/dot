"""Workstation diagnostics and installation freshness."""

import argparse
import json
import os
import re
import shlex
import shutil
import stat
import subprocess
import sys
import tomllib
from collections.abc import Callable, Sequence
from contextlib import nullcontext
from dataclasses import dataclass, replace
from pathlib import Path

from fmind_dot import __version__
from fmind_dot.auth import provider_ready
from fmind_dot.auth_probes import (
    GCLOUD_CLI_TOKEN,
    PROBE_TIMEOUT_SECONDS,
    adc_ready,
    gcloud_ready,
    github_plaintext_headless_ok,
    github_ready,
    github_status,
    github_token_plaintext,
)
from fmind_dot.config import expand_path, policy
from fmind_dot.errors import CommandTimeoutError, DotError, UsageError
from fmind_dot.process import CommandResult, run_parallel
from fmind_dot.reporting import diagnostic_report, status_line, style, use_color, write_json, write_table
from fmind_dot.state import State

_GIB = 1024**3
_DISK_FAIL_GIB, _DISK_WARN_GIB, _MEMORY_FAIL_GIB = 10, 20, 1
_PROBE_CONCURRENCY = 8
_SIGNING_PRIVATE_KEY, _SIGNING_PUBLIC_KEY = "~/.ssh/id_ed25519_signing", "~/.ssh/id_ed25519_signing.pub"
DOCTOR_SECRETS = ("~/.config/chezmoi/key.txt", _SIGNING_PRIVATE_KEY)
_SHARED_PERSONA, _SHARED_SKILLS = "~/.agents/AGENTS.md", "~/.agents/skills"
_AGENT_HOSTS: dict[str, tuple[str, str]] = {
    "agy": ("~/.gemini/GEMINI.md", "~/.gemini/config/skills"),
    "copilot": ("~/.copilot/copilot-instructions.md", ""),
}
_AGENT_REVIEWERS: dict[str, tuple[str, str]] = {
    "agy": ("~/.gemini/config/agents", "fmind-review-*.md"),
    "copilot": ("~/.copilot/agents", "fmind-review-*.agent.md"),
}
_AGY_SKILLS_JSON = "~/.gemini/config/skills.json"
_AGY_PLUGINS_JSON = "~/.gemini/config/plugins.json"
_AGY_AGENTS_JSON = "~/.gemini/config/agents.json"
_AGY_RULES_JSON = "~/.gemini/config/rules.json"
_AGY_HOOKS_JSON = "~/.gemini/config/hooks.json"

PACKAGE_DIRECTORY = Path(__file__).resolve().parent
DOCTOR_TOOLS: tuple[str, ...] = tuple(policy()["doctor_tools"])


@dataclass(frozen=True)
class CheckResult:
    name: str
    status: str
    details: str
    path: str = ""
    condition: str = ""
    group: str = ""

    def payload(self) -> dict[str, str]:
        fields = {"condition": self.condition, "path": self.path, "details": self.details, "group": self.group}
        return {"name": self.name, "status": self.status} | {k: v for k, v in fields.items() if v}


def _inspect_secret(label: str, *, fix: bool) -> CheckResult:
    try:
        info = (path := expand_path(label)).lstat()
    except FileNotFoundError:
        return CheckResult(label, "warn", "MISSING")
    except OSError:
        return CheckResult(label, "fail", "unable to inspect file")
    if not stat.S_ISREG(info.st_mode):
        return CheckResult(label, "fail", "not a regular file")
    if info.st_uid != os.getuid():
        return CheckResult(label, "fail", "not owned by current user")
    if (current := stat.S_IMODE(info.st_mode)) & ~0o600 == 0:
        return CheckResult(label, "pass", f"secure (permissions: {current:04o})")
    if not fix:
        return CheckResult(label, "fail", f"INSECURE permissions: {current:04o} (expected 0600)")
    open_mode = os.O_WRONLY if (current & 0o400 == 0 and current & 0o200) else os.O_RDONLY
    try:
        fd = os.open(path, open_mode | os.O_NOFOLLOW | os.O_NONBLOCK)
        try:
            fd_info = os.fstat(fd)
            if not stat.S_ISREG(fd_info.st_mode):
                return CheckResult(label, "fail", "not a regular file")
            if fd_info.st_uid != os.getuid():
                return CheckResult(label, "fail", "not owned by current user")
            os.fchmod(fd, 0o600)
        finally:
            os.close(fd)
        return CheckResult(label, "pass", "repaired (permissions: 0600)")
    except OSError:
        return CheckResult(label, "fail", f"INSECURE permissions: {current:04o} (repair failed; expected 0600)")


def _secret_results(*, fix: bool) -> list[CheckResult]:
    results = [_inspect_secret(secret, fix=fix) for secret in DOCTOR_SECRETS]
    if expand_path(_SIGNING_PRIVATE_KEY).is_file() and not expand_path(_SIGNING_PUBLIC_KEY).is_file():
        results.append(CheckResult(_SIGNING_PUBLIC_KEY, "warn", "MISSING"))
    if os.path.lexists(expand_path("~/.private.fish")):
        results.append(_inspect_secret("~/.private.fish", fix=fix))
    return results


def _probe(state: State, args: Sequence[str]) -> CommandResult | str:
    try:
        return state.runner.run(list(args), timeout=PROBE_TIMEOUT_SECONDS, check=False)
    except CommandTimeoutError:
        return "timed out"
    except DotError, OSError:
        return "failed"


def _tool_results(state: State) -> list[CheckResult]:
    def check(tool: str) -> CheckResult:
        if (path := state.runner.which(tool)) is None:
            return CheckResult(tool, "fail", "command not found", condition="missing")
        if isinstance(res := _probe(state, [str(path), "--version"]), str):
            return CheckResult(tool, "fail", f"capability probe {res}", str(path), "broken")
        ok = res.returncode == 0
        status, cond, word = ("pass", "healthy", "passed") if ok else ("fail", "broken", "failed")
        return CheckResult(tool, status, f"capability probe {word}", str(path), cond)

    return run_parallel(state.runner, check, DOCTOR_TOOLS, _PROBE_CONCURRENCY)


def _auth_results(state: State) -> list[CheckResult]:
    def github() -> CheckResult | bool:
        entry = github_status(state)
        if not github_ready(entry, reconcile=False):
            return False
        if not github_token_plaintext(entry):
            return True
        if github_plaintext_headless_ok(entry):
            return CheckResult("gh", "pass", "authenticated (headless 0600 hosts.yml)", condition="healthy")
        msg = "authenticated; token in plaintext hosts.yml: unlock the system keyring, then run gh auth logout and dot login github"
        return CheckResult("gh", "warn", msg, condition="insecure")

    configured = set(state.config.auth.login)
    checks: dict[str, tuple[str, bool, Callable[[], CheckResult | bool]]] = {
        "gh": ("gh", "github" in configured, github),
        "gcloud": ("gcloud", "gcp" in configured, lambda: gcloud_ready(state, GCLOUD_CLI_TOKEN)),
        "gcloud-adc": ("gcloud", "gcp" in configured, lambda: adc_ready(state)),
        "gws": ("gws", "workspace" in configured, lambda: provider_ready(state, "workspace")),
    }

    def run(item: tuple[str, tuple[str, bool, Callable[[], CheckResult | bool]]]) -> CheckResult:
        label, (tool, enabled, check) = item
        if not enabled:
            return CheckResult(label, "skip", "not configured in auth.login", condition="skipped")
        if (path := state.runner.which(tool)) is None:
            return CheckResult(label, "skip", f"{tool} not installed", condition="skipped")
        try:
            ready = check()
        except CommandTimeoutError:
            return CheckResult(label, "fail", "auth check timed out; state unknown", str(path), "broken")
        except (DotError, UsageError) as error:
            return CheckResult(label, "fail", f"auth check failed ({error})", str(path), "broken")
        except OSError:
            return CheckResult(label, "fail", "auth check failed; state unknown", str(path), "broken")
        if isinstance(ready, CheckResult):
            return replace(ready, path=str(path))
        st, msg, cond = (
            ("pass", "authenticated", "healthy") if ready else ("fail", "NOT authenticated", "unauthenticated")
        )
        return CheckResult(label, st, msg, str(path), cond)

    return run_parallel(state.runner, run, list(checks.items()), _PROBE_CONCURRENCY)


def _docker_results(state: State) -> list[CheckResult]:
    if (path := state.runner.which("docker")) is None:
        return [CheckResult("docker", "skip", "not installed (optional)", condition="skipped")]
    if isinstance(res := _probe(state, ["docker", "info"]), str):
        return [CheckResult("docker", "fail", f"service probe {res}", str(path), "broken")]
    st, msg, cond = ("pass", "running", "healthy") if res.returncode == 0 else ("warn", "not running", "stopped")
    return [CheckResult("docker", st, msg, str(path), cond)]


def _install_results(state: State) -> list[CheckResult]:
    if state.runner.which("chezmoi") is None:
        return [CheckResult("dot", "skip", "chezmoi not installed", condition="skipped")]
    src_res = _probe(state, ["chezmoi", "source-path"])
    source_text = "" if isinstance(src_res, str) or src_res.returncode else src_res.stdout.strip()
    if not source_text or len(source_text.splitlines()) != 1:
        return [CheckResult("dot", "warn", "could not resolve chezmoi source", condition="unknown")]
    source, installed = Path(source_text), str(PACKAGE_DIRECTORY)
    if not (source / "dot/src/fmind_dot").is_dir() or not (source / "dot/pyproject.toml").is_file():
        return [CheckResult("dot", "skip", "chezmoi source is not a Python dot checkout", condition="skipped")]
    if PACKAGE_DIRECTORY.parent.name == "src" and (PACKAGE_DIRECTORY.parents[1] / "pyproject.toml").is_file():
        msg = "running from a source checkout; check the deployed dot instead"
        return [CheckResult("dot", "skip", msg, installed, "skipped")]
    try:
        data = tomllib.loads((source / "dot/pyproject.toml").read_text(encoding="utf-8"))
        version = data.get("project", {}).get("version")
    except OSError, tomllib.TOMLDecodeError:
        return [CheckResult("dot", "fail", "could not verify installed Python package", condition="broken")]
    if version != __version__:
        return [CheckResult("dot", "fail", "STALE: installed version differs from source", installed, "stale")]
    return [CheckResult("dot", "pass", "installed Python package matches source", installed, "healthy")]


def _same_file(path: Path, target: Path) -> bool:
    try:
        return path.samefile(target)
    except OSError:
        return False


_SKILL_PATH_KEYS = frozenset({"path", "paths", "inherits", "directories", "dirs", "entries"})
_MANIFEST_IGNORED_KEYS = frozenset({"$schema", "include_only", "exclude"})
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
_MAX_SYMLINK_HOPS = 40
_MAX_AGY_JSON_BYTES = 1024 * 1024


def _collect_manifest_paths(node: object, *, under_path_key: bool = False) -> tuple[list[str], bool]:
    """Collect registered paths and report whether unrecognized non-empty global entries exist."""
    values: list[str] = []
    has_unknown = False
    if isinstance(node, str):
        if under_path_key:
            if node.strip():
                values.append(node.strip())
        elif node.strip():
            has_unknown = True
    elif isinstance(node, list):
        for item in node:
            sub_vals, sub_unknown = _collect_manifest_paths(item, under_path_key=under_path_key)
            values.extend(sub_vals)
            has_unknown = has_unknown or sub_unknown
    elif isinstance(node, dict):
        for k, v in node.items():
            if k in _MANIFEST_IGNORED_KEYS:
                continue
            if k in _SKILL_PATH_KEYS or under_path_key:
                sub_vals, sub_unknown = _collect_manifest_paths(v, under_path_key=True)
                values.extend(sub_vals)
                has_unknown = has_unknown or sub_unknown
            elif v not in (None, "", [], {}):
                has_unknown = True
    elif node not in (None, False):
        has_unknown = True
    return values, has_unknown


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


def _is_safe_path(raw: str, uid: int) -> bool:
    if not (raw.startswith(("/", "~/")) or raw == "~"):
        return False
    path = expand_path(raw)
    if ".." in path.parts:
        return False
    try:
        cur = Path(path.anchor)
        pending = list(path.parts[1:])
        hops = 0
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
                if linfo.st_uid not in (0, uid):
                    return False
                hops += 1
                if hops > _MAX_SYMLINK_HOPS:
                    return False
                link_target = nxt.readlink()
                if link_target.is_absolute():
                    cur = Path(link_target.anchor)
                    pending = list(link_target.parts[1:]) + pending
                else:
                    pending = list(link_target.parts) + pending
                continue
            if pending and not _is_safe_dir(linfo, uid):
                return False
            cur = nxt
        resolved = path.resolve(strict=True)
        info = resolved.stat()
        if not (stat.S_ISREG(info.st_mode) or stat.S_ISDIR(info.st_mode)):
            return False
        if info.st_uid not in (0, uid) or stat.S_IMODE(info.st_mode) & 0o022 != 0:
            return False
        for parent in resolved.parents:
            if not _is_safe_dir(parent.stat(), uid):
                return False
    except OSError:
        return False
    return True


def _looks_like_path(value: str) -> bool:
    return value.startswith(("~", "/")) or "/" in value or value in {".", ".."}


def _is_safe_arg_token(tok: str, uid: int) -> bool:
    if tok.startswith(("-C", "-f", "-s", "-r")) and len(tok) > 2:
        return _is_safe_path(tok[2:], uid)
    if "=" in tok and tok.startswith("-"):
        flag, _, val = tok.partition("=")
        if flag in _HOOK_PATH_FLAGS:
            return _is_safe_path(val, uid)
        return val.startswith(("http://", "https://")) or not _looks_like_path(val) or _is_safe_path(val, uid)
    return tok.startswith(("http://", "https://")) or not _looks_like_path(tok) or _is_safe_path(tok, uid)


def _are_safe_trailing_args(tokens: Sequence[str], uid: int) -> bool:
    expect_path = False
    for tok in tokens:
        if expect_path:
            if not _is_safe_path(tok, uid):
                return False
            expect_path = False
            continue
        if tok in _HOOK_PATH_FLAGS or tok in _UV_PATH_FLAGS:
            expect_path = True
            continue
        if not _is_safe_arg_token(tok, uid):
            return False
    return not expect_path


def _validate_uv_hook(tokens: list[str], uid: int) -> bool:
    """Validate a `uv run ...` hook command: require config isolation, script/project isolation, and safe wrapped command."""
    idx = 1
    config_isolated = False
    isolated = False
    script_mode = False
    while idx < len(tokens) and tokens[idx].startswith(("-", "+")):
        tok = tokens[idx]
        if tok == "--no-config":
            config_isolated = True
            idx += 1
        elif tok in {"--config-file", "--directory", "--project", "-C"}:
            if idx + 1 >= len(tokens) or not _is_safe_path(tokens[idx + 1], uid):
                return False
            config_isolated = config_isolated or tok == "--config-file"
            isolated = isolated or tok in _UV_ISOLATION_FLAGS
            idx += 2
        elif "=" in tok:
            flag, _, val = tok.partition("=")
            if flag not in {"--config-file", "--directory", "--project"} or not _is_safe_path(val, uid):
                return False
            config_isolated = config_isolated or flag == "--config-file"
            isolated = isolated or flag in _UV_ISOLATION_FLAGS
            idx += 1
        else:
            return False
    if idx >= len(tokens) or tokens[idx] != "run":
        return False
    idx += 1
    while idx < len(tokens) and tokens[idx].startswith(("-", "+")):
        tok = tokens[idx]
        if tok == "--":
            idx += 1
            break
        if tok == "--no-config":
            config_isolated = True
            idx += 1
            continue
        if tok in _UV_PATH_FLAGS:
            if idx + 1 >= len(tokens) or not _is_safe_path(tokens[idx + 1], uid):
                return False
            config_isolated = config_isolated or tok == "--config-file"
            isolated = isolated or tok in _UV_ISOLATION_FLAGS
            if tok in _UV_SCRIPT_FLAGS:
                script_mode = True
                return config_isolated and _are_safe_trailing_args(tokens[idx + 2 :], uid)
            idx += 2
            continue
        if tok.startswith(("-C", "-s")) and len(tok) > 2:
            if not _is_safe_path(tok[2:], uid):
                return False
            isolated = True
            if tok.startswith("-s"):
                script_mode = True
                return config_isolated and _are_safe_trailing_args(tokens[idx + 1 :], uid)
            idx += 1
            continue
        if "=" in tok:
            flag, _, val = tok.partition("=")
            if flag in _UV_PATH_FLAGS:
                if not _is_safe_path(val, uid):
                    return False
                config_isolated = config_isolated or flag == "--config-file"
                isolated = isolated or flag in _UV_ISOLATION_FLAGS
                if flag in _UV_SCRIPT_FLAGS:
                    script_mode = True
                    return config_isolated and _are_safe_trailing_args(tokens[idx + 1 :], uid)
                idx += 1
                continue
            if flag in _UV_VALUE_FLAGS:
                if _looks_like_path(val) and not _is_safe_path(val, uid):
                    return False
                idx += 1
                continue
            return False
        if tok in _UV_ISOLATION_FLAGS:
            isolated = True
            idx += 1
            continue
        if tok in _UV_VALUE_FLAGS:
            if idx + 1 >= len(tokens):
                return False
            if _looks_like_path(tokens[idx + 1]) and not _is_safe_path(tokens[idx + 1], uid):
                return False
            idx += 2
            continue
        if tok in {"--isolated", "--locked", "--quiet", "-q", "--offline", "--no-sync", "--frozen"}:
            idx += 1
            continue
        return False
    if not config_isolated or idx >= len(tokens):
        return False
    if script_mode:
        return _is_safe_path(tokens[idx], uid) and _are_safe_trailing_args(tokens[idx + 1 :], uid)
    if not isolated:
        return False
    return _validate_hook_tokens(tokens[idx:], uid)


def _validate_hook_tokens(tokens: list[str], uid: int) -> bool:
    idx = 0
    while idx < len(tokens) and "=" in tokens[idx]:
        name, _, val = tokens[idx].partition("=")
        if not _HOOK_ENV_NAME.fullmatch(name):
            break
        upper = name.upper()
        if upper in _DANGEROUS_HOOK_ENV or upper.startswith(_DANGEROUS_HOOK_ENV_PREFIXES):
            return False
        if _looks_like_path(val) and not _is_safe_path(val, uid):
            return False
        idx += 1
    if idx >= len(tokens):
        return False
    head = tokens[idx]
    head_name = Path(head).name
    if head.startswith(("-", "+")) or head_name in _DISALLOWED_HOOK_BINARIES:
        return False
    if _looks_like_path(head) and not _is_safe_path(head, uid):
        return False
    if head_name == "uv":
        return _validate_uv_hook(tokens[idx:], uid)
    is_interp = bool(_HOOK_INTERPRETER_RE.fullmatch(head_name))
    is_python = head_name == "python" or head_name.startswith("python3")
    isolated_sys_path = False
    expect_path, expect_value, interp_arg_seen, skip_module = False, False, False, False
    for tok in tokens[idx + 1 :]:
        if expect_path:
            if not _is_safe_path(tok, uid):
                return False
            expect_path = False
            continue
        if expect_value:
            if _looks_like_path(tok) and not _is_safe_path(tok, uid):
                return False
            expect_value = False
            continue
        if skip_module:
            if _looks_like_path(tok):
                return False
            skip_module, interp_arg_seen = False, True
            continue
        if tok == "-" and is_interp and not interp_arg_seen:
            return False
        if tok.startswith("-"):
            if is_interp and not interp_arg_seen:
                if tok in {"--eval", "--print"} or tok.startswith(("--eval=", "--print=")):
                    return False
                if is_python and tok in _PYTHON_VALUE_FLAGS:
                    expect_value = True
                    continue
                if is_python and tok.startswith(("-W", "-X")) and len(tok) > 2:
                    continue
                if not is_python and tok in {"-I", "-r"}:
                    expect_path = True
                    continue
                if not is_python and tok.startswith(("-I", "-r")) and len(tok) > 2:
                    if not _is_safe_path(tok[2:], uid):
                        return False
                    continue
                if not tok.startswith("--"):
                    flags = tok[1:]
                    if is_python and any(ch in {"I", "P"} for ch in flags):
                        isolated_sys_path = True
                    if any(ch in _HOOK_INLINE_SHORT for ch in flags):
                        return False
                if tok == "-m":
                    if is_python and not isolated_sys_path:
                        return False
                    skip_module = True
                    continue
                if tok.startswith("-m"):
                    if is_python and not isolated_sys_path:
                        return False
                    interp_arg_seen = True
                    continue
            if tok in _HOOK_PATH_FLAGS:
                expect_path = True
                continue
            if not _is_safe_arg_token(tok, uid):
                return False
            continue
        if is_interp and not interp_arg_seen:
            interp_arg_seen = True
            if not _is_safe_path(tok, uid):
                return False
        elif not _is_safe_arg_token(tok, uid):
            return False
    return not (expect_path or expect_value or skip_module)


def _is_safe_hook_command(cmd: object, uid: int) -> bool:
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
    return _validate_hook_tokens(tokens, uid)


def _inspect_agy_manifest(path: Path, label: str, kind: str, *, allowed_target: Path | None) -> list[str]:
    parsed, issues = _load_agy_json(path, label, (dict, list))
    if parsed is None:
        return issues
    raw_paths, has_unknown = _collect_manifest_paths(parsed, under_path_key=isinstance(parsed, list))
    external = sum(1 for raw in raw_paths if allowed_target is None or not _same_file(expand_path(raw), allowed_target))
    if external:
        issues.append(f"{label} registers {external} external path(s) globally (keep client {kind} project-local)")
    if has_unknown:
        issues.append(f"{label} contains unrecognized global entries (keep client {kind} project-local)")
    return issues


def _inspect_agy_isolation(shared_skills: Path) -> list[str]:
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


def _inspect_agent(name: str) -> CheckResult:
    persona_path, skills_path = _AGENT_HOSTS[name]
    shared = expand_path(_SHARED_SKILLS)
    checks: list[tuple[str, bool]] = [
        ("persona", _same_file(expand_path(persona_path), expand_path(_SHARED_PERSONA))),
        ("skills", _same_file(expand_path(skills_path or _SHARED_SKILLS), shared) and any(shared.glob("*/SKILL.md"))),
    ]
    if reviewer_spec := _AGENT_REVIEWERS.get(name):
        rev_dir = expand_path(reviewer_spec[0])
        checks.append(("reviewers", rev_dir.is_dir() and any(rev_dir.glob(reviewer_spec[1]))))
    if problems := [lbl for lbl, ok in checks if not ok]:
        msg = f"discovery broken ({','.join(problems)}); run chezmoi apply --force"
        return CheckResult(name, "fail", msg, condition="broken")
    if name == "agy" and (isolation_issues := _inspect_agy_isolation(shared)):
        return CheckResult(name, "warn", "; ".join(isolation_issues), condition="insecure")
    return CheckResult(name, "pass", "persona, skills, and reviewers configured", condition="healthy")


_VM_STAT_PAGE_SIZE_RE = re.compile(r"page size of (\d+) bytes")
_VM_STAT_AVAILABLE_KEYS = frozenset({"Pages free", "Pages inactive", "Pages speculative"})


def _parse_vm_stat_bytes(text: str) -> int | None:
    if (match := _VM_STAT_PAGE_SIZE_RE.search(text)) is None:
        return None
    page_size = int(match.group(1))
    pages = 0
    matched = 0
    try:
        for line in text.splitlines():
            key, sep, value = line.partition(":")
            if sep and key.strip() in _VM_STAT_AVAILABLE_KEYS:
                pages += int(value.strip().rstrip("."))
                matched += 1
    except ValueError:
        return None
    return pages * page_size if matched else None


def available_memory_bytes(meminfo: Path | None = None) -> int | None:
    if meminfo is None:
        if sys.platform == "darwin":
            try:
                res = subprocess.run(["/usr/bin/vm_stat"], capture_output=True, text=True, check=False, timeout=5)
            except OSError, subprocess.SubprocessError:
                return None
            return _parse_vm_stat_bytes(res.stdout) if res.returncode == 0 else None
        if sys.platform != "linux":
            return None
        meminfo = Path("/proc/meminfo")
    try:
        return next(
            (
                int(ln.split()[1]) * 1024
                for ln in meminfo.read_text(encoding="utf-8").splitlines()
                if ln.startswith("MemAvailable:")
            ),
            None,
        )
    except OSError, ValueError, IndexError:
        return None


def headroom_results(paths: list[Path] | None = None, *, memory: int | None = None) -> list[CheckResult]:
    tmpdir = os.environ.get("TMPDIR")
    candidates = paths or [Path.cwd(), Path.home(), Path("/var/tmp"), *([Path(tmpdir)] if tmpdir else [])]  # noqa: S108
    devices: dict[int, list[str]] = {}
    results: list[CheckResult] = []
    seen: set[Path] = set()
    for candidate in candidates:
        try:
            if (path := candidate.resolve()) not in seen and path.is_dir():
                seen.add(path)
                devices.setdefault(path.stat().st_dev, []).append(str(path))
        except OSError as error:
            results.append(CheckResult("disk", "warn", f"inaccessible path: {error}", str(candidate)))
    for members in devices.values():
        try:
            free = shutil.disk_usage(members[0]).free / _GIB
            status = "fail" if free < _DISK_FAIL_GIB else "warn" if free < _DISK_WARN_GIB else "pass"
            results.append(CheckResult("disk", status, f"{free:.1f} GiB free", ", ".join(members)))
        except OSError as error:
            results.append(CheckResult("disk", "warn", f"disk usage unavailable: {error}", ", ".join(members)))
    avail = available_memory_bytes() if memory is None else memory
    if avail is None:
        return [*results, CheckResult("memory", "warn", "available memory unknown on this platform")]
    gibs = avail / _GIB
    mem = CheckResult("memory", "fail" if gibs < _MEMORY_FAIL_GIB else "pass", f"{gibs:.1f} GiB available")
    return [*results, mem]


def run_doctor(state: State, *, fix: bool, deep: bool = False) -> list[CheckResult]:
    names = list(_AGENT_HOSTS)
    remedy = "free disk space or verify with `dot doctor --headroom`"
    disk = [
        r if r.status == "pass" else replace(r, details=f"{r.details}; {remedy}")
        for r in headroom_results(memory=0)
        if r.name == "disk"
    ]
    tasks: list[tuple[str, Callable[[], list[CheckResult]]]] = [
        ("docker", lambda: _docker_results(state)),
        ("tools", lambda: _tool_results(state)),
        ("install", lambda: _install_results(state)),
        ("agents", lambda: run_parallel(state.runner, _inspect_agent, names, len(names))),
    ]
    if deep:
        tasks.insert(0, ("auth", lambda: _auth_results(state)))
    probed = dict(run_parallel(state.runner, lambda item: (item[0], item[1]()), tasks, len(tasks)))
    sections = {
        "auth": probed.get("auth") or [CheckResult("authentication", "skip", "use --deep to probe providers")],
        "secrets": _secret_results(fix=fix),
        "docker": probed["docker"],
        "resources": disk,
        "tools": probed["tools"],
        "install": probed["install"],
        "agents": probed["agents"],
    }
    return [replace(item, group=group) for group, items in sections.items() for item in items]


def _attention_results(results: Sequence[CheckResult], *, quiet: bool) -> list[CheckResult]:
    return [i for i in results if i.status in {"fail", "warn"}] if quiet else list(results)


def _write_headroom(state: State, results: Sequence[CheckResult], *, as_json: bool, quiet: bool) -> None:
    shown = _attention_results(results, quiet=quiet)
    if as_json:
        payload = [replace(i, group="resources").payload() for i in shown]
        write_json(state.stdout, diagnostic_report("headroom", payload))
        return
    verdict = next((s.upper() for s in ("fail", "warn") if any(i.status == s for i in results)), "PASS")
    parts = [
        f"{r.name} {r.details}" + (f" ({r.path})" if r.path else "") + ("" if r.status == "pass" else f" [{r.status}]")
        for r in shown
    ]
    summary = "; ".join(parts) if parts else f"{len(results)} passed"
    lim = f" (limits: disk {_DISK_FAIL_GIB} GiB, warn {_DISK_WARN_GIB} GiB; memory {_MEMORY_FAIL_GIB} GiB)"
    badge = style(verdict, verdict.lower(), enabled=use_color(state.stdout, no_color=state.no_color))
    print(f"{badge} headroom: {summary}{'' if verdict == 'PASS' else lim}", file=state.stdout)


def _doctor_rows(results: Sequence[CheckResult], *, collapse_tools: bool) -> list[tuple[str, str, str, str]]:
    rows: list[tuple[str, str, str, str]] = []
    passed_tools = 0
    for item in results:
        if collapse_tools and item.group == "tools" and item.status == "pass":
            passed_tools += 1
            continue
        detail = f"{item.details} ({item.path})" if item.name == "disk" else item.details
        rows.append((item.group, item.name, item.status.upper(), detail))
    if passed_tools:
        insert_at = next((i for i, r in enumerate(rows) if r[0] in {"install", "agents"}), len(rows))
        rows.insert(insert_at, ("tools", f"tools ({passed_tools})", "PASS", "capability probes passed"))
    return rows


def _write_workstation_text(state: State, results: Sequence[CheckResult], *, quiet: bool) -> None:
    shown = _attention_results(results, quiet=quiet)
    if shown:
        rows = _doctor_rows(shown, collapse_tools=not quiet)

        def _tone(row_idx: int, col_idx: int, cell: str) -> str:
            if col_idx == 0:
                return "dim"
            if col_idx == 1:
                return "bold"
            if col_idx == 2:
                return cell.lower()
            return "dim" if rows[row_idx][2] == "SKIP" else ""

        write_table(
            state.stdout,
            ("GROUP", "CHECK", "STATUS", "DETAILS"),
            rows,
            cell_style=_tone,
            no_color=state.no_color,
            clip=True,
        )
    if quiet:
        verdict = "FAIL" if any(i.status == "fail" for i in results) else "PASS"
        labels = (("fail", "failed"), ("warn", "warned"), ("pass", "passed"), ("skip", "skipped"))
        counts = ((sum(1 for i in results if i.status == s), lbl) for s, lbl in labels)
        badge = style(verdict, verdict.lower(), enabled=use_color(state.stdout, no_color=state.no_color))
        print(f"{badge} doctor: {', '.join(f'{n} {lbl}' for n, lbl in counts if n)}", file=state.stdout)


def _doctor(state: State, args: argparse.Namespace) -> None:
    if args.headroom:
        if args.fix or args.deep:
            raise UsageError("--headroom cannot be combined with --fix or --deep")
        results = headroom_results()
        _write_headroom(state, results, as_json=args.as_json, quiet=args.quiet)
    else:
        _ = state.config
        progress = (
            status_line(state.stderr, "Running workstation & auth diagnostics...", no_color=state.no_color)
            if args.deep and not args.as_json
            else nullcontext()
        )
        with progress:
            results = run_doctor(state, fix=args.fix, deep=args.deep)
        if args.as_json:
            shown = _attention_results(results, quiet=args.quiet)
            write_json(state.stdout, diagnostic_report("workstation", [item.payload() for item in shown]))
        else:
            _write_workstation_text(state, results, quiet=args.quiet)
    if any(i.status == "fail" for i in results):
        raise SystemExit(1)
