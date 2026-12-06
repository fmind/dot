# Copy to tests/acceptance/report_acceptance.py (add allurerc.yaml only when using --html).
"""Run acceptance specs, sanitize Allure metadata, scan with betterleaks, and export Markdown/HTML."""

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
_JSON_ATTACHMENT_SUFFIX = "-attachment.json"
_PYTEST_TIMEOUT_SECONDS = 600
_TOOL_TIMEOUT_SECONDS = 120
_PROBE_TIMEOUT_SECONDS = 15
_USAGE = (
    "usage: report_acceptance.py [--html] [--draft] [--output PATH] [-- PYTEST_ARGS...]\n\n"
    "Run acceptance specs, sanitize Allure metadata, scan with betterleaks, and export Markdown.\n"
    "Pass --html to also compile a single-file Allure 3 HTML report (requires pinned npm:allure).\n"
    "Pass --draft during spec-first authoring to allow all-@wip suites without implemented specs.\n"
)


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
        completed = subprocess.run(cmd, check=False, cwd=cwd, stdin=subprocess.DEVNULL, timeout=timeout)
    except subprocess.TimeoutExpired:
        sys.stderr.write(f"ERROR: command timed out after {timeout}s: {cmd[0]}\n")
        return 124
    return completed.returncode


def _tool_works(cmd: list[str]) -> bool:
    if shutil.which(cmd[0]) is None:
        return False
    try:
        completed = subprocess.run(
            cmd,
            check=False,
            stdin=subprocess.DEVNULL,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            timeout=_PROBE_TIMEOUT_SECONDS,
        )
    except OSError, subprocess.TimeoutExpired:
        return False
    return completed.returncode == 0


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


def _sanitize_parameters(node: dict[str, object]) -> None:
    raw_params = node.get("parameters")
    if isinstance(raw_params, list):
        cleaned: list[object] = []
        for param in raw_params:
            if not isinstance(param, dict):
                cleaned.append(param)
                continue
            mode = str(param.get("mode", "")).lower()
            if mode == "hidden":
                continue
            if mode == "masked":
                param = {**param, "value": "***"}
            cleaned.append(param)
        node["parameters"] = cleaned
    raw_steps = node.get("steps")
    if isinstance(raw_steps, list):
        for step in raw_steps:
            if isinstance(step, dict):
                _sanitize_parameters(step)


def sanitize_results(results_dir: Path, *, cwd: Path | None = None, home: Path | None = None) -> None:
    """Strip host labels, hidden/masked parameter secrets, and local paths from Allure results and attachments."""
    patterns = _path_patterns(cwd or Path.cwd(), home or Path.home())
    for path in sorted(results_dir.rglob("*")):
        if not path.is_file():
            continue
        if path.name.endswith(_METADATA_SUFFIXES):
            data = _scrub_value(json.loads(path.read_text(encoding="utf-8")), patterns)
            if path.name.endswith("-result.json") and isinstance(data, dict):
                if isinstance(data.get("labels"), list):
                    data["labels"] = [
                        label
                        for label in data["labels"]
                        if not (isinstance(label, dict) and label.get("name") == "host")
                    ]
                _sanitize_parameters(data)
            path.write_text(json.dumps(data), encoding="utf-8")
        elif path.name.endswith(_JSON_ATTACHMENT_SUFFIX):
            try:
                parsed = json.loads(path.read_text(encoding="utf-8"))
            except UnicodeDecodeError, json.JSONDecodeError:
                continue
            scrubbed = _scrub_value(parsed, patterns)
            if scrubbed != parsed:
                path.write_text(json.dumps(scrubbed, indent=2) + "\n", encoding="utf-8")
        elif path.name.endswith(_TEXT_ATTACHMENT_SUFFIXES):
            try:
                text = path.read_text(encoding="utf-8")
            except UnicodeDecodeError:
                continue
            path.write_text(_scrub_text(text, patterns), encoding="utf-8")


def _extract_steps(raw_steps: object) -> tuple[tuple[str, str], ...]:
    if not isinstance(raw_steps, list):
        return ()
    extracted: list[tuple[str, str]] = []
    for step in raw_steps:
        if not isinstance(step, dict):
            continue
        step_name = str(step.get("name", "")).strip()
        if step_name:
            extracted.append((str(step.get("status", "unknown")), step_name))
    return tuple(extracted)


def _extract_parameters(raw_params: object) -> tuple[tuple[str, str], ...]:
    if not isinstance(raw_params, list):
        return ()
    extracted: list[tuple[str, str]] = []
    for param in raw_params:
        if not isinstance(param, dict) or not param.get("name") or param.get("excluded"):
            continue
        mode = str(param.get("mode", "")).lower()
        if mode == "hidden":
            continue
        value = "***" if mode == "masked" else str(param.get("value", ""))
        extracted.append((str(param["name"]), value))
    return tuple(extracted)


