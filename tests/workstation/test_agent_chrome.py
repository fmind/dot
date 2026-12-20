"""Exercise the fail-closed headless agent-chrome Python CLI."""

from __future__ import annotations

import json
import os
import stat
import subprocess
import sys
from pathlib import Path
from typing import TypedDict

import pytest


class _StubCall(TypedDict):
    argv: list[str]
    no_stats: str | None


def _make_stub_cdt(tmp_path: Path, *, running: bool = False) -> tuple[dict[str, str], Path]:
    bin_dir = tmp_path / "bin"
    bin_dir.mkdir(exist_ok=True)
    log_file = tmp_path / "cdt-calls.jsonl"
    stub = bin_dir / "chrome-devtools"
    stub.write_text(
        "#!/usr/bin/env python3\n"
        "import json, os, sys\n"
        "from pathlib import Path\n"
        "entry = {'argv': sys.argv[1:], 'no_stats': os.environ.get('CHROME_DEVTOOLS_MCP_NO_USAGE_STATISTICS')}\n"
        "with Path(os.environ['STUB_LOG']).open('a', encoding='utf-8') as fh:\n"
        "    fh.write(json.dumps(entry) + '\\n')\n"
        "if 'status' in sys.argv[1:]:\n"
        "    if os.environ.get('STUB_STATUS_RC'):\n"
        "        print('status failed', file=sys.stderr)\n"
        "        raise SystemExit(int(os.environ['STUB_STATUS_RC']))\n"
        "    if os.environ.get('STUB_RUNNING') == '1':\n"
        "        print('chrome-devtools-mcp daemon is running.')\n"
        "    else:\n"
        "        print('chrome-devtools-mcp daemon is not running.')\n",
        encoding="utf-8",
    )
    stub.chmod(0o755)
    env = {
        "HOME": str(tmp_path / "home"),
        "PATH": f"{bin_dir}:{os.environ['PATH']}",
        "STUB_LOG": str(log_file),
        "STUB_RUNNING": "1" if running else "0",
    }
    (tmp_path / "home").mkdir(exist_ok=True)
    return env, log_file


def _run(args: list[str], *, env: dict[str, str], cwd: Path) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        [sys.executable, "-m", "fmind_dot.agent_chrome", *args],
        cwd=cwd,
        env=env,
        capture_output=True,
        text=True,
        timeout=30,
        check=False,
    )


def _read_calls(log_file: Path) -> list[_StubCall]:
    if not log_file.exists():
        return []
    return [json.loads(line) for line in log_file.read_text(encoding="utf-8").splitlines() if line.strip()]


def test_start_default_creates_0700_profile_and_enforces_hardened_flags(tmp_path: Path) -> None:
    env, log_file = _make_stub_cdt(tmp_path)
    workspace = tmp_path / "work dir"
    workspace.mkdir()

    result = _run(["start"], env=env, cwd=workspace)

    assert result.returncode == 0, result.stderr
    profile = tmp_path / "home/.local/share/agent-chrome"
    assert f"agent-chrome: started (session=a9e47c01, profile={profile}, headless," in result.stdout
    assert profile.is_dir()
    assert stat.S_IMODE(profile.stat().st_mode) == 0o700

    calls = _read_calls(log_file)
    assert len(calls) == 1
    assert calls[0]["no_stats"] == "1"
    assert calls[0]["argv"] == [
        "--sessionId",
        "a9e47c01",
        "start",
        "--workspace",
        str(workspace),
        "--userDataDir",
        str(profile),
        "--headless",
        "--no-usage-statistics",
        "--no-performance-crux",
        "--redact-network-headers",
        "--no-file-navigations",
        "--idleTimeout",
        "15m",
    ]


def test_start_isolated_and_guardrail_options_preserve_quoting(tmp_path: Path) -> None:
    env, log_file = _make_stub_cdt(tmp_path)
    workspace = tmp_path / "my workspace"
    workspace.mkdir()

    result = _run(
        [
            "start",
            "--isolated",
            "--workspace",
            str(workspace),
            "--idle=5m",
            "--allow",
            "https://example.com/*",
            "--allow=https://docs.python.org/*",
            "--block",
            "https://internal.corp/*",
            "--no-js",
            "--chrome-arg=--no-sandbox",
        ],
        env=env,
        cwd=tmp_path,
    )

    assert result.returncode == 0, result.stderr
    assert "agent-chrome: started (session=a9e47c01, isolated, headless," in result.stdout
    assert not (tmp_path / "home/.local/share/agent-chrome").exists()
    calls = _read_calls(log_file)
    assert len(calls) == 1
    assert calls[0]["argv"] == [
        "--sessionId",
        "a9e47c01",
        "start",
        "--workspace",
        str(workspace),
        "--isolated",
        "--headless",
        "--no-usage-statistics",
        "--no-performance-crux",
        "--redact-network-headers",
        "--no-file-navigations",
        "--idleTimeout",
        "5m",
        "--allowedUrlPattern",
        "https://example.com/*",
        "--allowedUrlPattern",
        "https://docs.python.org/*",
        "--blockedUrlPattern",
        "https://internal.corp/*",
        "--no-javascript-evaluation",
        "--chromeArg=--no-sandbox",
    ]


