# Copy to tests/acceptance/report_acceptance.py (add allurerc.yaml only when using --html).
"""Run acceptance specs, sanitize Allure metadata, scan with betterleaks, and export Markdown/HTML."""

import argparse
import json
import os
import re
import shutil
import subprocess
import sys
from dataclasses import dataclass
from pathlib import Path

_METADATA_SUFFIXES = ("-result.json", "-container.json")
_TEXT_ATTACHMENT_SUFFIXES = (
    "-attachment.txt",
    "-attachment.log",
    "-attachment.md",
    "-attachment.csv",
    "-attachment.yaml",
    "-attachment.yml",
)
_PYTEST_TIMEOUT, _TOOL_TIMEOUT = 600, 120


@dataclass(frozen=True)
class SpecRecord:
    """Normalized acceptance spec extracted from one Allure result JSON file."""

    feature: str
    story: str
    name: str
    status: str
    severity: str
    tags: tuple[str, ...]
    links: tuple[tuple[str, str], ...]
    description: str
    parameters: tuple[tuple[str, str], ...]
    steps: tuple[tuple[str, str], ...]
    message: str


def _exit_code(returncode: int) -> int:
    return 128 - returncode if returncode < 0 else returncode


def _run_step(cmd: list[str], *, timeout: int, cwd: Path | None = None) -> int:
    try:
        return subprocess.run(cmd, check=False, cwd=cwd, stdin=subprocess.DEVNULL, timeout=timeout).returncode
    except subprocess.TimeoutExpired:
        sys.stderr.write(f"ERROR: command timed out after {timeout}s: {cmd[0]}\n")
        return 124


def _path_patterns(cwd: Path, home: Path) -> list[tuple[re.Pattern[str], str]]:
    resolved_cwd = cwd.resolve()
    cwd_forms = [cwd, resolved_cwd]
    if (pwd := os.environ.get("PWD")) and Path(pwd).is_absolute() and Path(pwd).resolve() == resolved_cwd:
        cwd_forms.append(Path(pwd))
    candidates: dict[str, tuple[str, str]] = {}
    for path, pref, bare in (*((p, "", ".") for p in cwd_forms), (home, "~/", "~"), (home.resolve(), "~/", "~")):
        if raw := str(path).rstrip("/"):
            candidates.setdefault(raw, (pref, bare))
    return [
        pair
        for raw, (pref, bare) in sorted(candidates.items(), key=lambda it: len(it[0]), reverse=True)
        for pair in (
            (re.compile(re.escape(f"{raw}/")), pref),
            (re.compile(rf"{re.escape(raw)}(?=$|[^A-Za-z0-9._/-])"), bare),
        )
    ]


def _scrub(value: object, patterns: list[tuple[re.Pattern[str], str]]) -> object:
    if isinstance(value, dict):
        return {k: _scrub(v, patterns) for k, v in value.items()}
    if isinstance(value, list):
        return [_scrub(v, patterns) for v in value]
    if isinstance(value, str):
        for pat, repl in patterns:
            value = pat.sub(repl, value)
    return value


def _sanitize_parameters(node: dict[str, object]) -> None:
    if isinstance(raw := node.get("parameters"), list):
        node["parameters"] = [
            ({**p, "value": "***"} if str(p.get("mode", "")).lower() == "masked" else p) if isinstance(p, dict) else p
            for p in raw
            if not (isinstance(p, dict) and str(p.get("mode", "")).lower() == "hidden")
        ]
    if isinstance(steps := node.get("steps"), list):
        for step in steps:
            if isinstance(step, dict):
                _sanitize_parameters(step)


def sanitize_results(results_dir: Path, *, cwd: Path | None = None, home: Path | None = None) -> None:
    """Strip host labels, hidden/masked parameter secrets, and local paths from Allure results."""
    patterns = _path_patterns(cwd or Path.cwd(), home or Path.home())
    for path in sorted(results_dir.rglob("*")):
        if not path.is_file():
            continue
        if path.name.endswith((*_METADATA_SUFFIXES, "-attachment.json")):
            try:
                parsed = json.loads(path.read_text(encoding="utf-8"))
            except UnicodeDecodeError, json.JSONDecodeError:
                if path.name.endswith("-attachment.json"):
                    continue
                raise
            data = _scrub(parsed, patterns)
            if path.name.endswith("-result.json") and isinstance(data, dict):
                if isinstance(data.get("labels"), list):
                    data["labels"] = [
                        lb for lb in data["labels"] if not (isinstance(lb, dict) and lb.get("name") == "host")
                    ]
                _sanitize_parameters(data)
            if path.name.endswith(_METADATA_SUFFIXES):
                path.write_text(json.dumps(data), encoding="utf-8")
            elif data != parsed:
                path.write_text(json.dumps(data, indent=2) + "\n", encoding="utf-8")
        elif path.name.endswith(_TEXT_ATTACHMENT_SUFFIXES):
            try:
                text = path.read_text(encoding="utf-8")
            except UnicodeDecodeError:
                continue
            path.write_text(str(_scrub(text, patterns)), encoding="utf-8")