def _extract_links(raw_links: object) -> tuple[tuple[str, str], ...]:
    if not isinstance(raw_links, list):
        return ()
    seen: set[tuple[str, str]] = set()
    extracted: list[tuple[str, str]] = []
    for link in raw_links:
        if not isinstance(link, dict):
            continue
        url = str(link.get("url") or "").strip()
        if not url:
            continue
        name = str(link.get("name") or url).strip()
        pair = (name, url)
        if pair not in seen:
            seen.add(pair)
            extracted.append(pair)
    return tuple(extracted)


def load_specs(results_dir: Path) -> list[SpecRecord]:
    """Load and deterministically sort normalized acceptance specs from Allure result JSON files."""
    specs: list[SpecRecord] = []
    for path in sorted(results_dir.glob("*-result.json")):
        data = json.loads(path.read_text(encoding="utf-8"))
        if not isinstance(data, dict):
            continue
        labels = [lbl for lbl in data.get("labels", []) if isinstance(lbl, dict)]
        feature = next(
            (str(lbl["value"]) for lbl in labels if lbl.get("name") == "feature" and lbl.get("value")), "General"
        )
        story = next((str(lbl["value"]) for lbl in labels if lbl.get("name") == "story" and lbl.get("value")), "")
        severity = next(
            (str(lbl["value"]).lower() for lbl in labels if lbl.get("name") == "severity" and lbl.get("value")), ""
        )
        tags = tuple(sorted({str(lbl["value"]) for lbl in labels if lbl.get("name") == "tag" and lbl.get("value")}))
        details = data.get("statusDetails") if isinstance(data.get("statusDetails"), dict) else {}
        first_msg = str(details.get("message", "")).strip().splitlines()[0] if details.get("message") else ""
        specs.append(
            SpecRecord(
                feature=feature,
                story=story,
                name=str(data.get("name") or data.get("fullName") or path.stem),
                status=str(data.get("status", "unknown")),
                severity=severity,
                tags=tags,
                links=_extract_links(data.get("links")),
                description=str(data.get("description") or "").strip(),
                parameters=_extract_parameters(data.get("parameters")),
                steps=_extract_steps(data.get("steps")),
                message=first_msg,
            )
        )
    return sorted(specs, key=lambda item: (item.feature, item.story, item.name, item.parameters))


def _format_badges(spec: SpecRecord) -> str:
    badges = [*(f"@{tag}" for tag in spec.tags)]
    if spec.severity and spec.severity != "normal":
        badges.append(f"severity: {spec.severity}")
    return f" ({', '.join(badges)})" if badges else ""


def _format_link(name: str, url: str) -> str:
    if url.startswith(("http://", "https://")):
        return f"[{name}]({url})"
    return f"{name} ({url})" if name != url else url


def render_markdown(specs: list[SpecRecord]) -> str:
    """Render deterministic Markdown acceptance specification from normalized Allure result records."""
    counts = {
        status: sum(1 for spec in specs if spec.status == status)
        for status in ("passed", "failed", "broken", "skipped")
    }
    lines = [
        "# Acceptance Specification",
        "",
        (
            f"Total: {len(specs)} | Passed: {counts['passed']} | Failed: {counts['failed']} "
            f"| Broken: {counts['broken']} | Skipped: {counts['skipped']}"
        ),
    ]
    current_feature: str | None = None
    current_story: str | None = None
    for spec in specs:
        if spec.feature != current_feature:
            lines.extend(["", f"## {spec.feature}"])
            current_feature = spec.feature
            current_story = None
        if spec.story and spec.story != current_story:
            lines.extend(["", f"### {spec.story}"])
            current_story = spec.story
        heading_level = "####" if spec.story else "###"
        lines.extend(["", f"{heading_level} [{spec.status.upper()}] {spec.name}{_format_badges(spec)}"])
        if spec.description:
            lines.extend(["", spec.description])
        if spec.links:
            link_text = ", ".join(_format_link(name, url) for name, url in spec.links)
            lines.extend(["", f"Links: {link_text}"])
        if spec.parameters:
            param_text = ", ".join(f"`{key}={value}`" for key, value in spec.parameters)
            lines.extend(["", f"Parameters: {param_text}"])
        if spec.steps:
            lines.append("")
            lines.extend(f"- [{step_status}] {step_name}" for step_status, step_name in spec.steps)
        if spec.message and spec.status in ("failed", "broken", "skipped"):
            label = "Reason" if spec.status == "skipped" else "Error"
            lines.extend(["", f"{label}: {spec.message}"])
    return "\n".join(lines) + "\n"


