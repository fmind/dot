# Copy to tests/bdd/report_bdd.py alongside allurerc.yaml and tests/bdd/conftest.py.
"""Run BDD specs, sanitize Allure 3 metadata, scan with betterleaks, and enforce Quality Gates."""

from __future__ import annotations

import json
import os
import re
import shutil
import subprocess
import sys
from pathlib import Path

_METADATA_SUFFIXES = ("-result.json", "-container.json")
_TEXT_ATTACHMENT_SUFFIXES = ("-attachment.txt", "-attachment.log")
_PYTEST_TIMEOUT_SECONDS = 600
_TOOL_TIMEOUT_SECONDS = 120


def _exit_code(returncode: int) -> int:
    return 128 - returncode if returncode < 0 else returncode


def _run_step(cmd: list[str], *, timeout: int) -> int:
    try:
        completed = subprocess.run(cmd, check=False, stdin=subprocess.DEVNULL, timeout=timeout)
    except subprocess.TimeoutExpired:
        sys.stderr.write(f"ERROR: command timed out after {timeout}s: {cmd[0]}\n")
        return 124
    return completed.returncode


def _path_patterns(cwd: Path, home: Path) -> list[tuple[re.Pattern[str], str]]:
    resolved_cwd = cwd.resolve()
    cwd_forms = [cwd, resolved_cwd]
    if (pwd := os.environ.get("PWD")) and Path(pwd).is_absolute():
        pwd_path = Path(pwd)
        if pwd_path.resolve() == resolved_cwd:
            cwd_forms.append(pwd_path)

    candidates: dict[str, tuple[str, str]] = {}
    for path, prefix_repl, bare_repl in (
        *((p, "", ".") for p in cwd_forms),
        (home, "~/", "~"),
        (home.resolve(), "~/", "~"),
    ):
        raw = str(path).rstrip("/")
        if raw:
            candidates.setdefault(raw, (prefix_repl, bare_repl))

    patterns: list[tuple[re.Pattern[str], str]] = []
    for raw, (prefix_repl, bare_repl) in sorted(candidates.items(), key=lambda item: len(item[0]), reverse=True):
        patterns.append((re.compile(re.escape(f"{raw}/")), prefix_repl))
        patterns.append((re.compile(rf"{re.escape(raw)}(?=$|[^A-Za-z0-9._/-])"), bare_repl))
    return patterns


def _scrub_text(text: str, patterns: list[tuple[re.Pattern[str], str]]) -> str:
    for pattern, replacement in patterns:
        text = pattern.sub(replacement, text)
    return text


def _scrub_value(value: object, patterns: list[tuple[re.Pattern[str], str]]) -> object:
    if isinstance(value, dict):
        return {key: _scrub_value(item, patterns) for key, item in value.items()}
    if isinstance(value, list):
        return [_scrub_value(item, patterns) for item in value]
    if isinstance(value, str):
        return _scrub_text(value, patterns)
    return value


def sanitize_results(results_dir: Path, *, cwd: Path | None = None, home: Path | None = None) -> None:
    """Strip host labels and local filesystem paths without touching JSON/binary attachments."""
    patterns = _path_patterns(cwd or Path.cwd(), home or Path.home())
    for path in sorted(results_dir.rglob("*")):
        if not path.is_file():
            continue
        if path.name.endswith(_METADATA_SUFFIXES):
            data = _scrub_value(json.loads(path.read_text(encoding="utf-8")), patterns)
            if path.name.endswith("-result.json") and isinstance(data, dict) and isinstance(data.get("labels"), list):
                data["labels"] = [
                    label for label in data["labels"] if not (isinstance(label, dict) and label.get("name") == "host")
                ]
            path.write_text(json.dumps(data), encoding="utf-8")
        elif path.name.endswith(_TEXT_ATTACHMENT_SUFFIXES):
            try:
                text = path.read_text(encoding="utf-8")
            except UnicodeDecodeError:
                continue
            path.write_text(_scrub_text(text, patterns), encoding="utf-8")


def main(argv: list[str] | None = None) -> int:
    extra_args = sys.argv[1:] if argv is None else argv
    before_sep = extra_args[: extra_args.index("--")] if "--" in extra_args else extra_args
    if "-h" in before_sep or "--help" in before_sep:
        sys.stdout.write(
            "usage: report_bdd.py [PYTEST_ARGS...]\n\n"
            "Run BDD specs, sanitize Allure 3 metadata, scan with betterleaks, and enforce Quality Gates.\n"
        )
        return 0
    for tool, hint in (
        ("allure", "install npm:allure via mise"),
        ("betterleaks", "install betterleaks via mise"),
    ):
        if shutil.which(tool) is None:
            sys.stderr.write(f"ERROR: '{tool}' CLI not found on PATH; {hint} and retry.\n")
            return 1

    results_dir = Path(".cache/allure-results")
    report_dir = Path(".cache/allure-report")
    for directory in (results_dir, report_dir):
        if directory.exists():
            shutil.rmtree(directory)
    results_dir.parent.mkdir(parents=True, exist_ok=True)

    pytest_cmd = [
        "uv",
        "run",
        "--locked",
        "pytest",
        "-q",
        "--tb=line",
        "--allure-no-capture",
        "tests/bdd",
        f"--alluredir={results_dir}",
    ]
    pytest_rc = _run_step([*pytest_cmd, *extra_args], timeout=_PYTEST_TIMEOUT_SECONDS)
    if pytest_rc not in (0, 1):
        return _exit_code(pytest_rc)

    sanitize_results(results_dir)
    leaks_cmd = ["betterleaks", "dir", str(results_dir), "--redact=100", "--no-banner"]
    if Path(".betterleaks.toml").is_file():
        leaks_cmd.extend(["--config", ".betterleaks.toml"])
    if leaks_rc := _exit_code(_run_step(leaks_cmd, timeout=_TOOL_TIMEOUT_SECONDS)):
        return leaks_rc

    qg_rc = _exit_code(_run_step(["allure", "generate", str(results_dir), "--clean"], timeout=_TOOL_TIMEOUT_SECONDS))
    log_rc = _exit_code(
        _run_step(
            ["allure", "log", str(results_dir), "--group-by", "feature", "--all-quality-gate-results"],
            timeout=_TOOL_TIMEOUT_SECONDS,
        )
    )
    return qg_rc or log_rc


if __name__ == "__main__":
    raise SystemExit(main())
