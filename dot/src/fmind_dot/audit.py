"""Lean, advisory-first repository audit for agent-layer duplicates and governance drift."""

from __future__ import annotations

import argparse
import re
import tomllib
from collections.abc import Sequence
from dataclasses import asdict, dataclass
from pathlib import Path
from typing import IO, Any, Literal

import yaml

from fmind_dot.config import AUDIT_AGENTS_WARN_TOKENS, AUDIT_PROFILES, AuditProfile
from fmind_dot.context_discovery import (
    MAX_INPUT_BYTES,
    dedupe_entries,
    duplicate_entries,
    duplicate_subagents,
    estimated_tokens,
    scope_entries,
)
from fmind_dot.errors import DotError
from fmind_dot.process import Runner, run_parallel
from fmind_dot.reporting import display_path, style, use_color, write_json, write_table
from fmind_dot.state import State

Severity = Literal["fail", "warn"]

_WORKFLOWS_WARN_COUNT = 3
_HOST_DUPLICATES = ("CLAUDE.md", "CLAUDE.local.md", "GEMINI.md", ".cursorrules", ".claude/skills")
_COMMUNITY_BOILERPLATE = (
    "CONTRIBUTING.md",
    "GOVERNANCE.md",
    "CODE_OF_CONDUCT.md",
    ".github/CONTRIBUTING.md",
    ".github/GOVERNANCE.md",
    ".github/CODE_OF_CONDUCT.md",
    ".github/FUNDING.yml",
    ".github/PULL_REQUEST_TEMPLATE.md",
    ".github/ISSUE_TEMPLATE",
)
_SCOPED_SECURITY_RE = re.compile(r"^##\s+(?:scope|release|data|accepted|boundaries)\b", re.IGNORECASE | re.MULTILINE)
_EMOJI_RE = re.compile(r"[\U0001F300-\U0001FAFF\u2600-\u27BF\u23E9-\u23FA\u2B50\u2B55]")
_DOT_GITHUB_URL_RE = re.compile(r"[:/]\.github(?:\.git)?/?$", re.IGNORECASE)
_RETIRED_MISE_CI_RE = re.compile(r"uses:\s*['\"]?fmind/\.github/\.github/workflows/mise-ci\.ya?ml(?:@|\b)")
_STALE_DOT_GITHUB_RE = re.compile(
    r"uses:\s*['\"]?fmind/\.github/[^\s'\"]+@(?:v1\.\d+(?:\.\d+)?\b|[0-9a-f]{40}\s*#\s*v1\.\d+(?:\.\d+)?\b)"
)

__all__ = ["AUDIT_PROFILES", "AuditFinding", "RepoAudit", "audit_paths", "audit_repository"]


@dataclass(frozen=True, slots=True)
class AuditFinding:
    severity: Severity
    code: str
    path: str
    message: str


@dataclass(frozen=True, slots=True)
class RepoAudit:
    name: str
    path: str
    status: Literal["pass", "warn", "fail"]
    agents_tokens: int | None
    workflows: int
    findings: list[AuditFinding]

    def to_dict(self) -> dict[str, Any]:
        return {
            "name": self.name,
            "path": self.path,
            "status": self.status,
            "agents_tokens": self.agents_tokens,
            "workflows": self.workflows,
            "findings": [asdict(f) for f in self.findings],
        }


def _read_bounded_utf8(path: Path) -> tuple[bool, str | None, str | None]:
    if not path.exists(follow_symlinks=False):
        return False, None, None
    if path.is_symlink() or not path.is_file():
        return True, None, "symlink or non-regular file"
    try:
        with path.open("rb") as stream:
            raw = stream.read(MAX_INPUT_BYTES + 1)
        if len(raw) > MAX_INPUT_BYTES:
            return True, None, f"exceeds {MAX_INPUT_BYTES} bytes"
        return True, raw.decode("utf-8"), None
    except (OSError, UnicodeError) as error:
        return True, None, str(error)


def _load_toml(repo: Path, rel: str, code: str, findings: list[AuditFinding]) -> dict[str, Any] | None:
    present, text, error = _read_bounded_utf8(repo / rel)
    if not present:
        return None
    if text is None:
        findings.append(AuditFinding("fail", code, rel, f"cannot read UTF-8 ({error})"))
        return None
    try:
        return tomllib.loads(text)
    except tomllib.TOMLDecodeError as parse_error:
        findings.append(AuditFinding("fail", code, rel, f"invalid TOML ({parse_error})"))
        return None


