"""Refresh and check the portable workstation mise lock using native mise commands."""

from __future__ import annotations

import argparse
import json
import os
import shutil
import sys
import tempfile
import tomllib
from collections.abc import Mapping, Sequence
from pathlib import Path

from dot_tasks import ROOT
from fmind_dot.errors import DotError
from fmind_dot.private_files import write_atomic_file
from fmind_dot.process import Runner, sigterm_as_keyboard_interrupt

_LOCKS_DIR = "exact_locks"
_ALLOWED_AMBIENT_MISE_VARS = frozenset(
    {
        "MISE_CACHE_DIR",
        "MISE_DATA_DIR",
        "MISE_DEBUG",
        "MISE_GITHUB_TOKEN",
        "MISE_JOBS",
        "MISE_LOG_LEVEL",
        "MISE_VERBOSE",
    }
)


def _mise_env(cfg: Path, ws: Path) -> dict[str, str]:
    base = {k: v for k, v in os.environ.items() if not k.startswith("MISE_") or k in _ALLOWED_AMBIENT_MISE_VARS}
    return base | {
        "MISE_CONFIG_DIR": str(cfg),
        "MISE_GLOBAL_CONFIG_FILE": str(cfg / "config.toml"),
        "MISE_STATE_DIR": str(ws / "state-mise"),
        "MISE_SYSTEM_CONFIG_DIR": str(ws / "system-mise"),
        "MISE_SYSTEM_CONFIG_FILE": str(ws / "system-mise/config.toml"),
        "MISE_TRUSTED_CONFIG_PATHS": str(ws),
        "MISE_LOCKED": "0",
    }


def _stage_source(source: Path, cfg: Path) -> None:
    cfg.mkdir(parents=True, exist_ok=True)
    for name in ("config.toml", "mise.lock"):
        src = source / name
        if src.is_file():
            shutil.copy2(src, cfg / name)
    locks_src = source / _LOCKS_DIR
    if locks_src.is_dir() and not locks_src.is_symlink():
        shutil.copytree(locks_src, cfg / "locks", symlinks=False)


def _parse_sidecars(raw_json: str, cfg: Path) -> list[Path]:
    """Extract relative sidecar directories under locks/ from `mise lock --sidecars --json`."""
    payload = json.loads(raw_json)
    if not isinstance(payload, list):
        raise ValueError("unexpected `mise lock --sidecars --json` output")  # noqa: TRY004
    cfg_resolved = cfg.resolve()
    sidecars: list[Path] = []
    for item in payload:
        entries = item.get("sidecars", []) if isinstance(item, dict) else None
        if not isinstance(entries, list):
            raise ValueError("invalid sidecars list in `mise lock --sidecars --json`")  # noqa: TRY004
        for entry in entries:
            raw_path = entry.get("path") if isinstance(entry, dict) else None
            if not isinstance(raw_path, str) or not raw_path:
                raise ValueError("sidecar entry missing path")
            path = Path(raw_path)
            resolved = (path if path.is_absolute() else cfg_resolved / path).resolve()
            if not resolved.is_relative_to(cfg_resolved):
                raise ValueError(f"sidecar path escapes mise config directory: {raw_path}")
            rel = resolved.relative_to(cfg_resolved)
            if rel.parts[:1] != ("locks",) or len(rel.parts) < 2:
                raise ValueError(f"sidecar path must stay under locks/: {rel}")
            sidecars.append(rel)
    return sorted(set(sidecars))


def _sync_bundle_back(cfg: Path, source: Path, sidecars: Sequence[Path]) -> None:
    """Atomically copy referenced sidecars, then mise.lock, then prune unreferenced exact_locks/ dirs."""
    dest_locks = source / _LOCKS_DIR
    incoming_files: dict[Path, bytes] = {}
    for rel in sidecars:
        src_dir = cfg / rel
        if not src_dir.is_dir() or src_dir.is_symlink():
            raise ValueError(f"missing sidecar directory: {rel}")
        sub_rel = Path(*rel.parts[1:])
        for entry in sorted(src_dir.iterdir()):
            if entry.is_symlink() or not entry.is_file():
                continue
            incoming_files[sub_rel / entry.name] = entry.read_bytes()
    for rel_file, content in sorted(incoming_files.items()):
        target = dest_locks / rel_file
        target.parent.mkdir(parents=True, exist_ok=True)
        write_atomic_file(target, content, mode=0o644)
    write_atomic_file(source / "mise.lock", (cfg / "mise.lock").read_bytes(), mode=0o644)
    if dest_locks.is_dir() and not dest_locks.is_symlink():
        for existing in sorted(dest_locks.rglob("*"), reverse=True):
            if existing.is_symlink() or existing.is_file():
                if existing.relative_to(dest_locks) not in incoming_files:
                    existing.unlink()
            elif existing.is_dir() and not any(existing.iterdir()):
                existing.rmdir()


def _dir_sidecars(locks_dir: Path) -> set[Path]:
    if not locks_dir.is_dir() or locks_dir.is_symlink():
        return set()
    return {
        path.relative_to(locks_dir)
        for path in sorted(locks_dir.rglob("*"))
        if path.is_dir() and not path.is_symlink() and any(e.is_file() or e.is_symlink() for e in path.iterdir())
    }


def _pypi_pin_findings(declared: Mapping[str, object], locked_tools: Mapping[str, object]) -> list[str]:
    py = declared.get("python")
    if not isinstance(py, str):
        return []
    findings: list[str] = []
    for name, settings in declared.items():
        if not name.startswith("pypi:"):
            continue
        if not isinstance(settings, dict) or settings.get("python") != py:
            findings.append(f"{name}: missing python = {py!r}")
            continue
        entries = locked_tools.get(name, [])
        if isinstance(entries, list) and any(
            not isinstance(opts := e.get("options"), dict) or opts.get("python") != py
            for e in entries
            if isinstance(e, dict)
        ):
            findings.append(f"{name}: lock options missing python = {py!r}")
    return findings


