"""Refresh the portable workstation lock without touching machine-local overrides."""

from __future__ import annotations

import argparse
import os
import subprocess
import sys
import tempfile
import tomllib
from collections.abc import Mapping, Sequence
from pathlib import Path

from dot_tasks import ROOT
from dot_tasks.mise_locks import bundle, capture
from fmind_dot.process import deferred_launch_interrupts, sigterm_as_keyboard_interrupt, terminate_process


def _orphan_graph_dirs(configuration: Path, referenced: set[Path]) -> list[str]:
    locks = configuration / "locks"
    if locks.is_symlink() or not locks.is_dir():
        return []
    return [
        path.relative_to(configuration).as_posix()
        for path in sorted(locks.rglob("*"))
        if not path.is_symlink()
        and path.is_dir()
        and any(entry.is_file() or entry.is_symlink() for entry in path.iterdir())
        and path.relative_to(configuration) not in referenced
    ]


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


def _platform_entries(entries: Sequence[Mapping[str, object]]) -> dict[str, Mapping[str, object]]:
    platforms: dict[str, Mapping[str, object]] = {}
    for entry in entries:
        for key, value in entry.items():
            if key.startswith("platforms.") and isinstance(value, Mapping):
                platforms[key.removeprefix("platforms.")] = value
        if isinstance(nested := entry.get("platforms"), Mapping):
            platforms.update({k: v for k, v in nested.items() if isinstance(v, Mapping)})
    return platforms


def _missing_platform_checksums(
    entries: Sequence[Mapping[str, object]], settings: object, lockfile_platforms: object
) -> list[str]:
    if not isinstance(lockfile_platforms, list) or not lockfile_platforms:
        return []
    os_filter = settings.get("os") if isinstance(settings, dict) else None
    expected = [p for p in lockfile_platforms if not os_filter or any(p.startswith(f"{o}-") for o in os_filter)]
    plats = _platform_entries(entries)
    return [
        p
        for p in expected
        if not isinstance(pdata := plats.get(p), Mapping) or not str(pdata.get("checksum", "")).startswith("sha256:")
    ]


def _validate_tool(
    name: str,
    settings: object,
    entries: Sequence[Mapping[str, object]],
    py: object,
    lockfile_platforms: object,
) -> list[str]:
    if not entries or any(not e.get("version") for e in entries):
        return [f"{name}: missing locked version"]
    issues: list[str] = []
    versions = sorted({str(e["version"]) for e in entries})
    if len(versions) > 1:
        issues.append(f"{name}: multiple locked versions ({', '.join(versions)})")
    if any("specifiers" in e for e in entries) and any("specifiers" not in e for e in entries):
        issues.append(f"{name}: stale lock entry without specifiers")
    if name.startswith("pypi:"):
        if isinstance(py, str):
            if not isinstance(settings, dict) or settings.get("python") != py:
                issues.append(f"{name}: missing python = {py!r}")
            elif any(not isinstance(opts := e.get("options"), dict) or opts.get("python") != py for e in entries):
                issues.append(f"{name}: lock options missing python = {py!r}")
        if any("uv" not in e for e in entries):
            issues.append(f"{name}: missing dependency graph")
        return issues
    if name.startswith("npm:"):
        if any("aube" not in e for e in entries):
            issues.append(f"{name}: missing dependency graph")
        return issues
    if missing_ck := _missing_platform_checksums(entries, settings, lockfile_platforms):
        issues.append(f"{name}: missing sha256 checksum for {', '.join(missing_ck)}")
    return issues


