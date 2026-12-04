"""Regression tests for Pi TypeScript extensions (`web-search.ts` and `secret-guard.ts`)."""

from __future__ import annotations

import json
import os
import shutil
import subprocess
from pathlib import Path

import pytest

from repo_helpers import ROOT, native_binary

_EXTENSIONS_DIR = ROOT / "private_dot_pi/private_agent/extensions"


def _node() -> str:
    executable = native_binary("node") or shutil.which("node")
    if executable is None:
        pytest.skip("node not installed")
    return str(executable)


def _run_node(
    script: str,
    *,
    payload: object | None = None,
    home: Path | None = None,
    extra_args: tuple[str, ...] = (),
) -> subprocess.CompletedProcess[str]:
    env = dict(os.environ)
    if home is not None:
        env["HOME"] = str(home)
    return subprocess.run(
        [_node(), *extra_args, "--input-type=module", "-e", script],
        input=json.dumps(payload) if payload is not None else "",
        env=env,
        capture_output=True,
        text=True,
        encoding="utf-8",
        timeout=15,
        check=True,
    )


def test_pi_extensions_strip_types_and_parse_as_esm() -> None:
    ts_files = sorted(str(path) for path in _EXTENSIONS_DIR.rglob("*.ts"))
    assert ts_files
    script = """
import fs from "node:fs";
import { stripTypeScriptTypes } from "node:module";
import vm from "node:vm";

const files = JSON.parse(fs.readFileSync(0, "utf8"));
for (const file of files) {
  const source = fs.readFileSync(file, "utf8");
  const stripped = stripTypeScriptTypes(source, { mode: "strip" });
  new vm.SourceTextModule(stripped, { identifier: file });
}
process.stdout.write(JSON.stringify({ checked: files.length }));
"""
    result = _run_node(script, payload=ts_files, extra_args=("--experimental-vm-modules",))
    assert json.loads(result.stdout) == {"checked": len(ts_files)}


def test_web_search_is_private_host_blocks_ssrf_vectors_and_allows_public_hosts() -> None:
    blocked_hosts = [
        "localhost",
        "LOCALHOST.",
        "sub.localhost.",
        "printer.local",
        "metadata.google.internal",
        "0.0.0.0",  # noqa: S104
        "127.0.0.1",
        "10.0.0.1",
        "172.16.0.1",
        "192.168.1.1",
        "100.64.0.1",
        "100.127.255.254",
        "169.254.169.254",
        "[::]",
        "[::1]",
        "[FE80::1]",
        "[FD00:EC2::254]",
        "[::ffff:127.0.0.1]",
        "[::FFFF:169.254.169.254]",
        "::ffff:0:10.0.0.1",
        "0:0:0:0:0:ffff:7f00:1",
        "0000:0000:0000:0000:0000:ffff:a9fe:a9fe",
        "[::ffff:7f00:1]",
        "[::127.0.0.1]",
        "[::7f00:1]",
        "[::a9fe:a9fe]",
        "0:0:0:0:0:0:7f00:1",
        "0000:0000:0000:0000:0000:0000:7f00:0001",
    ]
    allowed_hosts = [
        "1.1.1.1",
        "100.128.0.1",
        "172.32.0.1",
        "example.com",
        "[::ffff:1.1.1.1]",
        "[::1.1.1.1]",
        "[::101:101]",
        "2606:4700:4700::1111",
    ]
    cases = [{"host": host, "expected": True} for host in blocked_hosts] + [
        {"host": host, "expected": False} for host in allowed_hosts
    ]
    script = """
import fs from "node:fs";
import { stripTypeScriptTypes } from "node:module";
import { isIP } from "node:net";

const { sourcePath, cases } = JSON.parse(fs.readFileSync(0, "utf8"));
const stripped = stripTypeScriptTypes(fs.readFileSync(sourcePath, "utf8"), { mode: "strip" });
const pure = stripped.slice(stripped.indexOf("function isPrivateIPv4"), stripped.indexOf("function htmlToReadableText"));
const { isPrivateHost } = new Function("isIP", `${pure}\\nreturn { isPrivateHost };`)(isIP);

const failures = [];
for (const { host, expected } of cases) {
  const direct = isPrivateHost(host);
  const bracketed = host.includes(":") && !host.startsWith("[") ? `[${host}]` : host;
  const normalized = new URL(`https://${bracketed}/`).hostname;
  const viaUrl = isPrivateHost(normalized);
  if (direct !== expected || viaUrl !== expected) {
    failures.push({ host, normalized, direct, viaUrl, expected });
  }
}
process.stdout.write(JSON.stringify(failures));
"""
    result = _run_node(
        script,
        payload={"sourcePath": str(_EXTENSIONS_DIR / "web-search.ts"), "cases": cases},
    )
    assert json.loads(result.stdout) == []