def _orphan_sidecar_findings(locks_dir: Path, locked_tools: Mapping[str, object]) -> list[str]:
    if not locks_dir.is_dir():
        return []
    referenced: set[Path] = set()
    for entries in locked_tools.values():
        if not isinstance(entries, list):
            continue
        for entry in entries:
            if not isinstance(entry, dict):
                continue
            for key in ("uv", "aube"):
                if isinstance(ref := entry.get(key), dict) and isinstance(p := ref.get("path"), str):
                    parts = Path(p).parts
                    if parts[:1] == ("locks",) and len(parts) > 1:
                        referenced.add(Path(*parts[1:]))
    if orphans := sorted(_dir_sidecars(locks_dir) - referenced):
        return ["Orphan mise lock graph directories: " + ", ".join(f"{_LOCKS_DIR}/{p.as_posix()}" for p in orphans)]
    return []


def validate(configuration: Path, config_name: str = "config.toml", *, check_orphan_graphs: bool = True) -> None:
    """Enforce repo-specific lock invariants (pypi python pin, zero orphan tools or sidecar dirs)."""
    config = tomllib.loads((configuration / config_name).read_text(encoding="utf-8"))
    lock = tomllib.loads((configuration / "mise.lock").read_text(encoding="utf-8"))
    declared, locked_tools = config.get("tools", {}), lock.get("tools", {})
    findings = _pypi_pin_findings(declared, locked_tools)
    findings.extend(
        f"{name}: orphan tool in mise.lock (not declared in {config_name})"
        for name in sorted(set(locked_tools) - set(declared))
    )
    if check_orphan_graphs:
        findings.extend(_orphan_sidecar_findings(configuration / _LOCKS_DIR, locked_tools))
    if findings:
        raise ValueError("Incomplete mise lock: " + "; ".join(findings))


def undeclared(root: Path, tools: Sequence[str]) -> str:
    """Describe requested tools missing from the managed configuration."""
    declared = tomllib.loads((root / "dot_config/mise/config.toml").read_text(encoding="utf-8"))["tools"]
    if not (unknown := [t for t in tools if t not in declared]):
        return ""
    return f"undeclared tools {', '.join(unknown)}: pass [tools] keys from dot_config/mise/config.toml without @VERSION"


def run_lock(cmd: Sequence[str], *, cwd: Path, env: Mapping[str, str], timeout: float = 1800.0) -> str:
    """Run one mise lock command through Runner and return stdout."""
    result = Runner().run(cmd, cwd=cwd, env=env, timeout=timeout, check=True)
    return result.stdout


def check_global(root: Path) -> None:
    """Stage dot_config/mise with exact_locks/ mapped to locks/ and run `mise lock --global --check`."""
    source = root / "dot_config/mise"
    validate(source, "config.toml")
    with tempfile.TemporaryDirectory(prefix="dot-mise-check-") as temporary:
        ws = Path(temporary).resolve()
        cfg = ws / ".config/mise"
        _stage_source(source, cfg)
        run_lock(["mise", "lock", "--global", "--check"], cwd=cfg, env=_mise_env(cfg, ws), timeout=120)


def refresh(root: Path, *, bump: bool = False, tools: Sequence[str] = ()) -> None:
    """Resolve the managed configuration in isolation and publish its complete bundle."""
    if bump and tools:
        raise ValueError("Choose either bump (every tool) or tools (only the named ones)")
    if problem := undeclared(root, tools):
        raise ValueError(problem)
    source = root / "dot_config/mise"
    # Keep native graph resolution off RAM-backed /tmp on constrained Linux hosts.
    with tempfile.TemporaryDirectory(prefix="dot-mise-refresh-", dir="/var/tmp") as temporary:
        ws = Path(temporary).resolve()
        cfg = ws / ".config/mise"
        _stage_source(source, cfg)
        env = _mise_env(cfg, ws)
        cmd = ["mise", "lock", "--global", "--yes", *(["--bump"] if bump or tools else []), *tools]
        run_lock(cmd, cwd=cfg, env=env, timeout=1800)
        run_lock(["mise", "lock", "--global", "--check"], cwd=cfg, env=env, timeout=120)
        sidecars_json = run_lock(["mise", "lock", "--global", "--sidecars", "--json"], cwd=cfg, env=env, timeout=120)
        sidecars = _parse_sidecars(sidecars_json, cfg)
        validate(cfg, check_orphan_graphs=False)
        _sync_bundle_back(cfg, source, sidecars)


def main() -> int:
    """Refresh, upgrade, or check the source-owned workstation tool baseline."""
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False, suggest_on_error=True)
    sel = parser.add_mutually_exclusive_group()
    sel.add_argument("--bump", action="store_true", help="resolve latest versions instead of retaining locked versions")
    sel.add_argument("--tool", action="extend", nargs="+", default=[], metavar="TOOL", help="resolve only named tools")
    sel.add_argument("--check", action="store_true", help="check staged lock and exact_locks/ offline")
    args = parser.parse_args()
    with sigterm_as_keyboard_interrupt():
        try:
            if args.check:
                check_global(ROOT)
            else:
                if problem := undeclared(ROOT, args.tool):
                    parser.error(problem)
                refresh(ROOT, bump=args.bump, tools=args.tool)
        except KeyboardInterrupt:
            return 130
        except (OSError, ValueError, KeyError, TypeError, IndexError, DotError) as error:
            sys.stderr.write(f"Cannot refresh mise lockfiles: {error}\n")
            return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
