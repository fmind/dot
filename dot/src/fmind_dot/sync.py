"""Sync declarative JSON/JSONC configs, managed shell profile blocks, and skill symlinks."""

from __future__ import annotations

import argparse
import copy
import difflib
import json
import os
import re
import stat
import sys
from collections.abc import Mapping
from pathlib import Path
from typing import Any

lazy import yaml

from fmind_dot.errors import DotError, UsageError
from fmind_dot.private_files import lstat_regular, reject_symlink_path, repair_regular_file, write_atomic_file
from fmind_dot.reporting import display_path, style, use_color, write_json
from fmind_dot.state import State
from fmind_dot.sync_hooks import SyncResult, sync_workstation_hooks

_ALLOWED_SPEC_KEYS = frozenset({"target", "mode", "format", "os", "defaults", "managed", "remove"})
_ALLOWED_SHELL_KEYS = frozenset({"target", "mode", "os", "blocks"})
_ALLOWED_BLOCK_KEYS = frozenset({"name", "position", "body"})
_SUPPORTED_FORMATS = frozenset({"json", "jsonc"})
_SUPPORTED_OS = frozenset({"linux", "darwin"})
_SUPPORTED_POSITIONS = frozenset({"top", "bottom"})
_HOST_SKILL_LINK = ".gemini/config/skills"
_HOST_SKILL_TARGET = Path("../../.agents/skills")
_TOKEN_RE = re.compile(r"\$\{(?P<expr>[^{}]+)\}")
_MODE_RE = re.compile(r"^0?[0-7]{3,4}$")
_JSONC_COMMENT_RE = re.compile(r'"(?:\\.|[^"\\])*"|//[^\r\n]*|/\*[\s\S]*?\*/|/\*')
_JSONC_COMMA_RE = re.compile(r'"(?:\\.|[^"\\])*"|,(\s*[}\]])')


def _current_os() -> str:
    return "darwin" if sys.platform == "darwin" else "linux"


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
    payload = _strip_jsonc(text, path) if fmt == "jsonc" else text
    if not payload.strip():
        return {}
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


def _expand_token(expr: str, *, home: Path, spec_path: Path) -> str:
    if expr.startswith("path:"):
        return str(_resolve_home_rel(expr[5:], home, spec_path))
    raise DotError(f"{spec_path}: unknown placeholder ${{{expr}}}")


def _expand_value(value: Any, *, home: Path, spec_path: Path) -> Any:
    if isinstance(value, str):
        return _TOKEN_RE.sub(lambda m: _expand_token(m.group("expr"), home=home, spec_path=spec_path), value)
    if isinstance(value, list):
        return [_expand_value(item, home=home, spec_path=spec_path) for item in value]
    if isinstance(value, dict):
        return {key: _expand_value(val, home=home, spec_path=spec_path) for key, val in value.items()}
    return value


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
    for field in ("defaults", "managed"):
        val = raw.get(field)
        if val is not None and not isinstance(val, dict):
            raise DotError(f"{spec_path}: {field} must be an object")
    remove = raw.get("remove")
    if remove is not None and (not isinstance(remove, list) or not all(isinstance(k, str) for k in remove)):
        raise DotError(f"{spec_path}: remove must be a list of strings")
    return raw


def _chmod_regular(path: Path, mode: int) -> None:
    info = lstat_regular(path, label="config file")
    if info is None:
        raise DotError(f"missing config file: {path}")
    if (err := repair_regular_file(path, stat.S_IMODE(info.st_mode), expected_mode=mode)) is not None:
        raise DotError(f"{err}: {path}")


def _ensure_private_parents(directory: Path, home: Path) -> None:
    reject_symlink_path(directory, home, "config directory")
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


def _merge_loaded_spec(
    spec_path: Path,
    spec: Mapping[str, Any],
    existing_text: str,
    *,
    home: Path,
    os_name: str,
) -> tuple[str | None, str]:
    if (required_os := spec.get("os")) is not None and required_os != os_name:
        return None, "skipped-os"

    fmt = str(spec.get("format", "json"))
    target = _resolve_home_rel(spec["target"], home, spec_path)
    current = parse_json_object(existing_text, target, fmt=fmt)

    defaults = _expand_value(spec.get("defaults") or {}, home=home, spec_path=spec_path)
    managed = _expand_value(spec.get("managed") or {}, home=home, spec_path=spec_path)
    desired = _deep_merge(_deep_merge(defaults, current), managed)
    for key in spec.get("remove") or ():
        desired.pop(key, None)

    if existing_text.strip() and _json_equal(current, desired):
        return None, "ok"
    return json.dumps(desired, indent=2, ensure_ascii=False) + "\n", "changed"