def _check_quality_gate(specs: list[SpecRecord], *, draft: bool) -> int:
    implemented = [spec for spec in specs if "wip" not in spec.tags]
    failing = [spec for spec in implemented if spec.status in ("failed", "broken")]
    if failing:
        sys.stderr.write(f"ERROR: {len(failing)} implemented acceptance spec(s) failed or broke.\n")
        return 1
    if not draft and not implemented:
        sys.stderr.write(
            "ERROR: zero implemented (non-@wip) acceptance specs ran; pass --draft for spec-first previews.\n"
        )
        return 1
    return 0


def _parse_args(argv: list[str]) -> tuple[bool, bool, Path, list[str]] | int:
    build_html = False
    draft = False
    md_output = Path(".cache/acceptance-spec.md")
    pytest_args: list[str] = []
    idx = 0
    while idx < len(argv):
        arg = argv[idx]
        if arg == "--":
            pytest_args.extend(argv[idx + 1 :])
            break
        if arg in ("-h", "--help"):
            sys.stdout.write(_USAGE)
            return 0
        if arg == "--html":
            build_html = True
        elif arg == "--draft":
            draft = True
        elif arg == "--output":
            if idx + 1 >= len(argv):
                sys.stderr.write("ERROR: --output requires a file path.\n")
                return 2
            idx += 1
            md_output = Path(argv[idx])
        elif arg.startswith("--output="):
            value = arg.split("=", 1)[1]
            if not value:
                sys.stderr.write("ERROR: --output requires a non-empty file path.\n")
                return 2
            md_output = Path(value)
        else:
            pytest_args.append(arg)
        idx += 1
    return build_html, draft, md_output, pytest_args


def _build_html_report(results_dir: Path, report_dir: Path, *, draft: bool) -> int:
    if not draft and Path("allurerc.yaml").is_file():
        qg_rc = _exit_code(
            _run_step(["allure", "generate", str(results_dir), "--clean"], timeout=_TOOL_TIMEOUT_SECONDS)
        )
        log_rc = _exit_code(
            _run_step(
                ["allure", "log", str(results_dir), "--group-by", "feature", "--all-quality-gate-results"],
                timeout=_TOOL_TIMEOUT_SECONDS,
            )
        )
        return qg_rc or log_rc
    gen_rc = _exit_code(
        _run_step(
            [
                "allure",
                "awesome",
                str(results_dir),
                "--single-file",
                "--group-by",
                "feature,story",
                "--hide-labels",
                "host",
                "--hide-labels",
                "thread",
                "--hide-labels",
                "framework",
                "--hide-labels",
                "language",
                "--hide-labels",
                "package",
                "--output",
                str(report_dir),
            ],
            timeout=_TOOL_TIMEOUT_SECONDS,
        )
    )
    log_rc = _exit_code(
        _run_step(
            ["allure", "log", str(results_dir), "--group-by", "feature", "--no-quality-gate-results"],
            timeout=_TOOL_TIMEOUT_SECONDS,
        )
    )
    return gen_rc or log_rc


def main(argv: list[str] | None = None) -> int:
    parsed = _parse_args(sys.argv[1:] if argv is None else argv)
    if isinstance(parsed, int):
        return parsed
    build_html, draft, md_output, pytest_args = parsed

    required_tools: list[tuple[list[str], str]] = [(["betterleaks", "version"], "install betterleaks via mise")]
    if build_html:
        required_tools.append((["allure", "--version"], "pin npm:allure in mise.toml"))
    for cmd, hint in required_tools:
        if not _tool_works(cmd):
            sys.stderr.write(f"ERROR: '{cmd[0]}' CLI is unavailable or misconfigured; {hint} and retry.\n")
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
        "tests/acceptance",
        f"--alluredir={results_dir}",
    ]
    pytest_rc = _run_step([*pytest_cmd, *pytest_args], timeout=_PYTEST_TIMEOUT_SECONDS)
    if pytest_rc not in (0, 1):
        return _exit_code(pytest_rc)

    sanitize_results(results_dir)
    # Run inside results_dir so repo-level `.cache/` allowlists in .betterleaks.toml cannot skip scanning results.
    leaks_cmd = ["betterleaks", "dir", ".", "--redact=100", "--no-banner"]
    config_file = Path(".betterleaks.toml")
    if config_file.is_file():
        leaks_cmd.extend(["--config", str(config_file.resolve())])
    if leaks_rc := _exit_code(_run_step(leaks_cmd, timeout=_TOOL_TIMEOUT_SECONDS, cwd=results_dir)):
        return leaks_rc

    specs = load_specs(results_dir)
    md_output.parent.mkdir(parents=True, exist_ok=True)
    md_output.write_text(render_markdown(specs), encoding="utf-8")

    gate_rc = _check_quality_gate(specs, draft=draft)
    html_rc = _build_html_report(results_dir, report_dir, draft=draft) if build_html else 0
    return gate_rc or html_rc


if __name__ == "__main__":
    raise SystemExit(main())
