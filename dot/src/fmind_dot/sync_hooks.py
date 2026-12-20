"""Stamped workstation refresh hooks executed by ``dot sync``."""

from __future__ import annotations

import hashlib
import os
import shutil
import subprocess
import sys
from collections.abc import Mapping, Sequence
from dataclasses import dataclass
from pathlib import Path
from typing import TextIO

from fmind_dot.errors import DotError
from fmind_dot.private_files import reject_symlink_path, write_atomic_file
from fmind_dot.process import diagnostic_line

_SYSTEMD_UNITS = (
    "antigravity-cli-daemon.service.d/path.conf",
    "antigravity-cli-daemon-update.timer",
    "antigravity-cli-daemon-update.service",
)
_DAEMON_RESTART_NOTICE = (
    "systemd units reloaded; if the agy daemon drop-in changed, restart it: "
    "systemctl --user restart antigravity-cli-daemon.service\n"
)


@dataclass(frozen=True, slots=True)
class SyncResult:
    """Outcome of evaluating or applying one config spec, link, or refresh hook."""

    spec: str
    target: Path
    status: str
    reason: str = ""
    diff: str = ""


def _cache_root(home: Path, env: Mapping[str, str], *, isolated_home: bool) -> Path:
    if not isolated_home and (xdg := env.get("XDG_CACHE_HOME", "").strip()):
        candidate = Path(xdg)
        if candidate.is_absolute():
            return candidate
    return home / ".cache"


def _hash_inputs(files: Sequence[tuple[str, Path]], *, extra: str = "") -> str:
    digest = hashlib.sha256()
    for label, path in files:
        digest.update(label.encode("utf-8"))
        digest.update(b"\x00")
        digest.update(path.read_bytes())
        digest.update(b"\x00")
    if extra:
        digest.update(extra.encode("utf-8"))
    return digest.hexdigest()


def _stamp_matches(stamp: Path, expected: str) -> bool:
    try:
        return stamp.is_file() and stamp.read_text(encoding="utf-8").strip() == expected
    except OSError:
        return False


def _write_stamp(stamp: Path, digest: str) -> None:
    stamp.parent.mkdir(parents=True, exist_ok=True)
    write_atomic_file(stamp, f"{digest}\n".encode(), mode=0o644)


def _run_tool(
    cmd: Sequence[str],
    *,
    env: Mapping[str, str],
    check: bool = True,
    timeout: float = 60.0,
) -> subprocess.CompletedProcess[str]:
    try:
        result = subprocess.run(
            cmd,
            env=dict(env),
            stdin=subprocess.DEVNULL,
            capture_output=True,
            text=True,
            timeout=timeout,
            check=False,
        )
    except subprocess.TimeoutExpired as error:
        raise DotError(f"{' '.join(cmd)} timed out after {timeout:.0f}s") from error
    if check and result.returncode != 0:
        detail = diagnostic_line(result.stderr or result.stdout)
        suffix = f": {detail}" if detail else f" (exit {result.returncode})"
        raise DotError(f"{' '.join(cmd)} failed{suffix}")
    return result


def _is_executable(path: Path) -> bool:
    return path.is_file() and os.access(path, os.X_OK)


def _resolve_hook_tool(name: str, home: Path, env: Mapping[str, str]) -> Path | None:
    shim = home / ".local/share/mise/shims" / name
    if _is_executable(shim):
        return shim
    if (found := shutil.which(name, path=env.get("PATH"))) is not None:
        return Path(found)
    return None


def _sync_bat_theme(home: Path, *, env: Mapping[str, str], write: bool) -> SyncResult | None:
    bat = _resolve_hook_tool("bat", home, env)
    theme = home / ".config/bat/themes/fmind.tmTheme"
    if bat is None or not theme.is_file():
        return None
    cache_dir = Path(_run_tool([str(bat), "--cache-dir"], env=env).stdout.strip())
    version = _run_tool([str(bat), "--version"], env=env).stdout.strip()
    stamp = cache_dir / "fmind-theme.stamp"
    digest = _hash_inputs([("fmind.tmTheme", theme)], extra=version)
    if _stamp_matches(stamp, digest):
        return SyncResult("hook:bat-theme", stamp, "ok")
    if write:
        _run_tool([str(bat), "cache", "--build"], env=env)
        _write_stamp(stamp, digest)
    return SyncResult(
        "hook:bat-theme", stamp, "changed", reason="rebuilt bat theme cache", diff="# bat theme: rebuild\n"
    )


def _supagent_outputs_present(home: Path, sources: Sequence[Path]) -> bool:
    for path in sources:
        if path.name.startswith("_"):
            continue
        if not (
            (home / ".gemini/config/agents" / path.name).is_file()
            and (home / ".copilot/agents" / f"{path.stem}.agent.md").is_file()
            and (home / ".pi/agent/agents" / path.name).is_file()
        ):
            return False
    return True