def merge_spec(
    spec_path: Path,
    existing_text: str,
    *,
    home: Path,
    os_name: str,
) -> tuple[str | None, str]:
    """Merge one spec against existing text; returns (rendered_or_None_if_unchanged_or_skipped, status)."""
    spec = _load_spec(spec_path)
    return _merge_loaded_spec(spec_path, spec, existing_text, home=home, os_name=os_name)


def _default_source(home: Path, env: Mapping[str, str]) -> Path:
    if from_env := env.get("CHEZMOI_SOURCE_DIR", "").strip():
        return Path(from_env).expanduser()
    return home / ".local/share/chezmoi"


def _sync_one_spec(
    spec_path: Path,
    *,
    resolved_home: Path,
    active_os: str,
    write: bool,
) -> SyncResult:
    spec = _load_spec(spec_path)
    target = _resolve_home_rel(spec["target"], resolved_home, spec_path)
    mode = int(spec.get("mode", "0600"), 8)
    if (required_os := spec.get("os")) is not None and required_os != active_os:
        return SyncResult(spec_path.name, target, "skipped", reason=f"{required_os} only")

    reject_symlink_path(target.parent, resolved_home, "config directory")
    info = lstat_regular(target, label="config file")
    existing = _read_regular_utf8(target, "config file") if info is not None else ""

    rendered, status = _merge_loaded_spec(spec_path, spec, existing, home=resolved_home, os_name=active_os)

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


def _apply_managed_block(text: str, *, name: str, body: str, position: str) -> str:
    """Rewrite a `# chezmoi: NAME` .. `# chezmoi: end NAME` block in place, preserve begin-only, or insert."""
    begin = f"# chezmoi: {name}"
    end = f"# chezmoi: end {name}"
    block = f"{begin}\n{body.removesuffix(chr(10))}\n{end}"
    span = re.compile(rf"(?ms)^{re.escape(begin)}\n.*?^{re.escape(end)}$")
    if span.search(text):
        return span.sub(lambda _: block, text)
    if re.search(rf"(?m)^{re.escape(begin)}$", text):
        return text
    if not text.strip():
        return f"{block}\n"
    if position == "top":
        return f"{block}\n\n{text}"
    return f"{text}\n{block}\n"


def _validate_shell_block(block: Any, spec_path: Path) -> None:
    if not isinstance(block, dict):
        raise DotError(f"{spec_path}: each block must be a mapping")
    if unknown := sorted(set(block) - _ALLOWED_BLOCK_KEYS):
        raise DotError(f"{spec_path}: unknown block keys: {', '.join(unknown)}")
    name, position, body = block.get("name"), block.get("position"), block.get("body")
    if not isinstance(name, str) or not name.strip() or "\n" in name or "\r" in name:
        raise DotError(f"{spec_path}: block name must be a single non-empty line")
    if not isinstance(position, str) or position not in _SUPPORTED_POSITIONS:
        raise DotError(f"{spec_path}: block position must be 'top' or 'bottom', got {position!r}")
    if not isinstance(body, str) or not body.strip():
        raise DotError(f"{spec_path}: block body must be a non-empty string")


def _validate_shell_entry(entry: Any, spec_path: Path) -> dict[str, Any]:
    if not isinstance(entry, dict):
        raise DotError(f"{spec_path}: each shell spec entry must be a mapping")
    if unknown := sorted(set(entry) - _ALLOWED_SHELL_KEYS):
        raise DotError(f"{spec_path}: unknown shell spec keys: {', '.join(unknown)}")
    if not isinstance(entry.get("target"), str):
        raise DotError(f"{spec_path}: shell target must be a string")
    os_name = entry.get("os")
    if os_name is not None and (not isinstance(os_name, str) or os_name not in _SUPPORTED_OS):
        raise DotError(f"{spec_path}: unsupported os filter {os_name!r}")
    mode_str = entry.get("mode")
    if mode_str is not None and (not isinstance(mode_str, str) or not _MODE_RE.fullmatch(mode_str)):
        raise DotError(f"{spec_path}: mode must be an octal string like '0644'")
    blocks = entry.get("blocks")
    if not isinstance(blocks, list) or not blocks:
        raise DotError(f"{spec_path}: blocks must be a non-empty list")
    for block in blocks:
        _validate_shell_block(block, spec_path)
    return entry


