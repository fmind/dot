#!/usr/bin/env python3
"""Run a structured headless agy review with preflight checks, frozen evidence, and fail-closed validation."""

from __future__ import annotations

import argparse
import json
import os
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path
from typing import Any

SUSPECT_RELATIVE_PATHS = (
    ".agents/agents",
    ".agents/agents.json",
    ".agents/hooks.json",
    ".agents/mcp_config.json",
    ".agent/agents",
    "_agents/agents",
    "_agent/agents",
    ".gemini/config.json",
    ".github/agents",
    ".pi/agents",
)
FACTCHECK_DENY_RULES = (
    "read_url(localhost)",
    "execute_url(localhost)",
    "read_url(127.0.0.1)",
    "execute_url(127.0.0.1)",
    "read_url([::1])",
    "execute_url([::1])",
    "read_url(0.0.0.0)",
    "execute_url(0.0.0.0)",
    "read_url(169.254.169.254)",
    "execute_url(169.254.169.254)",
    "read_url(metadata.google.internal)",
    "execute_url(metadata.google.internal)",
)
DEFAULT_SCHEMA = Path(__file__).resolve().parents[1] / "references" / "review.schema.json"
VALID_VERDICTS = frozenset({"PASS", "REVISE", "BLOCK"})


def _git_output(cwd: Path, args: list[str]) -> subprocess.CompletedProcess[str]:
    git = shutil.which("git")
    if git is None:
        return subprocess.CompletedProcess(args, 127, "", "git not found")
    return subprocess.run(
        [git, "-C", str(cwd), *args],
        stdin=subprocess.DEVNULL,
        capture_output=True,
        text=True,
        timeout=30,
        check=False,
    )


def find_repo_root(start: Path) -> Path:
    res = _git_output(start, ["rev-parse", "--show-toplevel"])
    if res.returncode == 0 and res.stdout.strip():
        return Path(res.stdout.strip()).resolve()
    return start.resolve()


def preflight_check(start: Path, repo_root: Path) -> None:
    """Refuse local agent, hook, plugin, or MCP configs between start and repo_root."""
    walk = start.resolve()
    root = repo_root.resolve()
    while True:
        for rel in SUSPECT_RELATIVE_PATHS:
            suspect = walk / rel
            if suspect.exists() or suspect.is_symlink():
                raise RuntimeError(f"refusing untrusted repo agent path: {suspect}")
        agents_dir = walk / ".agents"
        if agents_dir.is_dir():
            for entry in agents_dir.glob("plugins*"):
                if entry.exists() or entry.is_symlink():
                    raise RuntimeError(f"refusing untrusted repo agent path: {entry}")
        if walk == root or walk == walk.parent:
            break
        walk = walk.parent


def capture_evidence(repo_root: Path, render_dir: Path) -> None:
    """Write git diff HEAD (falling back to --cached on unborn repos) and status manifest."""
    diff = _git_output(repo_root, ["diff", "HEAD"])
    if diff.returncode != 0:
        diff = _git_output(repo_root, ["diff", "--cached"])
    (render_dir / "working.diff").write_text(diff.stdout, encoding="utf-8")
    status = _git_output(repo_root, ["status", "--short"])
    (render_dir / "files.txt").write_text(status.stdout, encoding="utf-8")


def build_factcheck_settings(settings_path: Path | None = None) -> str:
    """Merge local settings.json permissions.deny with loopback and metadata URL blocks."""
    path = settings_path or (Path.home() / ".gemini" / "antigravity-cli" / "settings.json")
    base_deny: list[str] = []
    if path.is_file():
        loaded = json.loads(path.read_text(encoding="utf-8"))
        raw = ((loaded.get("permissions") or {}).get("deny")) if isinstance(loaded, dict) else []
        if isinstance(raw, list):
            base_deny = [item for item in raw if isinstance(item, str)]
    merged = sorted({*base_deny, *FACTCHECK_DENY_RULES})
    return json.dumps({"allowNonWorkspaceAccess": False, "permissions": {"deny": merged}})


def validate_review_payload(raw_text: str) -> dict[str, Any]:
    """Fail closed unless agy exited cleanly with SUCCESS and a valid structured verdict."""
    payload = json.loads(raw_text)
    if not isinstance(payload, dict):
        raise TypeError("agy output is not a JSON object")
    if payload.get("status") != "SUCCESS":
        raise RuntimeError(f"agy review status is {payload.get('status')!r}, expected 'SUCCESS'")
    if payload.get("finished_reason") is not None:
        raise RuntimeError(f"agy review finished abnormally: {payload.get('finished_reason')!r}")
    structured = payload.get("structured_output")
    if not isinstance(structured, dict) or structured.get("verdict") not in VALID_VERDICTS:
        raise RuntimeError("agy review missing valid structured_output.verdict")
    return structured


