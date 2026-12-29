#!/usr/bin/env python3
# MISE description="Refresh or bump the source-owned workstation mise lockfile in isolation"
# MISE hide=true
"""Refresh or bump dot_config/mise/mise.lock and exact_locks/ in an isolated temp workspace."""

from __future__ import annotations

import argparse
import json
import os
import shutil
import subprocess
import sys
import tempfile
import tomllib
from pathlib import Path

LOCKS_DIR = "exact_locks"
ALLOWED_AMBIENT_MISE_VARS = frozenset(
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
    env = {k: v for k, v in os.environ.items() if not k.startswith("MISE_") or k in ALLOWED_AMBIENT_MISE_VARS}
    env.update(
        {
            "MISE_CONFIG_DIR": str(cfg),
            "MISE_GLOBAL_CONFIG_FILE": str(cfg / "config.toml"),
            "MISE_STATE_DIR": str(ws / "state-mise"),
            "MISE_SYSTEM_CONFIG_DIR": str(ws / "system-mise"),
            "MISE_SYSTEM_CONFIG_FILE": str(ws / "system-mise" / "config.toml"),
            "MISE_TRUSTED_CONFIG_PATHS": str(ws),
            "MISE_LOCKED": "0",
        }
    )
    return env


def _resolve_tool(name: str) -> str:
    found = shutil.which(name)
    if not found:
        raise RuntimeError(f"{name} not found on PATH")
    return found


def _run_mise(args: list[str], cwd: Path, env: dict[str, str]) -> str:
    res = subprocess.run(
        [_resolve_tool("mise"), *args],
        cwd=cwd,
        env=env,
        capture_output=True,
        text=True,
        timeout=1800,
        check=False,
    )
    if res.returncode != 0:
        detail = (res.stderr or res.stdout).strip()
        raise RuntimeError(f"mise {' '.join(args)} failed ({res.returncode}):\n{detail}")
    return res.stdout


def _stage_source(source: Path, cfg: Path) -> None:
    cfg.mkdir(parents=True, exist_ok=True)
    for name in ("config.toml", "mise.lock"):
        src = source / name
        if src.is_file():
            shutil.copy2(src, cfg / name)
    locks_src = source / LOCKS_DIR
    if locks_src.is_dir() and not locks_src.is_symlink():
        shutil.copytree(locks_src, cfg / "locks", symlinks=False)


def _parse_sidecars(raw_json: str, cfg: Path) -> list[str]:
    cfg_real = cfg.resolve()
    payload = json.loads(raw_json)
    if not isinstance(payload, list):
        raise TypeError("unexpected mise lock --sidecars --json output")
    seen: set[str] = set()
    for item in payload:
        if not isinstance(item, dict):
            continue
        for entry in item.get("sidecars", []):
            raw_path = entry.get("path", "") if isinstance(entry, dict) else ""
            if not raw_path:
                raise ValueError("sidecar entry missing path")
            cand = Path(raw_path)
            resolved = (cand if cand.is_absolute() else cfg_real / cand).resolve()
            rel = resolved.relative_to(cfg_real).as_posix()
            parts = rel.split("/")
            if len(parts) < 2 or parts[0] != "locks":
                raise ValueError(f"sidecar path escapes locks/: {rel}")
            seen.add(rel)
    return sorted(seen)


def _validate_no_orphans(cfg: Path) -> None:
    cfg_doc = tomllib.loads((cfg / "config.toml").read_text(encoding="utf-8"))
    lock_doc = tomllib.loads((cfg / "mise.lock").read_text(encoding="utf-8"))
    declared = set(cfg_doc.get("tools", {}).keys())
    locked = set(lock_doc.get("tools", {}).keys())
    orphans = sorted(locked - declared)
    if orphans:
        raise ValueError("orphan tools in mise.lock: " + ", ".join(orphans))


def _atomic_write_bytes(path: Path, data: bytes) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    fd, tmp_name = tempfile.mkstemp(dir=path.parent, prefix=f".{path.name}.")
    tmp_path = Path(tmp_name)
    try:
        with os.fdopen(fd, "wb") as fh:
            fh.write(data)
        tmp_path.chmod(0o644)
        tmp_path.replace(path)
    except Exception:
        tmp_path.unlink(missing_ok=True)
        raise


def _collect_incoming_sidecars(cfg: Path, sidecars: list[str]) -> dict[str, bytes]:
    incoming: dict[str, bytes] = {}
    for rel in sidecars:
        sidecar_dir = cfg / rel
        if sidecar_dir.is_symlink() or not sidecar_dir.is_dir():
            raise ValueError(f"missing sidecar directory: {rel}")
        sub_rel = rel.removeprefix("locks/")
        for item in sorted(sidecar_dir.rglob("*")):
            if item.is_symlink() or item.is_dir():
                continue
            inner = item.relative_to(sidecar_dir).as_posix()
            incoming[f"{sub_rel}/{inner}"] = item.read_bytes()
    return incoming


def _prune_stale_locks(dest_locks: Path, incoming: dict[str, bytes]) -> None:
    if not dest_locks.is_dir() or dest_locks.is_symlink():
        return
    for existing in sorted(dest_locks.rglob("*"), reverse=True):
        rel_key = existing.relative_to(dest_locks).as_posix()
        if existing.is_file() or existing.is_symlink():
            if rel_key not in incoming:
                existing.unlink()
        elif existing.is_dir() and not any(existing.iterdir()):
            existing.rmdir()


def _sync_bundle_back(cfg: Path, source: Path, sidecars: list[str]) -> None:
    incoming = _collect_incoming_sidecars(cfg, sidecars)
    dest_locks = source / LOCKS_DIR
    for key, data in sorted(incoming.items()):
        _atomic_write_bytes(dest_locks / key, data)
    _atomic_write_bytes(source / "mise.lock", (cfg / "mise.lock").read_bytes())
    _prune_stale_locks(dest_locks, incoming)


def main(argv: list[str] | None = None) -> int:
    """Resolve dot_config/mise in isolation and sync mise.lock and exact_locks/ back."""
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--bump", action="store_true", help="Re-resolve latest tool versions")
    parser.add_argument("tools", nargs="*", help="Optional tool keys to bump individually")
    args = parser.parse_args(argv)
    if args.bump and args.tools:
        sys.stderr.write("Choose either --bump (all tools) or explicit tool names\n")
        return 2

    source = Path.cwd() / "dot_config" / "mise"
    declared = set(tomllib.loads((source / "config.toml").read_text(encoding="utf-8")).get("tools", {}).keys())
    unknown = [t for t in args.tools if t not in declared]
    if unknown:
        sys.stderr.write(f"undeclared tools {', '.join(unknown)}: pass [tools] keys without @VERSION\n")
        return 2

    try:
        base_tmp = "/var/tmp" if sys.platform == "linux" and Path("/var/tmp").is_dir() else None  # noqa: S108 - TemporaryDirectory creates a private 0700 subdir
        with tempfile.TemporaryDirectory(prefix="dot-mise-refresh-", dir=base_tmp) as tmp:
            ws = Path(tmp).resolve()
            cfg = ws / ".config" / "mise"
            _stage_source(source, cfg)
            env = _mise_env(cfg, ws)
            cmd = ["lock", "--global", "--yes"]
            if args.bump or args.tools:
                cmd.append("--bump")
            cmd.extend(args.tools)
            _run_mise(cmd, cfg, env)
            _run_mise(["lock", "--global", "--check"], cfg, env)
            sidecars = _parse_sidecars(_run_mise(["lock", "--global", "--sidecars", "--json"], cfg, env), cfg)
            _validate_no_orphans(cfg)
            _sync_bundle_back(cfg, source, sidecars)
    except (OSError, RuntimeError, ValueError) as exc:
        sys.stderr.write(f"lock-global: {exc}\n")
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
