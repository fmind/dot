"""Fail-closed wrapper around mise-locked ``chrome-devtools-mcp`` for headless Agent Chrome sessions."""

from __future__ import annotations

import os
import re
import shutil
import subprocess
import sys
from collections.abc import Callable, Sequence
from pathlib import Path
from typing import Never

_DEFAULT_SESSION_ID = "a9e47c01"
_SESSION_RE = re.compile(r"^[0-9a-fA-F][0-9a-fA-F-]*$")
_IDLE_RE = re.compile(r"^[0-9]+[smh]$")
_ALLOWED_CHROME_FLAGS = frozenset(
    {
        "--disable-background-networking",
        "--disable-default-apps",
        "--disable-dev-shm-usage",
        "--disable-gpu",
        "--disable-gpu-sandbox",
        "--disable-setuid-sandbox",
        "--disable-sync",
        "--enable-unsafe-swiftshader",
        "--enable-webgl",
        "--force-device-scale-factor",
        "--lang",
        "--mute-audio",
        "--no-first-run",
        "--no-sandbox",
        "--use-angle",
        "--use-gl",
        "--window-size",
    }
)
_PERSONAL_PROFILES = (
    Path(".config/google-chrome"),
    Path(".config/chromium"),
    Path(".config/BraveSoftware"),
    Path(".config/microsoft-edge"),
    Path("Library/Application Support/Google/Chrome"),
    Path("Library/Application Support/Chromium"),
    Path("Library/Application Support/BraveSoftware"),
    Path("Library/Application Support/Microsoft Edge"),
)
_USAGE = """\
Usage:
  agent-chrome start [--isolated] [--workspace DIR] [--idle DURATION]
                     [--allow URL_PATTERN]... [--block URL_PATTERN]...
                     [--no-js] [--chrome-arg ARG]...
  agent-chrome status
  agent-chrome stop
  agent-chrome <chrome-devtools-tool> [args...]

Env:
  AGENT_CHROME_PROFILE_DIR  Dedicated persistent profile (default: ~/.local/share/agent-chrome)
  AGENT_CHROME_SESSION_ID   Hex/dash session ID (default: a9e47c01)
"""


def _die(message: str) -> Never:
    sys.stderr.write(f"agent-chrome: {message}\n")
    raise SystemExit(2)


def _validate_session_id(session_id: str) -> str:
    if not _SESSION_RE.fullmatch(session_id):
        _die(f"AGENT_CHROME_SESSION_ID must contain hex digits and dashes only: {session_id}")
    return session_id


def _validate_idle(idle: str) -> str:
    if not _IDLE_RE.fullmatch(idle):
        _die(f"invalid --idle duration (expected e.g. 90s, 15m, 2h): {idle}")
    return idle


def _validate_chrome_arg(arg: str) -> str:
    if not arg.startswith("--"):
        _die(f"blocked unsafe --chrome-arg (must start with '--'): {arg}")
    flag = arg.partition("=")[0].lower()
    if flag not in _ALLOWED_CHROME_FLAGS:
        _die(f"blocked unsafe --chrome-arg: {arg}")
    return arg


def _is_same_or_under(candidate: Path, target: Path) -> bool:
    if sys.platform == "darwin":
        cand_cf = Path(str(candidate).casefold())
        targ_cf = Path(str(target).casefold())
        if cand_cf.is_relative_to(targ_cf):
            return True
    elif candidate.is_relative_to(target):
        return True
    if target.exists():
        cur = candidate
        while True:
            try:
                if os.path.samefile(cur, target):
                    return True
            except FileNotFoundError:
                pass
            except OSError:
                break
            parent = cur.parent
            if parent == cur:
                break
            cur = parent
    return False


def _reject_personal_profile(candidate: Path) -> None:
    home = Path(os.environ.get("HOME") or str(Path.home()))
    homes = [home]
    if home.is_dir():
        resolved_home = home.resolve()
        if resolved_home != home:
            homes.append(resolved_home)
    for base in homes:
        for rel in _PERSONAL_PROFILES:
            if _is_same_or_under(candidate, base / rel):
                _die(f"refusing to use personal browser profile: {candidate}")