def load_specs(results_dir: Path) -> list[SpecRecord]:
    """Load and deterministically sort normalized acceptance specs from Allure result JSON files."""
    specs: list[SpecRecord] = []
    for path in sorted(results_dir.glob("*-result.json")):
        data = json.loads(path.read_text(encoding="utf-8"))
        if not isinstance(data, dict):
            continue
        labels = [lb for lb in data.get("labels", []) if isinstance(lb, dict)]
        feature = next(
            (str(lb["value"]) for lb in labels if lb.get("name") == "feature" and lb.get("value")), "General"
        )
        story = next((str(lb["value"]) for lb in labels if lb.get("name") == "story" and lb.get("value")), "")
        severity = next(
            (str(lb["value"]).lower() for lb in labels if lb.get("name") == "severity" and lb.get("value")), ""
        )
        tags = tuple(sorted({str(lb["value"]) for lb in labels if lb.get("name") == "tag" and lb.get("value")}))
        details = data.get("statusDetails") if isinstance(data.get("statusDetails"), dict) else {}
        first_msg = str(details.get("message", "")).strip().splitlines()[0] if details.get("message") else ""
        links = tuple(
            dict.fromkeys(
                (str(lk.get("name") or url).strip(), url)
                for lk in (data.get("links") if isinstance(data.get("links"), list) else [])
                if isinstance(lk, dict) and (url := str(lk.get("url") or "").strip())
            )
        )
        params = tuple(
            (str(p["name"]), "***" if str(p.get("mode", "")).lower() == "masked" else str(p.get("value", "")))
            for p in (data.get("parameters") if isinstance(data.get("parameters"), list) else [])
            if isinstance(p, dict)
            and p.get("name")
            and not p.get("excluded")
            and str(p.get("mode", "")).lower() != "hidden"
        )
        steps = tuple(
            (str(s.get("status", "unknown")), name)
            for s in (data.get("steps") if isinstance(data.get("steps"), list) else [])
            if isinstance(s, dict) and (name := str(s.get("name", "")).strip())
        )
        specs.append(
            SpecRecord(
                feature=feature,
                story=story,
                name=str(data.get("name") or data.get("fullName") or path.stem),
                status=str(data.get("status", "unknown")),
                severity=severity,
                tags=tags,
                links=links,
                description=str(data.get("description") or "").strip(),
                parameters=params,
                steps=steps,
                message=first_msg,
            )
        )
    return sorted(specs, key=lambda item: (item.feature, item.story, item.name, item.parameters))


def render_markdown(specs: list[SpecRecord]) -> str:
    """Render deterministic Markdown acceptance specification from normalized Allure records."""
    counts = {st: sum(1 for s in specs if s.status == st) for st in ("passed", "failed", "broken", "skipped")}
    lines = [
        "# Acceptance Specification",
        "",
        f"Total: {len(specs)} | Passed: {counts['passed']} | Failed: {counts['failed']} | Broken: {counts['broken']} | Skipped: {counts['skipped']}",
    ]
    cur_feat: str | None = None
    cur_story: str | None = None
    for spec in specs:
        if spec.feature != cur_feat:
            lines.extend(["", f"## {spec.feature}"])
            cur_feat, cur_story = spec.feature, None
        if spec.story and spec.story != cur_story:
            lines.extend(["", f"### {spec.story}"])
            cur_story = spec.story
        badges = [
            *(f"@{t}" for t in spec.tags),
            *([f"severity: {spec.severity}"] if spec.severity and spec.severity != "normal" else []),
        ]
        badge_str = f" ({', '.join(badges)})" if badges else ""
        lines.extend(["", f"{'####' if spec.story else '###'} [{spec.status.upper()}] {spec.name}{badge_str}"])
        if spec.description:
            lines.extend(["", spec.description])
        if spec.links:
            link_text = ", ".join(
                f"[{n}]({u})" if u.startswith(("http://", "https://")) else (f"{n} ({u})" if n != u else u)
                for n, u in spec.links
            )
            lines.extend(["", f"Links: {link_text}"])
        if spec.parameters:
            lines.extend(["", "Parameters: " + ", ".join(f"`{k}={v}`" for k, v in spec.parameters)])
        if spec.steps:
            lines.extend(["", *(f"- [{st}] {nm}" for st, nm in spec.steps)])
        if spec.message and spec.status in ("failed", "broken", "skipped"):
            lines.extend(["", f"{'Reason' if spec.status == 'skipped' else 'Error'}: {spec.message}"])
    return "\n".join(lines) + "\n"


