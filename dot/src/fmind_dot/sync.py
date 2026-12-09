"""Merge declarative JSON/JSONC configuration specs into host-shared config files."""

from __future__ import annotations

import argparse
import copy
import difflib
import functools
import json
import os
import re
import shlex
import stat
import subprocess
import sys
from collections.abc import Mapping
from dataclasses import dataclass
from pathlib import Path
from typing import Any

from fmind_dot.errors import DotError, UsageError
from fmind_dot.pi_packages import format_pi_package_drift, inspect_pi_packages, reconcile_pi_packages
from fmind_dot.private_files import write_atomic_file
from fmind_dot.reporting import display_path, style, use_color, write_json
from fmind_dot.state import State

_ALLOWED_SPEC_KEYS = frozenset(
    {"target", "mode", "format", "os", "only_if_exists", "defaults", "managed", "union", "env_managed"}
)
_SUPPORTED_FORMATS = frozenset({"json", "jsonc"})
_SUPPORTED_OS = frozenset({"linux", "darwin"})
_TOKEN_RE = re.compile(r"\$\{(?P<expr>[^{}]+)\}")
_MODE_RE = re.compile(r"^0?[0-7]{3,4}$")
_JSONC_COMMENT_RE = re.compile(r'"(?:\\.|[^"\\])*"|//[^\r\n]*|/\*[\s\S]*?\*/|/\*')
_JSONC_COMMA_RE = re.compile(r'"(?:\\.|[^"\\])*"|,(\s*[}\]])')


@dataclass(frozen=True, slots=True)
class SyncResult:
    """Outcome of evaluating or applying one JSON config spec."""

    spec: str
    target: Path
    status: str
    reason: str = ""
    diff: str = ""


def _current_os() -> str:
    return "darwin" if sys.platform == "darwin" else "linux"


@functools.cache
def _default_python3() -> str:
    """Resolve /usr/bin/python3 only when backed by a working interpreter (never macOS's uninstalled CLT xcrun stub)."""
    usr_python = Path("/usr/bin/python3")
    if not usr_python.is_file():
        return "python3"
    if sys.platform != "darwin":
        return "/usr/bin/python3"
    if Path("/Library/Developer/CommandLineTools/usr/bin/python3").is_file():
        return "/usr/bin/python3"
    try:
        res = subprocess.run(
            ["/usr/bin/xcode-select", "-p"],
            stdin=subprocess.DEVNULL,
            capture_output=True,
            text=True,
            check=False,
            timeout=5,
        )
    except OSError, subprocess.SubprocessError:
        return "python3"
    if res.returncode == 0 and (dev_dir := res.stdout.strip()) and (Path(dev_dir) / "usr/bin/python3").is_file():
        return "/usr/bin/python3"
    return "python3"


def _strip_jsonc(text: str, path: Path) -> str:
    """Strip JSONC comments and trailing commas while failing closed on unclosed block comments."""

    def _replace_comment(match: re.Match[str]) -> str:
        piece = match.group(0)
        if piece.startswith('"'):
            return piece
        if piece == "/*":
            raise DotError(f"{path}: unterminated block comment in JSONC")
        return ""

    without_comments = _JSONC_COMMENT_RE.sub(_replace_comment, text)
    return _JSONC_COMMA_RE.sub(lambda m: m.group(1) if m.group(1) is not None else m.group(0), without_comments)


def parse_json_object(text: str, path: Path, *, fmt: str = "json") -> dict[str, Any]:
    """Parse a JSON or JSONC string and require a top-level object."""
    if not text.strip():
        return {}
    payload = _strip_jsonc(text, path) if fmt == "jsonc" else text
    try:
        value = json.loads(payload)
    except (ValueError, RecursionError) as error:
        raise DotError(f"{path}: invalid {fmt.upper()}: {error}") from error
    if not isinstance(value, dict):
        raise DotError(f"{path}: existing configuration must be an object")
    return value


