"""Pre-accept coding-harness folder trust for repositories the owner works in."""

import argparse
import hashlib
import json
import re
import stat
from collections.abc import Sequence
from pathlib import Path
from typing import Any
from urllib.parse import unquote, urlparse, urlsplit

from fmind_dot.config import expand_path
from fmind_dot.errors import DotError, NotGitWorkTreeError, UsageError
from fmind_dot.private_files import lstat_regular, reject_symlink_path, write_atomic_file
from fmind_dot.process import run_parallel
from fmind_dot.reporting import style, use_color
from fmind_dot.repository import find_git_repositories
from fmind_dot.state import State
from fmind_dot.sync import parse_json_object

_COPILOT_COMMENT = re.compile(r"^\s*//")
_GITHUB_REPO_PATH = re.compile(r"^(?P<owner>[A-Za-z0-9-]+)/[^/]+/?$")
_GITHUB_SCP_ORIGIN = re.compile(r"^[^@/:]+@github\.com:(?P<path>.+)$", re.IGNORECASE)
_ORIGIN_TIMEOUT_SECONDS = 10
_ORIGIN_CONCURRENCY = 8
_AGY_SETTINGS_REL = Path(".gemini/antigravity-cli/settings.json")
_COPILOT_CONFIG_REL = Path(".copilot/config.json")
_PI_TRUST_REL = Path(".pi/agent/trust.json")


def _read_text(path: Path) -> str:
    lstat_regular(path, label="trust file")
    try:
        return path.read_text(encoding="utf-8")
    except FileNotFoundError:
        return ""
    except UnicodeDecodeError as error:
        raise DotError(f"{path} is not valid UTF-8") from error
    except OSError as error:
        raise DotError(f"failed to read trust file {path}: {error}") from error


def _write_text(path: Path, text: str, *, home: Path | None = None, mode: int | None = None) -> None:
    reject_symlink_path(path.parent, home, "trust directory")
    info = lstat_regular(path, label="trust file")
    file_mode = mode if mode is not None else (stat.S_IMODE(info.st_mode) if info else 0o600)
    try:
        write_atomic_file(path, text.encode("utf-8"), mode=file_mode)
    except OSError as error:
        raise DotError(f"failed to write trust file {path}: {error}") from error


def _load_json(path: Path, text: str) -> dict[str, Any]:
    try:
        value = json.loads(text) if text.strip() else {}
    except (ValueError, RecursionError) as error:
        raise DotError(f"{path} is not valid JSON; repair it before trusting folders") from error
    if not isinstance(value, dict):
        raise DotError(f"{path} must contain a JSON object")
    return value


def _dump_json(data: dict[str, Any]) -> str:
    return json.dumps(data, indent=2, ensure_ascii=False) + "\n"


def _update_trusted_list(
    path: Path,
    key: str,
    folders: list[str],
    *,
    home: Path | None = None,
    allow_comments: bool = False,
) -> list[str]:
    raw = _read_text(path)
    header = ""
    if allow_comments:
        lines = raw.splitlines(keepends=True)
        header_lines: list[str] = []
        for line in lines:
            if _COPILOT_COMMENT.match(line):
                header_lines.append(line if line.endswith("\n") else f"{line}\n")
            elif line.strip():
                break
        header = "".join(header_lines)
    data = parse_json_object(raw, path, fmt="jsonc" if allow_comments else "json")
    if not isinstance(trusted := data.setdefault(key, []), list):
        raise DotError(f"{path}: {key} must be a JSON array")
    changed = [f for f in folders if f not in trusted]
    if changed:
        trusted.extend(changed)
        _write_text(path, header + _dump_json(data), home=home)
    return changed


def _update_pi_trust(path: Path, folders: list[str], *, home: Path | None = None) -> list[str]:
    data = _load_json(path, _read_text(path))
    if not all(isinstance(v, bool) for v in data.values()):
        raise DotError(f"{path}: trust entries must map paths to booleans")
    changed = [f for f in folders if data.get(f) is not True]
    if changed:
        for folder in changed:
            data[folder] = True
        _write_text(path, _dump_json(dict(sorted(data.items()))), home=home, mode=0o600)
    return changed