def _load_shell_specs(spec_path: Path) -> list[dict[str, Any]]:
    try:
        raw = yaml.safe_load(spec_path.read_text(encoding="utf-8"))
    except (OSError, yaml.YAMLError) as error:
        raise DotError(f"{spec_path}: invalid shell spec YAML: {error}") from error
    if not isinstance(raw, list):
        raise DotError(f"{spec_path}: shell spec must be a YAML list")
    return [_validate_shell_entry(entry, spec_path) for entry in raw]


def _read_regular_utf8(target: Path, label: str) -> str:
    try:
        return target.read_text(encoding="utf-8")
    except UnicodeDecodeError as error:
        raise DotError(f"{target} is not valid UTF-8") from error
    except OSError as error:
        raise DotError(f"failed to read {label} {target}: {error}") from error


def _sync_one_shell_entry(
    spec_path: Path,
    entry: Mapping[str, Any],
    *,
    resolved_home: Path,
    active_os: str,
    write: bool,
) -> SyncResult:
    raw_target = str(entry["target"])
    spec_id = f"{spec_path.name}:{raw_target}"
    target = _resolve_home_rel(raw_target, resolved_home, spec_path)
    if (required_os := entry.get("os")) is not None and required_os != active_os:
        return SyncResult(spec_id, target, "skipped", reason=f"{required_os} only")

    reject_symlink_path(target.parent, resolved_home, "shell config directory")
    info = lstat_regular(target, label="shell config file")
    existing = _read_regular_utf8(target, "shell config file") if info is not None else ""

    rendered = existing
    for block in entry["blocks"]:
        rendered = _apply_managed_block(rendered, name=block["name"], body=block["body"], position=block["position"])

    explicit_mode = int(entry["mode"], 8) if entry.get("mode") is not None else None
    target_mode = (
        explicit_mode if explicit_mode is not None else (stat.S_IMODE(info.st_mode) if info is not None else 0o644)
    )
    label = f"~/{target.relative_to(resolved_home)}" if target.is_relative_to(resolved_home) else str(target)

    if info is not None and rendered == existing:
        if explicit_mode is None or stat.S_IMODE(info.st_mode) == explicit_mode:
            return SyncResult(spec_id, target, "ok")
        mode_note = f"mode {stat.S_IMODE(info.st_mode):04o} -> {explicit_mode:04o}"
        if write:
            try:
                _chmod_regular(target, explicit_mode)
            except OSError as error:
                raise DotError(f"failed to chmod shell config file {target}: {error}") from error
        return SyncResult(spec_id, target, "changed", reason=mode_note, diff=f"# {label}: {mode_note}\n")

    diff_text = "".join(
        difflib.unified_diff(
            existing.splitlines(keepends=True),
            rendered.splitlines(keepends=True),
            fromfile=f"a/{label}",
            tofile=f"b/{label}",
        )
    )
    if write:
        target.parent.mkdir(parents=True, exist_ok=True)
        try:
            write_atomic_file(target, rendered.encode("utf-8"), mode=target_mode)
        except OSError as error:
            raise DotError(f"failed to write shell config file {target}: {error}") from error
    return SyncResult(spec_id, target, "changed", diff=diff_text)


def _sync_shell_specs(
    spec_path: Path,
    *,
    resolved_home: Path,
    active_os: str,
    write: bool,
) -> list[SyncResult]:
    return [
        _sync_one_shell_entry(spec_path, entry, resolved_home=resolved_home, active_os=active_os, write=write)
        for entry in _load_shell_specs(spec_path)
    ]


def _plan_symlink(
    spec_id: str,
    link: Path,
    expected: Path,
    *,
    display_link: str,
    exists_error: str,
    foreign_error: str,
) -> tuple[SyncResult, bool]:
    try:
        info = link.lstat()
    except FileNotFoundError:
        return (
            SyncResult(
                spec_id,
                link,
                "changed",
                reason=f"link -> {expected}",
                diff=f"+ symlink {display_link} -> {expected}\n",
            ),
            True,
        )
    if not stat.S_ISLNK(info.st_mode):
        raise DotError(exists_error)
    if link.readlink() != expected:
        raise DotError(foreign_error)
    return SyncResult(spec_id, link, "ok"), False


def _plan_retired_skill_removals(
    catalog: Path,
    skills_root: Path,
    active_names: set[str],
) -> tuple[list[SyncResult], list[Path]]:
    results: list[SyncResult] = []
    removals: list[Path] = []
    for entry in sorted(catalog.iterdir()):
        if entry.name in active_names:
            continue
        try:
            entry_info = entry.lstat()
        except FileNotFoundError:
            continue
        if not stat.S_ISLNK(entry_info.st_mode):
            continue
        link_target = entry.readlink()
        if link_target == skills_root / entry.name and not link_target.exists():
            results.append(
                SyncResult(
                    f"skills/{entry.name}",
                    entry,
                    "changed",
                    reason="removed retired link",
                    diff=f"- symlink ~/.agents/skills/{entry.name} -> {link_target}\n",
                )
            )
            removals.append(entry)
    return results, removals