def validate(configuration: Path, config_name: str = "config.toml", *, check_orphan_graphs: bool = True) -> None:
    """Enforce repo-specific lock invariants (pypi python pin, platform sha256 checksums, orphan keys/graphs)."""
    config = tomllib.loads((configuration / config_name).read_text(encoding="utf-8"))
    lock = tomllib.loads((configuration / "mise.lock").read_text(encoding="utf-8"))
    py = config["tools"].get("python")
    lockfile_platforms = config.get("settings", {}).get("lockfile_platforms", [])
    declared, locked_tools = config["tools"], lock.get("tools", {})
    findings: list[str] = []
    for name, settings in declared.items():
        findings.extend(_validate_tool(name, settings, locked_tools.get(name, []), py, lockfile_platforms))
    findings.extend(
        f"{name}: orphan tool in mise.lock (not declared in {config_name})"
        for name in sorted(set(locked_tools) - set(declared))
    )
    if findings:
        raise ValueError("Incomplete mise lock: " + "; ".join(findings))
    files = bundle(configuration / "mise.lock")
    if check_orphan_graphs:
        referenced = {p.parent for p in files if p.parts[:1] == ("locks",)}
        if orphan_dirs := _orphan_graph_dirs(configuration, referenced):
            raise ValueError("Orphan mise lock graph directories: " + ", ".join(orphan_dirs))


def undeclared(root: Path, tools: Sequence[str]) -> str:
    """Describe requested tools missing from the managed configuration."""
    declared = tomllib.loads((root / "dot_config/mise/config.toml").read_text(encoding="utf-8"))["tools"]
    if not (unknown := [t for t in tools if t not in declared]):
        return ""
    return f"undeclared tools {', '.join(unknown)}: pass [tools] keys from dot_config/mise/config.toml without @VERSION, or declare the tool there first"


def run_lock(cmd: Sequence[str], *, cwd: Path, env: Mapping[str, str], timeout: float = 1800.0) -> None:
    """Run ``mise lock`` in its own process group so timeout/SIGTERM cleans up child resolvers too."""
    args = list(cmd)
    proc: subprocess.Popen[bytes] | None = None
    try:
        with deferred_launch_interrupts():
            # Fixed `mise lock` argv with tool keys validated against config.toml, shell=False.
            proc = subprocess.Popen(
                args, cwd=cwd, env=env, stdin=subprocess.DEVNULL, start_new_session=True
            )  # nosemgrep: dangerous-subprocess-use-audit
        returncode = proc.wait(timeout=timeout)
    except BaseException:
        if proc is not None:
            terminate_process(proc, group=True)
        raise
    if returncode != 0:
        raise subprocess.CalledProcessError(returncode, args)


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
        (cfg := ws / ".config/mise").mkdir(parents=True)
        for rel, content in bundle(source / "mise.lock", verify=False).items():
            (target := cfg / rel).parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(content)
        (cfg / "config.toml").write_bytes((source / "config.toml").read_bytes())
        env = _mise_env(cfg, ws)
        cmd = ["mise", "lock", "--global", "--yes", *(["--bump"] if bump or tools else []), *tools]
        run_lock(cmd, cwd=ws, env=env, timeout=1800)
        run_lock(["mise", "lock", "--global", "--check"], cwd=ws, env=env, timeout=120)
        validate(cfg, check_orphan_graphs=False)
        capture(cfg / "mise.lock", source / "mise.lock")


def main() -> int:
    """Refresh or upgrade the source-owned workstation tool baseline."""
    epilog = "Right after an upstream release, mise can still serve the previous latest version from its cache: run `mise cache clear` (or `mise cache clear TOOL`), check `mise latest TOOL`, then retry; set UV_NO_CACHE=1 when a fresh PyPI release fails to resolve."
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False, suggest_on_error=True, epilog=epilog)
    sel = parser.add_mutually_exclusive_group()
    sel.add_argument("--bump", action="store_true", help="resolve latest versions instead of retaining locked versions")
    sel.add_argument("--tool", action="extend", nargs="+", default=[], metavar="TOOL", help="resolve only named tools")
    args = parser.parse_args()
    with sigterm_as_keyboard_interrupt():
        try:
            if problem := undeclared(ROOT, args.tool):
                parser.error(problem)
            refresh(ROOT, bump=args.bump, tools=args.tool)
        except KeyboardInterrupt:
            return 130
        except (OSError, ValueError, KeyError, TypeError, IndexError, subprocess.SubprocessError) as error:
            sys.stderr.write(f"Cannot refresh mise lockfiles: {error}\n")
            return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