def _resolve_dir(path: Path) -> tuple[Path, Path]:
    try:
        expanded = path.expanduser()
        resolved = expanded.resolve()
    except (OSError, RuntimeError) as error:
        raise DotError(f"invalid path {path}: {error}") from error
    if not resolved.is_dir():
        raise DotError(f"directory does not exist: {path}")
    return expanded, resolved


def _check_agent_duplicates(repo: Path, findings: list[AuditFinding], *, global_root: Path | None = None) -> None:
    try:
        root = (global_root or Path("~/.agents")).expanduser().resolve()
        combined = dedupe_entries(
            [
                *scope_entries(None, root / "skills", root / "supagents", "global"),
                *scope_entries(None, repo / ".agents/skills", repo / ".agents/supagents", "local"),
            ]
        )
        dup_skills = duplicate_entries(combined, "skill")
        dup_subagents = duplicate_subagents(repo, combined)
    except (DotError, OSError, RuntimeError) as error:
        findings.append(AuditFinding("fail", "context-unreadable", ".agents", str(error)))
        return
    findings.extend(
        AuditFinding("fail", "dup-skill", ".agents/skills", f"duplicate skill {dup['name']!r} across global and local")
        for dup in dup_skills
    )
    findings.extend(
        AuditFinding("fail", "dup-subagent", ".agents/supagents", f"duplicate subagent {dup['name']!r}")
        for dup in dup_subagents
    )


def _check_toml_files(repo: Path, findings: list[AuditFinding]) -> None:
    if (cliff := _load_toml(repo, "cliff.toml", "cliff-invalid", findings)) is not None:
        git_cfg = cliff.get("git")
        if git_cfg is not None and not isinstance(git_cfg, dict):
            findings.append(AuditFinding("fail", "cliff-invalid", "cliff.toml", "[git] must be a TOML table"))
        elif (
            isinstance(git_cfg, dict)
            and isinstance(parsers := git_cfg.get("commit_parsers", []), list)
            and any(isinstance(p, dict) and _EMOJI_RE.search(str(p.get("group", ""))) for p in parsers)
        ):
            findings.append(AuditFinding("warn", "cliff-emoji", "cliff.toml", "commit_parsers group contains emoji"))
    if (mise := _load_toml(repo, "mise.toml", "mise-invalid", findings)) is not None:
        settings = mise.get("settings")
        tool_config = mise.get("tool_config")
        if settings is not None and not isinstance(settings, dict):
            findings.append(AuditFinding("fail", "mise-invalid", "mise.toml", "[settings] must be a TOML table"))
        if tool_config is not None and not isinstance(tool_config, dict):
            findings.append(AuditFinding("fail", "mise-invalid", "mise.toml", "[tool_config] must be a TOML table"))
        if isinstance(settings, dict) and settings.get("lockfile") is True:
            if not (repo / "mise.lock").is_file():
                findings.append(AuditFinding("warn", "mise-lock", "mise.toml", "lockfile = true without mise.lock"))
            elif not (isinstance(tool_config, dict) and tool_config.get("locked") is True):
                findings.append(
                    AuditFinding(
                        "warn",
                        "mise-unlocked",
                        "mise.toml",
                        "mise.lock present without [tool_config] locked = true",
                    )
                )


def _is_dot_github_repo(resolved: Path, name: str) -> bool:
    if name == ".github":
        return True
    present, text, _ = _read_bounded_utf8(resolved / ".git/config")
    if not present or text is None:
        return False
    in_origin = False
    for raw_line in text.splitlines():
        line = raw_line.strip()
        if line.startswith("[") and line.endswith("]"):
            in_origin = line.lower() == '[remote "origin"]'
            continue
        if in_origin and "=" in line:
            key, value = (part.strip() for part in line.split("=", 1))
            if key.lower() == "url":
                return _DOT_GITHUB_URL_RE.search(value) is not None
    return False


def _is_reusable_only_workflow_text(text: str) -> bool:
    try:
        doc = yaml.safe_load(text)
    except yaml.YAMLError:
        return False
    if not isinstance(doc, dict):
        return False
    # PyYAML parses unquoted YAML 1.1 `on:` keys as boolean True.
    triggers = doc["on"] if "on" in doc else doc.get(True)
    if triggers == "workflow_call":
        return True
    if isinstance(triggers, list):
        return triggers == ["workflow_call"]
    if isinstance(triggers, dict):
        return set(triggers) == {"workflow_call"}
    return False