def _harness_installed(rel_path: Path, home: Path | None = None) -> bool:
    resolved_home = (home or Path.home()).resolve()
    state_dir = (resolved_home / rel_path).parent
    reject_symlink_path(state_dir, resolved_home, "harness directory")
    return state_dir.is_dir()


def agy_installed(home: Path | None = None) -> bool:
    """Return True when the local Antigravity configuration directory exists."""
    return _harness_installed(_AGY_SETTINGS_REL, home)


def copilot_installed(home: Path | None = None) -> bool:
    """Return True when the local Copilot configuration directory exists."""
    return _harness_installed(_COPILOT_CONFIG_REL, home)


def pi_installed(home: Path | None = None) -> bool:
    """Return True when the local Pi configuration directory exists."""
    return _harness_installed(_PI_TRUST_REL, home)


def _trust_by_harness(folders: list[Path], *, home: Path) -> dict[str, set[Path]]:
    selected = {str(f): f for f in folders}
    ordered = list(selected)
    by_harness: dict[str, set[Path]] = {}
    if agy_installed(home):
        changed = _update_trusted_list(home / _AGY_SETTINGS_REL, "trustedWorkspaces", ordered, home=home)
        by_harness["agy"] = {selected[folder] for folder in changed}
    if copilot_installed(home):
        changed = _update_trusted_list(
            home / _COPILOT_CONFIG_REL, "trustedFolders", ordered, home=home, allow_comments=True
        )
        by_harness["copilot"] = {selected[folder] for folder in changed}
    if pi_installed(home):
        changed = _update_pi_trust(home / _PI_TRUST_REL, ordered, home=home)
        by_harness["pi"] = {selected[folder] for folder in changed}
    return by_harness


def _agy_project_folders(path: Path, text: str) -> set[str]:
    entries = _load_json(path, text).get("projectResources", {})
    resources = entries.get("resources", []) if isinstance(entries, dict) else None
    if not isinstance(resources, list) or not all(isinstance(e, dict) for e in resources):
        raise DotError(f"{path}: projectResources.resources must be a JSON array of objects")
    folders: set[str] = set()
    for entry in resources:
        git_folder = entry.get("gitFolder")
        uri = entry.get("folderUri") or (git_folder.get("folderUri") if isinstance(git_folder, dict) else None)
        if isinstance(uri, str) and uri.startswith("file://"):
            raw_path = unquote(urlparse(uri).path)
            if raw_path:
                try:
                    folders.add(str(Path(raw_path).resolve()))
                except OSError:
                    folders.add(raw_path.rstrip("/") or "/")
    return folders


def register_agy_projects(folders: list[Path], include: Sequence[str], *, home: Path | None = None) -> list[Path]:
    """Add matching trusted repositories to agy's Remote Control project picker."""
    resolved_home = (home or Path.home()).resolve()
    registry = resolved_home / ".gemini/config/projects"
    reject_symlink_path(registry, resolved_home, "project registry")
    if not registry.is_dir():
        return []
    listed = set().union(*(_agy_project_folders(p, _read_text(p)) for p in sorted(registry.glob("*.json"))))
    patterns = [expand_path(p, home=resolved_home).resolve() for p in include]
    chezmoi = (resolved_home / ".local/share/chezmoi").resolve()
    added: list[Path] = []
    for folder in folders:
        if not (folder / ".git").exists() or str(folder) in listed or not any(folder.full_match(p) for p in patterns):
            continue
        name = (
            "fmind/dot"
            if folder == chezmoi
            else (str(folder.relative_to(resolved_home)) if folder.is_relative_to(resolved_home) else str(folder))
        )
        slug = re.sub(r"[^a-z0-9-.:]+", "-", name.casefold()).strip("-.:")
        digest = hashlib.sha256(str(folder).encode("utf-8")).hexdigest()
        project_id = f"local-{slug or digest[:24]}"
        target = registry / f"{project_id}.json"
        if lstat_regular(target, label="trust file") is not None:
            project_id = f"local-{slug}-{digest[:8]}" if slug else f"local-{digest[:24]}"
            target = registry / f"{project_id}.json"
            if lstat_regular(target, label="trust file") is not None:
                continue
        payload = {
            "id": project_id,
            "name": name,
            "projectResources": {"resources": [{"folderUri": folder.as_uri()}]},
        }
        _write_text(target, _dump_json(payload), home=resolved_home)
        listed.add(str(folder))
        added.append(folder)
    return added