def run_review(args: argparse.Namespace) -> dict[str, Any]:
    agy = shutil.which("agy")
    if agy is None:
        raise RuntimeError("agy executable not found on PATH")
    schema = args.schema.resolve()
    if not schema.is_file():
        raise FileNotFoundError(f"schema file not found: {schema}")
    cwd = Path.cwd().resolve()
    repo_root = find_repo_root(cwd)
    if args.mode == "code":
        preflight_check(cwd, repo_root)
        dot = shutil.which("dot")
        if dot and not args.skip_context_check:
            ctx = subprocess.run([dot, "context", "--check", "--project", str(repo_root)], check=False)
            if ctx.returncode != 0:
                raise RuntimeError(f"dot context --check failed (exit {ctx.returncode})")
        base_tmp = Path(tempfile.gettempdir())
    else:
        if args.extract is None or not args.extract.is_file():
            raise ValueError("--extract <sanitized-file> is required in factcheck mode")
        base_tmp = Path("/var/tmp") if Path("/var/tmp").is_dir() else Path(tempfile.gettempdir())  # noqa: S108

    with tempfile.TemporaryDirectory(prefix=f"agy-{args.mode}-", dir=str(base_tmp)) as raw_dir:
        work_dir = Path(raw_dir).resolve()
        os.chmod(work_dir, 0o700)
        if args.mode == "code":
            capture_evidence(repo_root, work_dir)
            settings_json = json.dumps({"allowNonWorkspaceAccess": False})
            prompt = args.prompt or (
                f"Read {work_dir / 'working.diff'}, {work_dir / 'files.txt'}, and referenced files "
                f"under {cwd} using absolute paths against your Audit Rubric."
            )
            cmd = [
                agy,
                "--no-server",
                "--agent",
                args.agent,
                "--model",
                args.model,
                "--print-timeout",
                args.timeout,
                "--output-format",
                "json",
                "--sandbox",
                "--disable-slash-commands",
                "--settings",
                settings_json,
                "--add-dir",
                str(work_dir),
                "--json-schema",
                str(schema),
                "-p",
                prompt,
            ]
            run_cwd = cwd
        else:
            target = work_dir / "extract.md"
            shutil.copy2(args.extract, target)
            settings_json = build_factcheck_settings()
            prompt = args.prompt or f"Fact-check {target} strictly against your Audit Rubric."
            cmd = [
                agy,
                "--no-server",
                "--agent",
                args.agent,
                "--model",
                args.model,
                "--print-timeout",
                args.timeout,
                "--output-format",
                "json",
                "--sandbox",
                "--disable-slash-commands",
                "--settings",
                settings_json,
                "--json-schema",
                str(schema),
                "-p",
                prompt,
            ]
            run_cwd = work_dir

        proc = subprocess.run(cmd, cwd=run_cwd, stdin=subprocess.DEVNULL, capture_output=True, text=True, check=False)
        if proc.returncode != 0:
            detail = (proc.stderr or proc.stdout).strip()[:400]
            raise RuntimeError(f"agy exited with status {proc.returncode}: {detail}")
        return validate_review_payload(proc.stdout)


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    if sys.version_info >= (3, 14):
        parser.suggest_on_error = True
    parser.add_argument("--mode", choices=("code", "factcheck"), default="code")
    parser.add_argument("--agent", default=None, help="Reviewer agent name (defaults by mode)")
    parser.add_argument("--model", default="gemini-helium-medium", help="Model alias for agy --model")
    parser.add_argument("--timeout", default="20m", help="Value for agy --print-timeout")
    parser.add_argument("--schema", type=Path, default=DEFAULT_SCHEMA, help="Path to JSON schema file")
    parser.add_argument("--extract", type=Path, default=None, help="Sanitized extract file for --mode factcheck")
    parser.add_argument("--prompt", default=None, help="Override default review prompt")
    parser.add_argument("--skip-context-check", action="store_true", help="Skip dot context --check in code mode")
    args = parser.parse_args(argv)
    if args.agent is None:
        args.agent = "fmind-review-factcheck" if args.mode == "factcheck" else "fmind-review-code"
    try:
        verdict = run_review(args)
    except (OSError, TypeError, ValueError, RuntimeError, json.JSONDecodeError, subprocess.SubprocessError) as exc:
        sys.stderr.write(f"run_review: {exc}\n")
        return 1
    sys.stdout.write(json.dumps(verdict, indent=2) + "\n")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