def test_secret_guard_blocks_sensitive_paths_and_dangling_symlinks(tmp_path: Path) -> None:
    repo_dir = tmp_path / "repo"
    (repo_dir / "src").mkdir(parents=True)
    normal_file = repo_dir / "src/app.py"
    normal_file.write_text("print('ok')\n", encoding="utf-8")

    # Dangling symlinks targeting nonexistent protected paths under HOME.
    dangling_ssh = tmp_path / "dangling_ssh"
    dangling_ssh.symlink_to(tmp_path / ".ssh/id_rsa")
    dangling_sessions = tmp_path / "dangling_sessions"
    dangling_sessions.symlink_to(tmp_path / ".pi/agent/sessions/session.jsonl")
    dangling_relative = repo_dir / "dangling_rel"
    dangling_relative.symlink_to("../.ssh/authorized_keys")

    # Symlink loop must terminate cleanly without throwing or hanging.
    loop_a = repo_dir / "loop_a"
    loop_b = repo_dir / "loop_b"
    loop_a.symlink_to(loop_b)
    loop_b.symlink_to(loop_a)

    cases = [
        # Newly added sensitive directories.
        {"path": "~/.pi/agent/sessions/abc/session.jsonl", "tool": "read", "blocked": True},
        {"path": str(tmp_path / ".pi/agent/sessions/abc/session.jsonl"), "tool": "write", "blocked": True},
        {"path": "~/.agents/sessions/s1.json", "tool": "read", "blocked": True},
        {"path": "~/.agentsview/sessions.db", "tool": "read", "blocked": True},
        {"path": "~/.claude/projects/proj/transcript.jsonl", "tool": "read", "blocked": True},
        {"path": "~/.config/Bitwarden CLI/data.json", "tool": "read", "blocked": True},
        {"path": "~/.genie/creds.json", "tool": "read", "blocked": True},
        # Dangling symlinks targeting protected destinations.
        {"path": str(dangling_ssh), "tool": "read", "blocked": True},
        {"path": str(dangling_ssh), "tool": "write", "blocked": True},
        {"path": str(dangling_sessions), "tool": "edit", "blocked": True},
        {"path": str(dangling_relative), "tool": "write", "blocked": True},
        # Symlink loop terminates and does not falsely block a normal name.
        {"path": str(loop_a), "tool": "read", "blocked": False},
        # Standard sensitive files vs allowed files.
        {"path": ".env", "tool": "read", "blocked": True},
        {"path": ".env.production", "tool": "read", "blocked": True},
        {"path": ".env.example", "tool": "read", "blocked": False},
        {"path": ".git/config", "tool": "write", "blocked": True},
        {"path": ".git/config", "tool": "read", "blocked": False},
        {"path": "~/.pi/agent/settings.json", "tool": "read", "blocked": False},
        {"path": str(normal_file), "tool": "edit", "blocked": False},
        {"path": "README.md", "tool": "read", "blocked": False},
    ]

    script = """
import fs from "node:fs";
import { stripTypeScriptTypes } from "node:module";
import os from "node:os";
import path from "node:path";

const { sourcePath, cwd, cases } = JSON.parse(fs.readFileSync(0, "utf8"));
const stripped = stripTypeScriptTypes(fs.readFileSync(sourcePath, "utf8"), { mode: "strip" });
const pure = stripped.slice(stripped.indexOf("const HOME ="), stripped.indexOf("export default function"));
const { checkBlockedPath } = new Function("fs", "os", "path", `${pure}\\nreturn { checkBlockedPath };`)(fs, os, path);

const failures = [];
for (const { path: target, tool, blocked } of cases) {
  const reason = checkBlockedPath(target, cwd, tool);
  const actual = reason !== null;
  if (actual !== blocked) {
    failures.push({ target, tool, actual, expected: blocked, reason });
  }
}
process.stdout.write(JSON.stringify(failures));
"""
    result = _run_node(
        script,
        payload={
            "sourcePath": str(_EXTENSIONS_DIR / "secret-guard.ts"),
            "cwd": str(repo_dir),
            "cases": cases,
        },
        home=tmp_path,
    )
    assert json.loads(result.stdout) == []