def github_owner(origin: str) -> str | None:
    """Extract the GitHub repository owner from a validated HTTPS, SSH, or SCP remote URL."""
    cleaned = origin.strip()
    if (
        not cleaned
        or any(ch in cleaned for ch in "?#\\")
        or any(ch.isspace() or ord(ch) < 32 or ord(ch) == 127 for ch in cleaned)
    ):
        return None
    if "://" in cleaned:
        try:
            parsed = urlsplit(cleaned)
            _ = parsed.port
        except ValueError:
            return None
        if parsed.scheme not in {"https", "ssh"} or (parsed.hostname or "").lower() != "github.com":
            return None
        if parsed.netloc.count("@") > 1 or parsed.username == "" or parsed.password is not None:
            return None
        default_port = 443 if parsed.scheme == "https" else 22
        host_port = parsed.netloc.rsplit("@", 1)[-1].lower()
        if host_port not in {"github.com", f"github.com:{default_port}"}:
            return None
        if not parsed.path.startswith("/"):
            return None
        repo_path = parsed.path[1:]
    else:
        scp = _GITHUB_SCP_ORIGIN.fullmatch(cleaned)
        if scp is None:
            return None
        repo_path = scp.group("path")
    match = _GITHUB_REPO_PATH.fullmatch(repo_path)
    return match.group("owner") if match else None


def _allowed_origin(state: State, repository: Path) -> bool:
    try:
        res = state.runner.run(
            ["git", "remote", "get-url", "origin"], cwd=repository, timeout=_ORIGIN_TIMEOUT_SECONDS, check=False
        )
    except DotError, OSError:
        return False
    owner = github_owner(res.stdout.strip()) if res.returncode == 0 and res.stdout.strip() else None
    return owner is not None and owner.casefold() in {n.casefold() for n in state.config.trust.github_owners}


def _target_folders(state: State, target: str, forbidden: set[Path]) -> tuple[list[Path], list[Path]]:
    if target != "all":
        if not (path := expand_path(target).resolve()).is_dir():
            raise DotError(f"{path} is not a directory")
        if path in forbidden:
            raise DotError(f"refusing to trust {path}: it contains the home directory")
        try:
            return find_git_repositories(state, [path]), []
        except NotGitWorkTreeError:
            return [path], []
    candidates = find_git_repositories(state)
    allowed = run_parallel(state.runner, lambda repo: _allowed_origin(state, repo), candidates, _ORIGIN_CONCURRENCY)
    trusted: list[Path] = []
    skipped: list[Path] = []
    for repo, ok in zip(candidates, allowed, strict=True):
        (trusted.append if ok else skipped.append)(repo)
    return sorted(trusted), skipped


def _resolved_abs_set(items: object) -> set[Path]:
    if not isinstance(items, list):
        return set()
    resolved: set[Path] = set()
    for item in items:
        if isinstance(item, str) and Path(item).is_absolute():
            try:
                resolved.add(Path(item).resolve())
            except OSError:
                continue
    return resolved


def _check_trusted_list(path: Path, key: str, folders: list[Path], *, allow_comments: bool = False) -> set[Path]:
    raw = _read_text(path)
    if not raw.strip():
        return set()
    data = parse_json_object(raw, path, fmt="jsonc" if allow_comments else "json")
    raw_items = data.get(key)
    if raw_items is None:
        return set()
    if not isinstance(raw_items, list):
        raise DotError(f"{path}: {key} must be a JSON array")
    trusted = _resolved_abs_set(raw_items)
    return {folder for folder in folders if folder in trusted}


def _check_pi_trust(path: Path, folders: list[Path]) -> set[Path]:
    raw = _read_text(path)
    if not raw.strip():
        return set()
    data = _load_json(path, raw)
    if not all(isinstance(v, bool) for v in data.values()):
        raise DotError(f"{path}: trust entries must map paths to booleans")
    trusted: set[Path] = set()
    for key, value in data.items():
        if value is True and isinstance(key, str) and Path(key).is_absolute():
            try:
                trusted.add(Path(key).resolve())
            except OSError:
                continue
    return {folder for folder in folders if folder in trusted}