def _json_equal(left: Any, right: Any) -> bool:
    """Deep JSON equality that distinguishes bool from int."""
    if type(left) is not type(right):
        return False
    if isinstance(left, dict):
        return left.keys() == right.keys() and all(_json_equal(left[k], right[k]) for k in left)
    if isinstance(left, list):
        return len(left) == len(right) and all(_json_equal(a, b) for a, b in zip(left, right, strict=True))
    return bool(left == right)


def _deep_merge(base: dict[str, Any], override: dict[str, Any]) -> dict[str, Any]:
    merged = copy.deepcopy(base)
    for key, value in override.items():
        if isinstance(value, dict) and isinstance(merged.get(key), dict):
            merged[key] = _deep_merge(merged[key], value)
        else:
            merged[key] = copy.deepcopy(value)
    return merged


def _resolve_home_rel(raw: str, home: Path, spec_path: Path) -> Path:
    if not raw.startswith("~/") or len(raw) <= 2:
        raise DotError(f"{spec_path}: path must start with '~/': {raw!r}")
    rel = Path(raw[2:])
    if rel.is_absolute() or ".." in rel.parts:
        raise DotError(f"{spec_path}: path escapes home directory: {raw!r}")
    return home / rel


def _expand_token(expr: str, *, home: Path, env: Mapping[str, str], python3_bin: str, spec_path: Path) -> str:
    if expr == "python3":
        return python3_bin
    if expr.startswith("path:"):
        return str(_resolve_home_rel(expr[5:], home, spec_path))
    if expr.startswith("sh:"):
        return shlex.quote(str(_resolve_home_rel(expr[3:], home, spec_path)))
    if expr.startswith("env:"):
        body = expr[4:]
        if ":-" in body:
            name, default = body.split(":-", 1)
            return env.get(name) or default
        return env.get(body, "")
    raise DotError(f"{spec_path}: unknown placeholder ${{{expr}}}")


def _expand_value(value: Any, *, home: Path, env: Mapping[str, str], python3_bin: str, spec_path: Path) -> Any:
    if isinstance(value, str):
        return _TOKEN_RE.sub(
            lambda m: _expand_token(m.group("expr"), home=home, env=env, python3_bin=python3_bin, spec_path=spec_path),
            value,
        )
    if isinstance(value, list):
        return [_expand_value(item, home=home, env=env, python3_bin=python3_bin, spec_path=spec_path) for item in value]
    if isinstance(value, dict):
        return {
            key: _expand_value(val, home=home, env=env, python3_bin=python3_bin, spec_path=spec_path)
            for key, val in value.items()
        }
    return value


def _union_lists(existing: Any, spec_items: list[Any], dotted: str) -> list[Any]:
    if existing is None:
        base: list[Any] = []
    elif isinstance(existing, list):
        base = existing
    else:
        raise DotError(f"{dotted} must be an array")
    combined: list[Any] = []
    for item in [*base, *spec_items]:
        if not any(_json_equal(item, seen) for seen in combined):
            combined.append(copy.deepcopy(item))
    return combined


def _apply_union(
    current: dict[str, Any], desired: dict[str, Any], union_spec: dict[str, Any], *, prefix: str = ""
) -> None:
    for key, spec_val in union_spec.items():
        dotted = f"{prefix}.{key}" if prefix else key
        existing = current.get(key)
        if isinstance(spec_val, dict):
            if existing is not None and not isinstance(existing, dict):
                raise DotError(f"{dotted} must be an object")
            target_dict = desired.get(key)
            if not isinstance(target_dict, dict):
                target_dict = {}
                desired[key] = target_dict
            _apply_union(existing or {}, target_dict, spec_val, prefix=dotted)
        elif isinstance(spec_val, list):
            desired[key] = _union_lists(existing, spec_val, dotted)
        else:
            raise DotError(f"union spec at {dotted} must be an object or array")