def _stale_supagents(home: Path, sources: Sequence[Path]) -> list[Path]:
    installed_dir = home / ".agents/supagents"
    reject_symlink_path(installed_dir, home, "supagents directory")
    if not installed_dir.is_dir():
        return []
    expected = {p.name for p in sources}
    return sorted(
        p for p in installed_dir.glob("fmind-review-*.md") if (p.is_file() or p.is_symlink()) and p.name not in expected
    )


def _sync_supagents(
    source: Path,
    home: Path,
    *,
    cache_dir: Path,
    env: Mapping[str, str],
    write: bool,
) -> SyncResult | None:
    supagents = _resolve_hook_tool("supagents", home, env)
    source_dir = source / "dot_agents/supagents"
    if supagents is None or not source_dir.is_dir():
        return None
    sources = sorted(p for p in source_dir.glob("*.md") if p.is_file())
    if not sources:
        return None
    stale = _stale_supagents(home, sources)
    version = _run_tool([str(supagents), "--version"], env=env).stdout.strip()
    stamp = cache_dir / "supagents.stamp"
    digest = _hash_inputs([(p.name, p) for p in sources], extra=version)
    if not stale and _supagent_outputs_present(home, sources) and _stamp_matches(stamp, digest):
        return SyncResult("hook:supagents", stamp, "ok")
    if write:
        for path in stale:
            path.unlink()
        _run_tool([str(supagents), "build", "--strict", "--global", "--source-dir", str(source_dir)], env=env)
        _run_tool([str(supagents), "clean", "--global", "--no-input", "--source-dir", str(source_dir)], env=env)
        _write_stamp(stamp, digest)
    reason = "compiled supagents"
    diff = "# supagents: compile\n"
    if stale:
        names = ", ".join(p.name for p in stale)
        reason = f"compiled supagents and pruned {len(stale)} stale file(s)"
        diff += f"# supagents: prune {names}\n"
    return SyncResult("hook:supagents", stamp, "changed", reason=reason, diff=diff)


def _sync_systemd_user(
    home: Path,
    *,
    cache_dir: Path,
    env: Mapping[str, str],
    write: bool,
    stderr: TextIO | None,
) -> SyncResult | None:
    systemctl = shutil.which("systemctl", path=env.get("PATH"))
    unit_dir = home / ".config/systemd/user"
    units = [(rel, unit_dir / rel) for rel in _SYSTEMD_UNITS if (unit_dir / rel).is_file()]
    if not (systemctl and units):
        return None
    if _run_tool([systemctl, "--user", "show-environment"], env=env, check=False).returncode != 0:
        return None
    stamp = cache_dir / "systemd-user.stamp"
    digest = _hash_inputs(units)
    if _stamp_matches(stamp, digest):
        return SyncResult("hook:systemd-user", stamp, "ok")
    if write:
        _run_tool([systemctl, "--user", "daemon-reload"], env=env, check=True)
        _run_tool([systemctl, "--user", "start", "antigravity-cli-daemon-update.timer"], env=env, check=True)
        active = _run_tool(
            [systemctl, "--user", "is-active", "--quiet", "antigravity-cli-daemon.service"], env=env, check=False
        )
        if active.returncode == 0 and stderr is not None:
            stderr.write(_DAEMON_RESTART_NOTICE)
        _write_stamp(stamp, digest)
    return SyncResult(
        "hook:systemd-user",
        stamp,
        "changed",
        reason="reloaded systemd user units",
        diff="# systemd-user: daemon-reload\n",
    )


def sync_workstation_hooks(
    source: Path,
    *,
    home: Path,
    os_name: str,
    write: bool = True,
    env: Mapping[str, str] | None = None,
    stderr: TextIO | None = None,
) -> list[SyncResult]:
    """Run stamped bat theme, supagents compile, and Linux systemd-user reload hooks."""
    base_env = dict(os.environ if env is None else env)
    isolated_home = env is None and home != Path.home().resolve()
    base_env["HOME"] = str(home)
    cache_root = _cache_root(home, base_env, isolated_home=isolated_home)
    if isolated_home:
        base_env.pop("XDG_CACHE_HOME", None)
    cache_dir = cache_root / "fmind-dot"
    err_stream = sys.stderr if stderr is None else stderr

    candidates = (
        _sync_bat_theme(home, env=base_env, write=write),
        _sync_supagents(source, home, cache_dir=cache_dir, env=base_env, write=write),
        _sync_systemd_user(home, cache_dir=cache_dir, env=base_env, write=write, stderr=err_stream)
        if os_name == "linux"
        else None,
    )
    return [outcome for outcome in candidates if outcome is not None]