def _check_fmind_workflow_refs(rel: str, text: str, findings: list[AuditFinding]) -> None:
    if _RETIRED_MISE_CI_RE.search(text):
        findings.append(
            AuditFinding(
                "warn",
                "retired-mise-ci",
                rel,
                "retired fmind/.github mise-ci.yml; call actions/setup-mise@v2.0.0 directly",
            )
        )
    if _STALE_DOT_GITHUB_RE.search(text):
        findings.append(
            AuditFinding("warn", "stale-dot-github", rel, "outdated fmind/.github v1 ref; upgrade to v2.0.0")
        )


def _check_community_and_workflows(resolved: Path, findings: list[AuditFinding], *, check_fmind_repo: bool) -> int:
    if check_fmind_repo:
        findings.extend(
            AuditFinding("warn", "boilerplate", rel, "per-repo community file; inherit from <owner>/.github")
            for rel in _COMMUNITY_BOILERPLATE
            if (resolved / rel).exists(follow_symlinks=False)
        )
        sec_present, sec_text, sec_err = _read_bounded_utf8(resolved / "SECURITY.md")
        if sec_present and sec_text is None:
            findings.append(
                AuditFinding("fail", "security-unreadable", "SECURITY.md", f"cannot read UTF-8 ({sec_err})")
            )
        elif sec_present and sec_text is not None and _SCOPED_SECURITY_RE.search(sec_text) is None:
            findings.append(
                AuditFinding(
                    "warn",
                    "generic-security",
                    "SECURITY.md",
                    "generic SECURITY.md without repo-specific scope; rely on <owner>/.github",
                )
            )
        if (resolved / ".github/actions/setup-mise/action.yml").is_file():
            msg = "local setup-mise copy; fmind/* repos can reuse fmind/.github/actions/setup-mise@v2.0.0"
            findings.append(AuditFinding("warn", "local-setup-mise", ".github/actions/setup-mise/action.yml", msg))
    wf_dir = resolved / ".github/workflows"
    if not wf_dir.is_dir():
        return 0
    try:
        wf_files = sorted(
            (e for e in wf_dir.iterdir() if e.is_file() and e.suffix.lower() in {".yml", ".yaml"}),
            key=lambda p: p.name,
        )
    except OSError as err:
        findings.append(
            AuditFinding("fail", "workflows-unreadable", ".github/workflows", f"cannot list workflows ({err})")
        )
        return 0
    active_workflows = 0
    for wf in wf_files:
        present, text, _ = _read_bounded_utf8(wf)
        if not present or text is None:
            active_workflows += 1
            continue
        if not _is_reusable_only_workflow_text(text):
            active_workflows += 1
        if check_fmind_repo:
            _check_fmind_workflow_refs(f".github/workflows/{wf.name}", text, findings)
    if active_workflows > _WORKFLOWS_WARN_COUNT:
        msg = f"{active_workflows} workflows (> {_WORKFLOWS_WARN_COUNT} target); prefer ci + security (+ optional cd)"
        findings.append(AuditFinding("warn", "workflow-sprawl", ".github/workflows", msg))
    return len(wf_files)


def audit_repository(
    repo: Path,
    *,
    display_name: str | None = None,
    global_root: Path | None = None,
    profile: AuditProfile = "fmind",
) -> RepoAudit:
    """Inspect one repository root for agent-layer duplicates, workflow sprawl, and governance drift."""
    _, resolved = _resolve_dir(repo)
    name = display_name or resolved.name
    fmind = profile == "fmind"
    findings: list[AuditFinding] = []

    agents_tokens: int | None = None
    present, text, error = _read_bounded_utf8(resolved / "AGENTS.md")
    if present and text is None:
        findings.append(AuditFinding("fail", "agents-unreadable", "AGENTS.md", f"cannot read UTF-8 ({error})"))
    elif present and text is not None:
        agents_tokens = estimated_tokens(len(text))
        if agents_tokens > AUDIT_AGENTS_WARN_TOKENS:
            msg = f"{agents_tokens:,} estimated tokens (> {AUDIT_AGENTS_WARN_TOKENS:,} target); move how-tos to .agents/skills/ or guides to docs/"
            findings.append(AuditFinding("warn", "agents-size", "AGENTS.md", msg))

    host_sev: Severity = "fail" if fmind else "warn"
    findings.extend(
        AuditFinding(host_sev, "host-dup", rel, "duplicate host instruction path; keep AGENTS.md single-sourced")
        for rel in _HOST_DUPLICATES
        if (resolved / rel).exists(follow_symlinks=False)
    )
    _check_agent_duplicates(resolved, findings, global_root=global_root)
    _check_toml_files(resolved, findings)
    workflows = _check_community_and_workflows(
        resolved, findings, check_fmind_repo=fmind and not _is_dot_github_repo(resolved, name)
    )

    status: Literal["pass", "warn", "fail"] = (
        "fail" if any(f.severity == "fail" for f in findings) else ("warn" if findings else "pass")
    )
    return RepoAudit(name, str(resolved), status, agents_tokens, workflows, findings)