def _load_spec(spec_path: Path) -> dict[str, Any]:
    raw = parse_json_object(spec_path.read_text(encoding="utf-8"), spec_path, fmt="json")
    unknown = sorted(set(raw) - _ALLOWED_SPEC_KEYS)
    if unknown:
        raise DotError(f"{spec_path}: unknown spec keys: {', '.join(unknown)}")
    if not isinstance(raw.get("target"), str):
        raise DotError(f"{spec_path}: target must be a string")
    fmt = raw.get("format", "json")
    if not isinstance(fmt, str) or fmt not in _SUPPORTED_FORMATS:
        raise DotError(f"{spec_path}: unsupported config format {fmt!r}")
    os_name = raw.get("os")
    if os_name is not None and (not isinstance(os_name, str) or os_name not in _SUPPORTED_OS):
        raise DotError(f"{spec_path}: unsupported os filter {os_name!r}")
    mode_str = raw.get("mode", "0600")
    if not isinstance(mode_str, str) or not _MODE_RE.fullmatch(mode_str):
        raise DotError(f"{spec_path}: mode must be an octal string like '0600'")
    if not isinstance(raw.get("only_if_exists", False), bool):
        raise DotError(f"{spec_path}: only_if_exists must be a boolean")
    for field in ("defaults", "managed", "union"):
        val = raw.get(field)
        if val is not None and not isinstance(val, dict):
            raise DotError(f"{spec_path}: {field} must be an object")
    env_managed = raw.get("env_managed", [])
    if not isinstance(env_managed, list):
        raise DotError(f"{spec_path}: env_managed must be an array")
    for item in env_managed:
        if (
            not isinstance(item, dict)
            or not isinstance(item.get("when"), str)
            or not isinstance(item.get("managed"), dict)
        ):
            raise DotError(f"{spec_path}: each env_managed entry must have string 'when' and object 'managed'")
    return raw


def _reject_symlink_path(path: Path, home: Path, label: str) -> None:
    if path.is_relative_to(home):
        current = home
        for part in path.relative_to(home).parts:
            current = current / part
            if current.is_symlink():
                raise DotError(f"refusing symlinked {label}: {current}")
        return
    if path.is_symlink():
        raise DotError(f"refusing symlinked {label}: {path}")


def _lstat_regular(path: Path) -> os.stat_result | None:
    try:
        info = path.lstat()
    except FileNotFoundError:
        return None
    if stat.S_ISLNK(info.st_mode):
        raise DotError(f"refusing symlinked config file: {path}")
    if not stat.S_ISREG(info.st_mode):
        raise DotError(f"refusing non-regular config file: {path}")
    return info


def _chmod_regular(path: Path, mode: int) -> None:
    flags = os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0) | getattr(os, "O_NONBLOCK", 0)
    fd = os.open(path, flags)
    try:
        fd_stat = os.fstat(fd)
        if not stat.S_ISREG(fd_stat.st_mode):
            raise DotError(f"refusing non-regular config file: {path}")
        if hasattr(os, "geteuid") and fd_stat.st_uid != os.geteuid():
            raise DotError(f"refusing config file owned by uid {fd_stat.st_uid}: {path}")
        os.fchmod(fd, mode)
    finally:
        os.close(fd)


def _ensure_private_parents(directory: Path, home: Path) -> None:
    _reject_symlink_path(directory, home, "config directory")
    if directory.is_dir():
        return
    missing: list[Path] = []
    cur = directory
    while cur != home and not cur.exists():
        missing.append(cur)
        cur = cur.parent
    for part in reversed(missing):
        part.mkdir(mode=0o700, exist_ok=True)
        part.chmod(0o700)