@pytest.mark.parametrize(
    "bad_args",
    [
        ["start", "--autoConnect"],
        ["start", "--browserUrl", "http://127.0.0.1:9222"],
        ["start", "--wsEndpoint=ws://127.0.0.1:9222/devtools/browser/1"],
        ["start", "--allowUnrestrictedPaths"],
        ["start", "--headless=false"],
        ["start", "--no-headless"],
        ["start", "--fileNavigations=true"],
        ["start", "--userDataDir", "/var/empty/other"],
        ["start", "--idle", "15"],
        ["start", "--idle", "m"],
        ["start", "--idle", "15m5"],
        ["start", "--chrome-arg=--remote-debugging-port=9222"],
        ["start", "--chrome-arg=-remote-debugging-port=9222"],
        ["start", "--chrome-arg=--user-data-dir=/var/empty/other"],
        ["start", "--chrome-arg=-user-data-dir=/var/empty/other"],
        ["start", "--chrome-arg=--USER-DATA-DIR=/var/empty/other"],
        ["start", "--chrome-arg=--profile-directory=Default"],
        ["start", "--chrome-arg=--load-extension=/var/empty/ext"],
        ["start", "--chrome-arg=--disable-web-security"],
        ["start", "--chrome-arg=-disable-web-security"],
        ["start", "--chrome-arg=--ignore-certificate-errors"],
        ["start", "--chrome-arg=--proxy-server=http://127.0.0.1:8080"],
        ["start", "--chrome-arg=--proxy-pac-url=http://127.0.0.1/p.pac"],
        ["start", "--chrome-arg=--host-resolver-rules=MAP * 127.0.0.1"],
        ["start", "--chrome-arg=--gpu-launcher=sh"],
        ["start", "--chrome-arg=--renderer-cmd-prefix=sh"],
        ["start", "--chrome-arg=--utility-cmd-prefix=sh"],
        ["start", "--chrome-arg=--disable-site-isolation-trials"],
        ["start", "--chrome-arg=--browser-subprocess-path=/bin/sh"],
        ["start", "--chrome-arg=--zygote-cmd-prefix=sh"],
        ["start", "--chrome-arg=--ppapi-plugin-launcher=sh"],
        ["start", "--chrome-arg=--log-net-log=/tmp/net.json"],
        ["start", "--chrome-arg=--net-log-capture-mode=IncludeSensitive"],
        ["start", "--chrome-arg=--disable-features=IsolateOrigins,site-per-process"],
        ["start", "--chrome-arg=--unsafely-treat-insecure-origin-as-secure=http://example.com"],
    ],
)
def test_start_rejects_unsafe_or_unsupported_flags(tmp_path: Path, bad_args: list[str]) -> None:
    env, log_file = _make_stub_cdt(tmp_path)

    result = _run(bad_args, env=env, cwd=tmp_path)

    assert result.returncode == 2
    assert _read_calls(log_file) == []


@pytest.mark.parametrize(
    "rel_profile",
    [
        ".config/google-chrome",
        ".config/google-chrome/Default",
        ".config/chromium",
        "Library/Application Support/Google/Chrome",
        "Library/Application Support/BraveSoftware/Brave-Browser",
        "Library/Application Support/Microsoft Edge",
    ],
)
def test_start_rejects_personal_browser_profiles(tmp_path: Path, rel_profile: str) -> None:
    env, log_file = _make_stub_cdt(tmp_path)
    env["AGENT_CHROME_PROFILE_DIR"] = str(tmp_path / "home" / rel_profile)

    result = _run(["start"], env=env, cwd=tmp_path)

    assert result.returncode == 2
    assert "personal browser profile" in result.stderr
    assert _read_calls(log_file) == []