def _expand_targets(paths: Sequence[Path]) -> list[tuple[Path, str]]:
    targets: list[tuple[Path, str]] = []
    seen: set[Path] = set()
    for path in list(paths) or [Path()]:
        expanded, resolved = _resolve_dir(path)
        label = expanded.name if expanded.name not in ("", ".", "..") else resolved.name
        if (resolved / ".git").exists(follow_symlinks=False):
            candidates = [(resolved, label)]
        else:
            try:
                children = sorted(
                    (
                        (c.resolve(), c.name)
                        for c in expanded.iterdir()
                        if c.is_dir() and (c / ".git").exists(follow_symlinks=False)
                    ),
                    key=lambda item: item[1],
                )
            except (OSError, RuntimeError) as error:
                raise DotError(f"cannot read directory {path}: {error}") from error
            candidates = children or [(resolved, label)]
        for candidate, name in candidates:
            if candidate not in seen:
                seen.add(candidate)
                targets.append((candidate, name))
    return targets


def audit_paths(
    paths: Sequence[Path],
    *,
    global_root: Path | None = None,
    profile: AuditProfile = "fmind",
    runner: Runner | None = None,
) -> dict[str, Any]:
    """Audit one or more repositories (or workspace folders of repositories)."""
    targets = _expand_targets(paths)
    repos = run_parallel(
        runner or Runner(),
        lambda pair: audit_repository(pair[0], display_name=pair[1], global_root=global_root, profile=profile),
        targets,
        4,
    )
    return {
        "schema": "dot.audit/v3",
        "profile": profile,
        "ok": all(r.status != "fail" for r in repos),
        "repos": [r.to_dict() for r in repos],
    }


def _print_report(out: IO[str], report: dict[str, Any], *, quiet: bool = False, no_color: bool = False) -> None:
    color = use_color(out, no_color=no_color)
    repos: list[dict[str, Any]] = report["repos"]
    if quiet:
        fails = sum(1 for r in repos if r["status"] == "fail")
        warns = sum(1 for r in repos if r["status"] == "warn")
        badge = style("PASS" if report["ok"] else "FAIL", "pass" if report["ok"] else "fail", enabled=color)
        out.write(f"{badge} audited {len(repos)} repo(s): {fails} fail, {warns} warn\n")
        return
    rows = [
        (
            r["name"],
            r["status"].upper(),
            f"{r['agents_tokens']:,}" if r["agents_tokens"] is not None else "-",
            str(r["workflows"]) if r["workflows"] else "-",
            str(sum(1 for f in r["findings"] if f["severity"] == "fail")),
            str(sum(1 for f in r["findings"] if f["severity"] == "warn")),
            ", ".join(dict.fromkeys(f["code"] for f in r["findings"])) or "clean",
        )
        for r in repos
    ]

    def _tone(row_idx: int, col_idx: int, cell: str) -> str:
        if col_idx == 0:
            return "bold"
        if col_idx == 1:
            return repos[row_idx]["status"]
        return "dim" if (col_idx in {2, 3} and cell == "-") or (col_idx == 6 and cell == "clean") else ""

    write_table(
        out,
        ("REPO", "STATUS", "AGENTS", "WF", "FAIL", "WARN", "SUMMARY"),
        rows,
        right=(2, 3, 4, 5),
        cell_style=_tone,
        no_color=no_color,
    )
    for r in repos:
        if not r["findings"]:
            continue
        out.write(f"\n{style(r['name'], 'bold', enabled=color)} ({display_path(r['path'])})\n")
        for f in r["findings"]:
            tag = style(f["severity"].upper(), f["severity"], enabled=color)
            out.write(f"  {tag} [{f['code']}] {f['path']}: {f['message']}\n")


def _audit(state: State, args: argparse.Namespace) -> None:
    profile: AuditProfile = args.profile or state.config.audit.profile
    report = audit_paths(args.paths, profile=profile, runner=state.runner)
    if args.as_json:
        payload = {**report, "repos": [r for r in report["repos"] if r["findings"]]} if args.quiet else report
        write_json(state.stdout, payload)
    else:
        _print_report(state.stdout, report, quiet=args.quiet, no_color=state.no_color)
    if args.check and not report["ok"]:
        raise SystemExit(1)