def merge_spec(
    spec_path: Path,
    existing_text: str,
    *,
    home: Path,
    env: Mapping[str, str],
    os_name: str,
    python3_bin: str | None = None,
) -> tuple[str | None, str]:
    """Merge one spec against existing text; returns (rendered_or_None_if_unchanged_or_skipped, status)."""
    spec = _load_spec(spec_path)
    if (required_os := spec.get("os")) is not None and required_os != os_name:
        return None, "skipped-os"
    if spec.get("only_if_exists", False) and not existing_text.strip():
        return None, "skipped-missing"

    py_bin = python3_bin if python3_bin is not None else _default_python3()
    fmt = str(spec.get("format", "json"))
    target = _resolve_home_rel(spec["target"], home, spec_path)
    current = parse_json_object(existing_text, target, fmt=fmt)

    defaults = _expand_value(spec.get("defaults") or {}, home=home, env=env, python3_bin=py_bin, spec_path=spec_path)
    managed = _expand_value(spec.get("managed") or {}, home=home, env=env, python3_bin=py_bin, spec_path=spec_path)
    for entry in spec.get("env_managed") or []:
        if env.get(entry["when"]):
            extra = _expand_value(entry["managed"], home=home, env=env, python3_bin=py_bin, spec_path=spec_path)
            managed = _deep_merge(managed, extra)

    desired = _deep_merge(_deep_merge(defaults, current), managed)
    if union_spec := spec.get("union"):
        expanded_union = _expand_value(union_spec, home=home, env=env, python3_bin=py_bin, spec_path=spec_path)
        _apply_union(current, desired, expanded_union)

    if existing_text.strip() and _json_equal(current, desired):
        return None, "ok"
    return json.dumps(desired, indent=2, ensure_ascii=False) + "\n", "changed"


def _default_source(home: Path, env: Mapping[str, str]) -> Path:
    if from_env := env.get("CHEZMOI_SOURCE_DIR", "").strip():
        return Path(from_env).expanduser()
    return home / ".local/share/chezmoi"


def _sync_one_spec(
    spec_path: Path,
    *,
    resolved_home: Path,
    active_env: Mapping[str, str],
    active_os: str,
    write: bool,
    python3_bin: str | None,
) -> SyncResult:
    spec = _load_spec(spec_path)
    target = _resolve_home_rel(spec["target"], resolved_home, spec_path)
    mode = int(spec.get("mode", "0600"), 8)
    if (required_os := spec.get("os")) is not None and required_os != active_os:
        return SyncResult(spec_path.name, target, "skipped", reason=f"{required_os} only")

    _reject_symlink_path(target.parent, resolved_home, "config directory")
    info = _lstat_regular(target)
    existing = ""
    if info is not None:
        try:
            existing = target.read_text(encoding="utf-8")
        except UnicodeDecodeError as error:
            raise DotError(f"{target} is not valid UTF-8") from error
        except OSError as error:
            raise DotError(f"failed to read config file {target}: {error}") from error

    rendered, status = merge_spec(
        spec_path, existing, home=resolved_home, env=active_env, os_name=active_os, python3_bin=python3_bin
    )
    if status == "skipped-missing":
        return SyncResult(spec_path.name, target, "skipped", reason="absent")

    label = f"~/{target.relative_to(resolved_home)}" if target.is_relative_to(resolved_home) else str(target)
    if status == "ok" or rendered is None:
        if info is None or stat.S_IMODE(info.st_mode) == mode:
            return SyncResult(spec_path.name, target, "ok")
        mode_note = f"mode {stat.S_IMODE(info.st_mode):04o} -> {mode:04o}"
        if write:
            try:
                _chmod_regular(target, mode)
            except OSError as error:
                raise DotError(f"failed to chmod config file {target}: {error}") from error
        return SyncResult(spec_path.name, target, "changed", reason=mode_note, diff=f"# {label}: {mode_note}\n")

    diff_text = "".join(
        difflib.unified_diff(
            existing.splitlines(keepends=True),
            rendered.splitlines(keepends=True),
            fromfile=f"a/{label}",
            tofile=f"b/{label}",
        )
    )
    if write:
        _ensure_private_parents(target.parent, resolved_home)
        try:
            write_atomic_file(target, rendered.encode("utf-8"), mode=mode)
        except OSError as error:
            raise DotError(f"failed to write config file {target}: {error}") from error
    return SyncResult(spec_path.name, target, "changed", diff=diff_text)