def test_start_rejects_symlink_and_parent_traversal_profiles(tmp_path: Path) -> None:
    env, log_file = _make_stub_cdt(tmp_path)
    personal = tmp_path / "home/.config/google-chrome"
    personal.mkdir(parents=True)

    direct_link = tmp_path / "link-profile"
    direct_link.symlink_to(personal)
    for raw_link in (str(direct_link), f"{direct_link}/"):
        env["AGENT_CHROME_PROFILE_DIR"] = raw_link
        res_direct = _run(["start"], env=env, cwd=tmp_path)
        assert res_direct.returncode == 2
        assert "symlink" in res_direct.stderr

    parent_link = tmp_path / "parent-link"
    parent_link.symlink_to(personal)
    for nested in (parent_link / "Default", parent_link / "sub/deep/profile"):
        env["AGENT_CHROME_PROFILE_DIR"] = str(nested)
        res_parent = _run(["start"], env=env, cwd=tmp_path)
        assert res_parent.returncode == 2
        assert "personal browser profile" in res_parent.stderr
        assert not (personal / "sub").exists()

    env["AGENT_CHROME_PROFILE_DIR"] = f"{tmp_path}/home/.local/share/../../.config/google-chrome"
    res_dotdot = _run(["start"], env=env, cwd=tmp_path)
    assert res_dotdot.returncode == 2
    assert ".." in res_dotdot.stderr

    non_personal = tmp_path / "real-dir"
    non_personal.mkdir()
    safe_link = tmp_path / "intermediate-link"
    safe_link.symlink_to(non_personal)
    env["AGENT_CHROME_PROFILE_DIR"] = str(safe_link / "nested/profile")
    res_inter = _run(["start"], env=env, cwd=tmp_path)
    assert res_inter.returncode == 2
    assert "symlink" in res_inter.stderr
    assert not (non_personal / "nested").exists()
    assert _read_calls(log_file) == []