def _read_trusted_by_harness(
    folders: list[Path], *, home: Path, has_agy: bool, has_copilot: bool, has_pi: bool
) -> dict[str, set[Path]]:
    by_harness: dict[str, set[Path]] = {}
    if has_agy:
        by_harness["agy"] = _check_trusted_list(home / _AGY_SETTINGS_REL, "trustedWorkspaces", folders)
    if has_copilot:
        by_harness["copilot"] = _check_trusted_list(
            home / _COPILOT_CONFIG_REL, "trustedFolders", folders, allow_comments=True
        )
    if has_pi:
        by_harness["pi"] = _check_pi_trust(home / _PI_TRUST_REL, folders)
    return by_harness


def _report_trust_check(
    state: State,
    folders: list[Path],
    *,
    home: Path,
    has_agy: bool,
    has_copilot: bool,
    has_pi: bool,
    color: bool,
) -> None:
    trusted_map = _read_trusted_by_harness(folders, home=home, has_agy=has_agy, has_copilot=has_copilot, has_pi=has_pi)
    all_ok = True
    lines = []
    for folder in folders:
        missing = [name for name, trusted in trusted_map.items() if folder not in trusted]
        if missing:
            all_ok = False
            lines.append(
                f"{style('-', 'warn', enabled=color)} {style(str(folder), 'bold', enabled=color)}: "
                f"not trusted in {', '.join(missing)}\n"
            )
        else:
            lines.append(
                f"{style('✓', 'pass', enabled=color)} {style(str(folder), 'bold', enabled=color)}: "
                f"trusted in {', '.join(trusted_map)}\n"
            )
    state.stdout.writelines(lines)
    if not all_ok:
        raise SystemExit(1)


def run_trust(state: State, targets: Sequence[str] = (".",), *, check_only: bool = False) -> None:
    """Register or verify folder trust and Antigravity projects across installed agent harnesses."""
    if check_only and "all" in targets:
        raise UsageError("cannot combine --check with 'all'")
    home = Path.home().resolve()
    forbidden = {home, *home.parents}
    selected: set[Path] = set()
    excluded: set[Path] = set()
    for target in targets:
        found, skipped_here = _target_folders(state, target, forbidden)
        selected.update(found)
        excluded.update(skipped_here)
    folders, skipped = sorted(selected), sorted(excluded - selected)
    for root in folders:
        if root in forbidden:
            raise DotError(f"refusing to trust {root}: it contains the home directory")
    color = use_color(state.stdout, no_color=state.no_color)
    has_agy = agy_installed(home)
    has_copilot = copilot_installed(home)
    has_pi = pi_installed(home)
    if not has_agy and not has_copilot and not has_pi:
        state.stdout.write(style("○ No agent harness state found; nothing to trust yet.", "dim", enabled=color) + "\n")
        if check_only:
            raise SystemExit(1)
        return
    if check_only:
        _report_trust_check(
            state, folders, home=home, has_agy=has_agy, has_copilot=has_copilot, has_pi=has_pi, color=color
        )
        return
    by_harness = _trust_by_harness(folders, home=home)
    projects = register_agy_projects(folders, state.config.trust.agy_projects, home=home) if has_agy else []
    lines = []
    for folder in folders:
        harnesses = [name for name, added in by_harness.items() if folder in added]
        if harnesses:
            lines.append(
                f"{style('+', 'pass', enabled=color)} {style(str(folder), 'bold', enabled=color)}: "
                f"trusted in {', '.join(harnesses)}\n"
            )
        else:
            lines.append(
                f"{style('✓', 'dim', enabled=color)} {style(str(folder), 'bold', enabled=color)}: "
                f"{style('already trusted', 'dim', enabled=color)}\n"
            )
    lines.extend(
        f"{style('+', 'pass', enabled=color)} {style(str(f), 'bold', enabled=color)}: added to agy Remote Control projects\n"
        for f in projects
    )
    lines.extend(
        f"{style('-', 'warn', enabled=color)} {f}: "
        f"{style('skipped (origin is not a github.com repository of trust.github_owners)', 'dim', enabled=color)}\n"
        for f in skipped
    )
    state.stdout.writelines(lines)


def _trust(state: State, args: argparse.Namespace) -> None:
    run_trust(state, args.targets or ["."], check_only=bool(args.check))