def _ensure_profile_dir(raw: str) -> Path:
    if not raw or raw.startswith("-"):
        _die(f"invalid profile directory: {raw}")
    cleaned = raw.rstrip("/") or "/"
    if cleaned == "/":
        _die(f"invalid profile directory: {cleaned}")
    path = Path(cleaned)
    if ".." in path.parts:
        _die(f"profile directory must not contain '..': {cleaned}")
    if path.is_symlink():
        _die(f"profile directory must not be a symlink: {cleaned}")
    _reject_personal_profile(path)

    home = Path(os.environ.get("HOME") or str(Path.home()))
    darwin_os_symlinks = (
        {Path("/tmp"), Path("/var")} if sys.platform == "darwin" else set()  # noqa: S108 - macOS root OS symlink
    )
    under_home = path.is_relative_to(home)
    ancestor = path
    while True:
        is_exempt_os_link = ancestor != path and (
            ancestor in darwin_os_symlinks or (under_home and home.is_relative_to(ancestor))
        )
        if ancestor.is_symlink() and not is_exempt_os_link:
            if not ancestor.exists():
                _die(f"profile directory must not traverse a dangling symlink: {cleaned}")
            resolved = path.resolve(strict=False)
            _reject_personal_profile(resolved)
            _die(f"profile directory must not traverse a symlink: {cleaned}")
        parent = ancestor.parent
        if parent == ancestor:
            break
        ancestor = parent
    _reject_personal_profile(path.resolve(strict=False))

    old_umask = os.umask(0o077)
    try:
        path.mkdir(parents=True, mode=0o700, exist_ok=True)
        path.chmod(0o700)
    finally:
        os.umask(old_umask)
    if path.is_symlink():
        _die(f"profile directory must not be a symlink: {cleaned}")
    _reject_personal_profile(path.resolve())
    return path


def _reject_session_override(args: Sequence[str]) -> None:
    for arg in args:
        if arg in {"--sessionId", "--session-id"} or arg.startswith(("--sessionId=", "--session-id=")):
            _die(f"set AGENT_CHROME_SESSION_ID instead of passing {arg}")


def _require_cdt() -> str:
    binary = shutil.which("chrome-devtools")
    if binary is None:
        _die('chrome-devtools not found on PATH; install locked "npm:chrome-devtools-mcp" via mise')
    return binary


def _cdt_env() -> dict[str, str]:
    return {
        **os.environ,
        "CHROME_DEVTOOLS_MCP_NO_CONFIG_DISCOVERY": "1",
        "CHROME_DEVTOOLS_MCP_NO_USAGE_STATISTICS": "1",
    }


def _cdt_command_label(args: Sequence[str]) -> str:
    skip_next = False
    for arg in args:
        if skip_next:
            skip_next = False
            continue
        if arg == "--sessionId":
            skip_next = True
            continue
        if not arg.startswith("-"):
            return arg
    return "command"


def _run_cdt(args: Sequence[str]) -> None:
    binary = _require_cdt()
    try:
        result = subprocess.run([binary, *args], env=_cdt_env(), timeout=60, check=False)
    except subprocess.TimeoutExpired:
        _die(f"chrome-devtools timed out after 60s ({_cdt_command_label(args)})")
    if result.returncode != 0:
        raise SystemExit(result.returncode)


def _exec_cdt(
    args: Sequence[str],
    *,
    exec_fn: Callable[[str, list[str], dict[str, str]], object],
) -> None:
    binary = _require_cdt()
    exec_fn(binary, [binary, *args], _cdt_env())


def _take_option_value(args: Sequence[str], index: int, flag: str, what: str) -> tuple[str, int]:
    token = args[index]
    if "=" in token:
        return token.partition("=")[2], index + 1
    if index + 1 >= len(args):
        _die(f"{flag} requires {what}")
    return args[index + 1], index + 2


def _validate_url_pattern(flag: str, value: str) -> str:
    if not value or value.startswith("-"):
        _die(f"invalid {flag} pattern: {value}")
    return value


def _parse_start_args(args: Sequence[str]) -> tuple[bool, str, str, list[str]] | None:
    isolated = False
    workspace = os.getcwd()
    idle = "15m"
    extra: list[str] = []

    i = 0
    while i < len(args):
        opt = args[i]
        if opt in {"-h", "--help"}:
            return None
        if opt == "--isolated":
            isolated = True
            i += 1
        elif opt == "--no-js":
            extra.append("--no-javascript-evaluation")
            i += 1
        elif opt == "--workspace" or opt.startswith("--workspace="):
            workspace, i = _take_option_value(args, i, "--workspace", "a directory")
        elif opt == "--idle" or opt.startswith("--idle="):
            idle, i = _take_option_value(args, i, "--idle", "a duration")
        elif opt == "--allow" or opt.startswith("--allow="):
            val, i = _take_option_value(args, i, "--allow", "a URL pattern")
            extra.extend(["--allowedUrlPattern", _validate_url_pattern("--allow", val)])
        elif opt == "--block" or opt.startswith("--block="):
            val, i = _take_option_value(args, i, "--block", "a URL pattern")
            extra.extend(["--blockedUrlPattern", _validate_url_pattern("--block", val)])
        elif opt == "--chrome-arg" or opt.startswith("--chrome-arg="):
            val, i = _take_option_value(args, i, "--chrome-arg", "a value")
            extra.append(f"--chromeArg={_validate_chrome_arg(val)}")
        else:
            _die(f"unsupported start option: {opt}")

    return isolated, workspace, idle, extra