def test_start_allows_symlinked_home_and_catches_nonexistent_samefile_alias(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    env, log_file = _make_stub_cdt(tmp_path)
    real_home = tmp_path / "var-home"
    real_home.mkdir()
    link_home = tmp_path / "home-link"
    link_home.symlink_to(real_home)
    env["HOME"] = str(link_home)
    env["AGENT_CHROME_PROFILE_DIR"] = str(link_home / ".local/share/agent-chrome")
    res_ok = _run(["start"], env=env, cwd=tmp_path)
    assert res_ok.returncode == 0, res_ok.stderr
    assert _read_calls(log_file)

    # An intermediate symlink inside the symlinked HOME must still be rejected.
    outside = tmp_path / "outside"
    outside.mkdir()
    nested_link = link_home / ".local/share/nested-link"
    nested_link.symlink_to(outside)
    env["AGENT_CHROME_PROFILE_DIR"] = str(nested_link / "profile")
    res_bad = _run(["start"], env=env, cwd=tmp_path)
    assert res_bad.returncode == 2
    assert "symlink" in res_bad.stderr

    # _is_same_or_under must check existing ancestors via samefile even if candidate does not exist yet.
    from fmind_dot import agent_chrome

    target = tmp_path / "real-chrome"
    target.mkdir()
    alias = tmp_path / "alias-chrome"
    alias.mkdir()
    missing_leaf = alias / "Default/Subdir"

    real_samefile = os.path.samefile

    def fake_samefile(a: str | os.PathLike[str], b: str | os.PathLike[str]) -> bool:
        if Path(a) == alias and Path(b) == target:
            return True
        return real_samefile(a, b)

    monkeypatch.setattr(agent_chrome.os.path, "samefile", fake_samefile)
    assert agent_chrome._is_same_or_under(missing_leaf, target) is True


def test_tool_call_fails_closed_when_daemon_not_running(tmp_path: Path) -> None:
    env, log_file = _make_stub_cdt(tmp_path, running=False)

    result = _run(["new_page", "https://example.com"], env=env, cwd=tmp_path)

    assert result.returncode == 2
    assert "is not running" in result.stderr
    calls = _read_calls(log_file)
    assert len(calls) == 1
    assert calls[0]["argv"][-3:] == ["--sessionId", "a9e47c01", "status"]


def test_tool_call_forwards_when_running_and_blocks_session_override(tmp_path: Path) -> None:
    env, log_file = _make_stub_cdt(tmp_path, running=True)

    override = _run(["new_page", "https://example.com", "--sessionId=deadbeef"], env=env, cwd=tmp_path)
    assert override.returncode == 2
    assert "AGENT_CHROME_SESSION_ID" in override.stderr
    assert _read_calls(log_file) == []

    env["AGENT_CHROME_SESSION_ID"] = "dead-beef-01"
    ok = _run(["new_page", "https://example.com"], env=env, cwd=tmp_path)
    assert ok.returncode == 0, ok.stderr
    calls = _read_calls(log_file)
    assert len(calls) == 2
    assert calls[1]["argv"][-4:] == ["--sessionId", "dead-beef-01", "new_page", "https://example.com"]


def test_tool_help_works_without_running_daemon(tmp_path: Path) -> None:
    env, log_file = _make_stub_cdt(tmp_path, running=False)

    result = _run(["new_page", "--help"], env=env, cwd=tmp_path)

    assert result.returncode == 0, result.stderr
    calls = _read_calls(log_file)
    assert len(calls) == 1
    assert calls[0]["argv"][-4:] == ["--sessionId", "a9e47c01", "new_page", "--help"]

    # Flags after `--` are positional arguments, not --help, so daemon check still runs.
    after_dash = _run(["new_page", "--", "-h"], env=env, cwd=tmp_path)
    assert after_dash.returncode == 2
    assert "is not running" in after_dash.stderr


def test_tool_call_reports_nonzero_status_exit(tmp_path: Path) -> None:
    env, _log_file = _make_stub_cdt(tmp_path, running=False)
    env["STUB_STATUS_RC"] = "1"

    result = _run(["new_page", "https://example.com"], env=env, cwd=tmp_path)

    assert result.returncode == 2
    assert "is not running" in result.stderr
    assert "status failed" in result.stderr


def test_stop_prints_confirmation(tmp_path: Path) -> None:
    env, log_file = _make_stub_cdt(tmp_path, running=True)

    help_res = _run(["stop", "--help"], env=env, cwd=tmp_path)
    assert help_res.returncode == 0, help_res.stderr
    assert "stopped" not in help_res.stdout
    assert _read_calls(log_file)[0]["argv"][-4:] == ["--sessionId", "a9e47c01", "stop", "--help"]

    log_file.unlink()
    result = _run(["stop"], env=env, cwd=tmp_path)

    assert result.returncode == 0, result.stderr
    assert "agent-chrome: stopped (session=a9e47c01)" in result.stdout
    calls = _read_calls(log_file)
    assert len(calls) == 1
    assert calls[0]["argv"][-3:] == ["--sessionId", "a9e47c01", "stop"]


def test_cdt_env_disables_config_discovery_and_timeout_reports_subcommand(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    from fmind_dot import agent_chrome

    cdt_env = agent_chrome._cdt_env()
    assert cdt_env["CHROME_DEVTOOLS_MCP_NO_CONFIG_DISCOVERY"] == "1"
    assert cdt_env["CHROME_DEVTOOLS_MCP_NO_USAGE_STATISTICS"] == "1"
    assert agent_chrome._cdt_command_label(["--sessionId", "abc123", "stop"]) == "stop"
    assert agent_chrome._cdt_command_label(["--sessionId", "abc123", "new_page", "https://x"]) == "new_page"
    fake_bin = tmp_path / "chrome-devtools"
    fake_bin.write_text("#!/bin/sh\n", encoding="utf-8")
    fake_bin.chmod(0o755)
    monkeypatch.setattr(agent_chrome.shutil, "which", lambda _name: str(fake_bin))

    def raise_timeout(*_a: object, **_kw: object) -> None:
        raise subprocess.TimeoutExpired(cmd=["chrome-devtools"], timeout=60)

    monkeypatch.setattr(agent_chrome.subprocess, "run", raise_timeout)
    with pytest.raises(SystemExit) as stopped:
        agent_chrome._run_cdt(["--sessionId", "a9e47c01", "stop"])
    assert stopped.value.code == 2


def test_invalid_session_id_fails_closed(tmp_path: Path) -> None:
    env, log_file = _make_stub_cdt(tmp_path, running=True)
    env["AGENT_CHROME_SESSION_ID"] = "not-hex!"

    result = _run(["status"], env=env, cwd=tmp_path)

    assert result.returncode == 2
    assert "hex digits" in result.stderr
    assert _read_calls(log_file) == []


def test_missing_chrome_devtools_binary_fails_closed(tmp_path: Path) -> None:
    env = {"HOME": str(tmp_path / "home"), "PATH": "/usr/bin:/bin"}
    (tmp_path / "home").mkdir()

    for argv in (["status"], ["list_pages"]):
        result = _run(argv, env=env, cwd=tmp_path)
        assert result.returncode == 2
        assert "chrome-devtools not found on PATH" in result.stderr