def _sync_skill_links(
    resolved_source: Path,
    *,
    resolved_home: Path,
    write: bool,
) -> list[SyncResult]:
    skills_root = resolved_source / "skills"
    catalog = resolved_home / ".agents/skills"
    reject_symlink_path(catalog.parent, resolved_home, "skills catalog")
    try:
        catalog_info = catalog.lstat()
    except FileNotFoundError:
        catalog_info = None
    if catalog_info is not None and (stat.S_ISLNK(catalog_info.st_mode) or not stat.S_ISDIR(catalog_info.st_mode)):
        raise DotError("global skills catalog must be a real directory; resolve its owner before applying")

    results: list[SyncResult] = []
    pending: list[tuple[Path, Path, bool]] = []
    pending_removals: list[Path] = []

    skill_names = sorted(
        entry.name for entry in skills_root.iterdir() if entry.is_dir() and (entry / "SKILL.md").is_file()
    )
    for name in skill_names:
        expected = skills_root / name
        link = catalog / name
        res, create = _plan_symlink(
            f"skills/{name}",
            link,
            expected,
            display_link=f"~/.agents/skills/{name}",
            exists_error=f"skill {name} already exists; relocate the conflicting package before applying",
            foreign_error=f"skill {name} belongs to another source; resolve the name collision before applying",
        )
        results.append(res)
        if create:
            pending.append((link, expected, False))

    if catalog_info is not None:
        retired_results, pending_removals = _plan_retired_skill_removals(catalog, skills_root, set(skill_names))
        results.extend(retired_results)

    host_link = resolved_home / _HOST_SKILL_LINK
    reject_symlink_path(host_link.parent, resolved_home, "host skills directory")
    host_res, create_host = _plan_symlink(
        "skills/.gemini",
        host_link,
        _HOST_SKILL_TARGET,
        display_link=f"~/{_HOST_SKILL_LINK}",
        exists_error=f"~/{_HOST_SKILL_LINK} already exists; move its skills into ~/.agents/skills before applying",
        foreign_error=f"~/{_HOST_SKILL_LINK} belongs to another source; resolve the collision before applying",
    )
    results.append(host_res)
    if create_host:
        pending.append((host_link, _HOST_SKILL_TARGET, True))

    if write:
        for link, target_path, private_parents in pending:
            if private_parents:
                _ensure_private_parents(link.parent, resolved_home)
            else:
                link.parent.mkdir(parents=True, exist_ok=True)
            link.symlink_to(target_path, target_is_directory=True)
        for retired in pending_removals:
            retired.unlink()
    return results


def sync_configs(
    source: Path,
    *,
    home: Path | None = None,
    os_name: str | None = None,
    write: bool = True,
) -> list[SyncResult]:
    """Evaluate or apply every config spec, shell block spec, and skill symlink under ``source``."""
    resolved_home = (home or Path.home()).resolve()
    resolved_source = source.resolve()
    active_os = _current_os() if os_name is None else os_name
    config_dir = resolved_source / "configs"
    if not config_dir.is_dir():
        raise DotError(f"config specs directory not found: {config_dir}")
    results = [
        _sync_one_spec(
            spec_path,
            resolved_home=resolved_home,
            active_os=active_os,
            write=write,
        )
        for spec_path in sorted(config_dir.glob("*.json"))
    ]
    shell_spec = config_dir / "shell.yaml"
    if shell_spec.is_file():
        results.extend(_sync_shell_specs(shell_spec, resolved_home=resolved_home, active_os=active_os, write=write))
    if (resolved_source / "skills").is_dir():
        results.extend(_sync_skill_links(resolved_source, resolved_home=resolved_home, write=write))
    is_isolated_test = resolved_home != Path.home().resolve()
    is_default_source = resolved_source == _default_source(resolved_home, os.environ).resolve()
    if (resolved_source / "dot_agents").is_dir() and (is_isolated_test or is_default_source):
        results.extend(sync_workstation_hooks(resolved_source, home=resolved_home, os_name=active_os, write=write))
    return results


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


def _sync(state: State, args: argparse.Namespace) -> None:
    if args.diff and (args.as_json or args.quiet):
        raise UsageError("--diff cannot be combined with --json or --quiet")
    home = Path.home().resolve()
    source = _resolve_sync_source(args.source, home)
    write = not (args.diff or args.check)
    results = sync_configs(source, home=home, write=write)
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