def _cmd_start(args: Sequence[str], *, session_id: str) -> None:
    parsed = _parse_start_args(args)
    if parsed is None:
        sys.stdout.write(_USAGE)
        return
    isolated, workspace, idle, extra = parsed

    if not workspace or workspace.startswith("-"):
        _die(f"invalid --workspace directory: {workspace}")
    if not Path(workspace).is_dir():
        _die(f"workspace directory does not exist: {workspace}")
    _validate_idle(idle)

    common = [
        "--headless",
        "--no-usage-statistics",
        "--no-performance-crux",
        "--redact-network-headers",
        "--no-file-navigations",
        "--idleTimeout",
        idle,
        *extra,
    ]
    if isolated:
        _run_cdt(["--sessionId", session_id, "start", "--workspace", workspace, "--isolated", *common])
        sys.stdout.write(
            f"agent-chrome: started (session={session_id}, isolated, headless, workspace={workspace}, idle={idle})\n"
        )
        return

    default_profile = Path(os.environ.get("XDG_DATA_HOME") or str(Path.home() / ".local/share")) / "agent-chrome"
    raw_profile = os.environ.get("AGENT_CHROME_PROFILE_DIR") or str(default_profile)
    profile = _ensure_profile_dir(raw_profile)
    _run_cdt(["--sessionId", session_id, "start", "--workspace", workspace, "--userDataDir", str(profile), *common])
    sys.stdout.write(
        f"agent-chrome: started (session={session_id}, profile={profile}, headless, workspace={workspace}, idle={idle})\n"
    )


def _wants_help(args: Sequence[str]) -> bool:
    for arg in args:
        if arg == "--":
            return False
        if arg in {"-h", "--help"}:
            return True
    return False


def main(
    argv: Sequence[str] | None = None,
    *,
    exec_fn: Callable[[str, list[str], dict[str, str]], object] = os.execve,
) -> None:
    """Run the hardened headless agent-chrome wrapper."""
    args = list(sys.argv[1:] if argv is None else argv)
    session_id = _validate_session_id(os.environ.get("AGENT_CHROME_SESSION_ID") or _DEFAULT_SESSION_ID)

    if not args:
        sys.stderr.write(_USAGE)
        raise SystemExit(2)

    cmd, rest = args[0], args[1:]
    if cmd in {"-h", "--help", "help"}:
        sys.stdout.write(_USAGE)
        return
    if cmd == "start":
        _cmd_start(rest, session_id=session_id)
        return
    if cmd == "status":
        _reject_session_override(rest)
        _exec_cdt(["--sessionId", session_id, "status", *rest], exec_fn=exec_fn)
        return
    if cmd == "stop":
        _reject_session_override(rest)
        if _wants_help(rest):
            _exec_cdt(["--sessionId", session_id, "stop", *rest], exec_fn=exec_fn)
            return
        _run_cdt(["--sessionId", session_id, "stop", *rest])
        sys.stdout.write(f"agent-chrome: stopped (session={session_id})\n")
        return
    if cmd.startswith("-"):
        _die(f"unknown option: {cmd}")

    _reject_session_override(rest)
    if _wants_help(rest):
        _exec_cdt(["--sessionId", session_id, cmd, *rest], exec_fn=exec_fn)
        return

    binary = _require_cdt()
    try:
        probe = subprocess.run(
            [binary, "--sessionId", session_id, "status"],
            env=_cdt_env(),
            stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT,
            text=True,
            timeout=15,
            check=False,
        )
    except subprocess.TimeoutExpired:
        _die(f"timed out checking chrome-devtools daemon status for session {session_id}")
    if "daemon is running." not in probe.stdout:
        detail = probe.stdout.strip()
        if probe.returncode != 0 and detail:
            _die(f"daemon for session {session_id} is not running ({detail}); run 'agent-chrome start' first")
        _die(f"daemon for session {session_id} is not running; run 'agent-chrome start' first")
    _exec_cdt(["--sessionId", session_id, cmd, *rest], exec_fn=exec_fn)


if __name__ == "__main__":
    main()