def _build_html_report(results_dir: Path, report_dir: Path, *, draft: bool) -> int:
    if not draft and Path("allurerc.yaml").is_file():
        qg_rc = _exit_code(_run_step(["allure", "generate", str(results_dir), "--clean"], timeout=_TOOL_TIMEOUT))
        log_rc = _exit_code(
            _run_step(
                ["allure", "log", str(results_dir), "--group-by", "feature", "--all-quality-gate-results"],
                timeout=_TOOL_TIMEOUT,
            )
        )
        return qg_rc or log_rc
    hide = [a for lbl in ("host", "thread", "framework", "language", "package") for a in ("--hide-labels", lbl)]
    gen = _exit_code(
        _run_step(
            [
                "allure",
                "awesome",
                str(results_dir),
                "--single-file",
                "--group-by",
                "feature,story",
                *hide,
                "--output",
                str(report_dir),
            ],
            timeout=_TOOL_TIMEOUT,
        )
    )
    log = _exit_code(
        _run_step(
            ["allure", "log", str(results_dir), "--group-by", "feature", "--no-quality-gate-results"],
            timeout=_TOOL_TIMEOUT,
        )
    )
    return gen or log


def _check_quality_gate(specs: list[SpecRecord], *, draft: bool) -> int:
    implemented = [s for s in specs if "wip" not in s.tags]
    failing = [s for s in implemented if s.status in ("failed", "broken")]
    if failing:
        sys.stderr.write(f"ERROR: {len(failing)} implemented acceptance spec(s) failed or broke.\n")
        return 1
    if not draft and not implemented:
        sys.stderr.write(
            "ERROR: zero implemented (non-@wip) acceptance specs ran; pass --draft for spec-first previews.\n"
        )
        return 1
    return 0


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(
        prog="report_acceptance.py", description=__doc__, allow_abbrev=False, suggest_on_error=True
    )
    parser.add_argument("--html", action="store_true", help="Compile single-file Allure 3 HTML report.")
    parser.add_argument("--draft", action="store_true", help="Allow all-@wip suites during spec-first authoring.")
    parser.add_argument("--output", default=".cache/acceptance-spec.md", help="Markdown output path.")
    try:
        ns, pytest_args = parser.parse_known_args(sys.argv[1:] if argv is None else argv)
    except SystemExit as exc:
        return int(exc.code) if isinstance(exc.code, int) else 2
    if not ns.output:
        sys.stderr.write("ERROR: --output requires a non-empty file path.\n")
        return 2
    pytest_args = pytest_args[1:] if pytest_args[:1] == ["--"] else pytest_args

    required = [("betterleaks", "install betterleaks via mise")]
    if ns.html:
        required.append(("allure", "pin npm:allure in mise.toml"))
    for tool, hint in required:
        if shutil.which(tool) is None:
            sys.stderr.write(f"ERROR: '{tool}' CLI is unavailable or misconfigured; {hint} and retry.\n")
            return 1

    results_dir, report_dir = Path(".cache/allure-results"), Path(".cache/allure-report")
    for directory in (results_dir, report_dir):
        if directory.exists():
            shutil.rmtree(directory)
    results_dir.parent.mkdir(parents=True, exist_ok=True)

    pytest_rc = _run_step(
        [
            "uv",
            "run",
            "--locked",
            "pytest",
            "-q",
            "--tb=line",
            "--allure-no-capture",
            "tests/acceptance",
            f"--alluredir={results_dir}",
            *pytest_args,
        ],
        timeout=_PYTEST_TIMEOUT,
    )
    if pytest_rc not in (0, 1):
        return _exit_code(pytest_rc)

    sanitize_results(results_dir)
    leaks_cmd = ["betterleaks", "dir", ".", "--redact=100", "--no-banner"]
    if (cfg := Path(".betterleaks.toml")).is_file():
        leaks_cmd.extend(["--config", str(cfg.resolve())])
    if leaks_rc := _exit_code(_run_step(leaks_cmd, timeout=_TOOL_TIMEOUT, cwd=results_dir)):
        return leaks_rc

    specs = load_specs(results_dir)
    md_output = Path(ns.output)
    md_output.parent.mkdir(parents=True, exist_ok=True)
    md_output.write_text(render_markdown(specs), encoding="utf-8")

    gate_rc = _check_quality_gate(specs, draft=ns.draft)
    html_rc = _build_html_report(results_dir, report_dir, draft=ns.draft) if ns.html else 0
    return gate_rc or html_rc


if __name__ == "__main__":
    raise SystemExit(main())
