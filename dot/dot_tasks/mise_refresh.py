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

_CHECKSUM_PREFIXES = ("sha256:", "sha512:", "blake3:")


def _validate_tool_entry(
    name: str, settings: object, entries: list[dict[str, object]], *, py: object, platforms: Sequence[str]
) -> list[str]:
    if not entries or any(not e.get("version") for e in entries):
        return [f"{name}: missing locked version"]
    findings: list[str] = []
    if name.startswith(("npm:", "pypi:")):
        if name.startswith("pypi:") and isinstance(py, str):
            if not isinstance(settings, dict) or settings.get("python") != py:
                findings.append(f"{name}: missing python = {py!r}")
            elif any(
                (opts := e.get("options")) is None or not isinstance(opts, dict) or opts.get("python") != py
                for e in entries
            ):
                findings.append(f"{name}: lock options missing python = {py!r}")
        if any(not {"aube", "uv"}.intersection(e) for e in entries):
            findings.append(f"{name}: missing dependency graph")
        return findings
    allowed_os = settings.get("os") if isinstance(settings, dict) else None
    for plat in platforms:
        if allowed_os and plat.split("-")[0] not in allowed_os:
            continue
        artifacts = [a for e in entries if isinstance(a := e.get(f"platforms.{plat}"), dict)]
        if not any(a.get("url") for a in artifacts):
            findings.append(f"{name} {plat}: missing locked download")
        if not any(str(a.get("checksum", "")).startswith(_CHECKSUM_PREFIXES) for a in artifacts):
            findings.append(f"{name} {plat}: checksum missing")
    return findings


def _orphan_graph_dirs(configuration: Path, referenced: set[Path]) -> list[str]:
    locks = configuration / "locks"
    if locks.is_symlink() or not locks.is_dir():
        return []
    orphans: list[str] = []
    for path in sorted(locks.rglob("*")):
        if path.is_symlink() or not path.is_dir():
            continue
        if any(entry.is_file() or entry.is_symlink() for entry in path.iterdir()):
            rel = path.relative_to(configuration)
            if rel not in referenced:
                orphans.append(rel.as_posix())
    return orphans


def validate(configuration: Path, config_name: str = "config.toml", *, check_orphan_graphs: bool = True) -> None:
    """Reject an incomplete, orphaned, or unverifiable lock before it replaces the portable baseline."""
    config = tomllib.loads((configuration / config_name).read_text(encoding="utf-8"))
    lock = tomllib.loads((configuration / "mise.lock").read_text(encoding="utf-8"))
    py, platforms = config["tools"].get("python"), config["settings"]["lockfile_platforms"]
    declared = config["tools"]
    locked_tools = lock.get("tools", {})
    findings = [
        f
        for name, settings in declared.items()
        for f in _validate_tool_entry(name, settings, locked_tools.get(name, []), py=py, platforms=platforms)
    ]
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


def _run_lock(cmd: Sequence[str], *, cwd: Path, env: Mapping[str, str], timeout: float = 1800.0) -> None:
    """Run ``mise lock`` in its own process group so timeout/SIGTERM cleans up child resolvers too."""
    args = list(cmd)
    proc: subprocess.Popen[bytes] | None = None
    try:
        with deferred_launch_interrupts():
            # Fixed `mise lock` argv with tool keys validated against config.toml, shell=False.
            proc = subprocess.Popen(args, cwd=cwd, env=env, stdin=subprocess.DEVNULL, start_new_session=True)  # noqa: S603 # nosemgrep: dangerous-subprocess-use-audit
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
        env = dict(os.environ) | {
            "MISE_CONFIG_DIR": str(cfg),
            "MISE_GLOBAL_CONFIG_FILE": str(cfg / "config.toml"),
            "MISE_STATE_DIR": str(ws / "state-mise"),
            "MISE_SYSTEM_CONFIG_DIR": str(ws / "system-mise"),
            "MISE_SYSTEM_CONFIG_FILE": str(ws / "system-mise/config.toml"),
            "MISE_TRUSTED_CONFIG_PATHS": str(ws),
            "MISE_LOCKED": "0",
        }
        cmd = ["mise", "lock", "--global", "--yes", *(["--bump"] if bump or tools else []), *tools]
        _run_lock(cmd, cwd=ws, env=env, timeout=1800)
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