def sync_configs(
    source: Path,
    *,
    home: Path | None = None,
    env: Mapping[str, str] | None = None,
    os_name: str | None = None,
    write: bool = True,
    python3_bin: str | None = None,
) -> list[SyncResult]:
    """Evaluate or apply every spec under ``source / 'configs'``."""
    resolved_home = (home or Path.home()).resolve()
    active_env = os.environ if env is None else env
    active_os = _current_os() if os_name is None else os_name
    config_dir = source / "configs"
    if not config_dir.is_dir():
        raise DotError(f"config specs directory not found: {config_dir}")
    return [
        _sync_one_spec(
            spec_path,
            resolved_home=resolved_home,
            active_env=active_env,
            active_os=active_os,
            write=write,
            python3_bin=python3_bin,
        )
        for spec_path in sorted(config_dir.glob("*.json"))
    ]


def _resolve_sync_source(raw_arg: Path | None, home: Path) -> Path:
    raw_source = raw_arg or _default_source(home, os.environ)
    try:
        return raw_source.expanduser().resolve()
    except (OSError, RuntimeError) as error:
        if raw_arg is not None:
            raise UsageError(f"invalid --source path {raw_source}: {error}") from error
        raise DotError(f"invalid CHEZMOI_SOURCE_DIR {raw_source}: {error}") from error


def _write_sync_text(state: State, results: list[SyncResult], *, check: bool, quiet: bool) -> None:
    color = use_color(state.stdout, no_color=state.no_color)
    verb = "would update" if check else "updated"
    for res in results:
        if quiet and res.status != "changed":
            continue
        shown = display_path(str(res.target))
        if res.status == "changed":
            detail = f"{verb} ({res.reason})" if res.reason else verb
            state.stdout.write(f"{style('+', 'pass', enabled=color)} {style(shown, 'bold', enabled=color)}: {detail}\n")
        elif res.status == "skipped":
            note = f"skipped ({res.reason})" if res.reason else "skipped"
            state.stdout.write(f"{style('○', 'dim', enabled=color)} {shown}: {style(note, 'dim', enabled=color)}\n")
        else:
            state.stdout.write(f"{style('✓', 'dim', enabled=color)} {shown}: {style('ok', 'dim', enabled=color)}\n")


def _sync_pi_packages(state: State, home: Path, results: list[SyncResult], *, write: bool) -> None:
    pi_target = home / ".pi/agent/git"
    if not write:
        if pi_drift := inspect_pi_packages(home):
            summary = format_pi_package_drift(pi_drift)
            results.append(
                SyncResult("pi-packages", pi_target, "changed", reason=summary, diff=f"# ~/.pi/agent/git: {summary}\n")
            )
        return
    pi_status, pi_reason = reconcile_pi_packages(home, state.runner)
    if pi_status == "changed":
        results.append(SyncResult("pi-packages", pi_target, "changed", reason=pi_reason))
    elif pi_status == "warn":
        results.append(SyncResult("pi-packages", pi_target, "skipped", reason=pi_reason))
        state.stderr.write(f"warning: {pi_reason}\n")
    elif pi_status == "skipped" and pi_reason:
        results.append(SyncResult("pi-packages", pi_target, "skipped", reason=pi_reason))


def _sync(state: State, args: argparse.Namespace) -> None:
    if args.diff and (args.as_json or args.quiet):
        raise UsageError("--diff cannot be combined with --json or --quiet")
    home = Path.home().resolve()
    source = _resolve_sync_source(args.source, home)
    write = not (args.diff or args.check)
    results = sync_configs(source, home=home, write=write)
    _sync_pi_packages(state, home, results, write=write)
    changed = any(r.status == "changed" for r in results)

    if args.as_json:
        shown_results = [r for r in results if not args.quiet or r.status == "changed"]
        write_json(
            state.stdout,
            {
                "schema": "dot.sync/v1",
                "source": str(source),
                "changed": changed,
                "results": [
                    {
                        "spec": r.spec,
                        "target": str(r.target),
                        "status": r.status,
                        **({"reason": r.reason} if r.reason else {}),
                    }
                    for r in shown_results
                ],
            },
        )
    elif args.diff:
        for res in results:
            if res.diff:
                state.stdout.write(res.diff)
    else:
        _write_sync_text(state, results, check=args.check, quiet=args.quiet)

    if args.check and changed:
        raise SystemExit(1)
