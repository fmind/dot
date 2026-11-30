"""Configurable, advisory-first repository hygiene and complexity smell audit."""

from __future__ import annotations

import argparse
import dataclasses
import os
import re
import stat
import tomllib
from collections.abc import Sequence
from dataclasses import asdict, dataclass
from pathlib import Path
from typing import IO, Any, Literal

from fmind_dot.audit_metrics import BulletSmell, RepoMetrics, scan_repo_smells
from fmind_dot.config import AUDIT_PROFILES, AuditConfig, AuditProfile, AuditRuleLevel
from fmind_dot.context_budget import estimated_tokens
from fmind_dot.context_discovery import (
    MAX_INPUT_BYTES,
    dedupe_entries,
    duplicate_entries,
    duplicate_subagents,
    scope_entries,
)
from fmind_dot.errors import DotError, UsageError
from fmind_dot.reporting import display_path, style, use_color, write_json, write_table
from fmind_dot.state import State

Severity = Literal["fail", "warn"]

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
_REMOTE_SECTION_RE = re.compile(r'^\[\s*remote\s+"[^"]+"\s*\]$', re.IGNORECASE)
_REMOTE_URL_RE = re.compile(r"^\s*url\s*=\s*(.+?)\s*$", re.IGNORECASE)
_DOT_GITHUB_REMOTE_RE = re.compile(r"[/:]\.github(?:\.git)?$", re.IGNORECASE)

_BASE_SEVERITIES: dict[str, AuditRuleLevel] = {
    "agents-size": "warn",
    "boilerplate": "warn",
    "bullet-density": "warn",
    "cliff-emoji": "warn",
    "dup-skill": "fail",
    "dup-subagent": "fail",
    "file-size": "warn",
    "generic-security": "warn",
    "host-dup": "fail",
    "local-setup-mise": "warn",
    "mise-lock": "warn",
    "skill-size": "warn",
    "subagent-size": "warn",
    "workflow-sprawl": "warn",
}
_PROFILE_OVERRIDES: dict[AuditProfile, dict[str, AuditRuleLevel]] = {
    "fmind": {},
    "generic": {
        "boilerplate": "ignore",
        "generic-security": "ignore",
        "host-dup": "warn",
        "local-setup-mise": "ignore",
    },
}

__all__ = [
    "AUDIT_PROFILES",
    "AuditFinding",
    "RepoAudit",
    "RepoMetrics",
    "audit_paths",
    "audit_repository",
]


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
    metrics: RepoMetrics
    findings: list[AuditFinding]

    def to_dict(self) -> dict[str, Any]:
        return {
            "name": self.name,
            "path": self.path,
            "status": self.status,
            "agents_tokens": self.agents_tokens,
            "metrics": self.metrics.to_dict(),
            "findings": [asdict(f) for f in self.findings],
        }


def _rule_level(cfg: AuditConfig, code: str) -> AuditRuleLevel:
    return cfg.rules.get(code) or _PROFILE_OVERRIDES[cfg.profile].get(code) or _BASE_SEVERITIES[code]


def _emit(findings: list[AuditFinding], cfg: AuditConfig, code: str, path: str, message: str) -> None:
    level = _rule_level(cfg, code)
    if level != "ignore":
        findings.append(AuditFinding(level, code, path, message))


def _resolve_dir(path: Path) -> tuple[Path, Path]:
    try:
        expanded = path.expanduser()
        resolved = expanded.resolve()
    except (OSError, RuntimeError) as error:
        raise DotError(f"invalid path {path}: {error}") from error
    if not resolved.is_dir():
        raise DotError(f"directory does not exist: {path}")
    return expanded, resolved


def _read_repo_text(path: Path) -> tuple[bool, str | None, str | None]:
    """Read a repo file fail-closed on symlinks, non-regular entries, or files over MAX_INPUT_BYTES."""
    if not path.exists(follow_symlinks=False):
        return False, None, None
    if path.is_symlink() or not path.is_file():
        return True, None, "symlink or non-regular file"
    flags = os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0)
    try:
        fd = os.open(path, flags)
        with os.fdopen(fd, "rb") as stream:
            if not stat.S_ISREG(os.fstat(stream.fileno()).st_mode):
                return True, None, "symlink or non-regular file"
            raw = stream.read(MAX_INPUT_BYTES + 1)
        if len(raw) > MAX_INPUT_BYTES:
            return True, None, f"exceeds {MAX_INPUT_BYTES:,} bytes"
        return True, raw.decode("utf-8"), None
    except (OSError, UnicodeDecodeError) as error:
        return True, None, str(error)


def _check_agents(repo: Path, findings: list[AuditFinding], cfg: AuditConfig) -> tuple[int | None, str | None]:
    present, text, error = _read_repo_text(repo / "AGENTS.md")
    if not present:
        return None, None
    if text is None:
        findings.append(AuditFinding("fail", "agents-unreadable", "AGENTS.md", f"cannot read UTF-8 ({error})"))
        return None, None
    tokens = estimated_tokens(len(text))
    if tokens > cfg.agents_warn_tokens:
        msg = f"{tokens:,} estimated tokens (> {cfg.agents_warn_tokens:,} target); move how-tos to .agents/skills/ or specs to openspec/"
        _emit(findings, cfg, "agents-size", "AGENTS.md", msg)
    return tokens, text


def _check_agent_duplicates(
    repo: Path, findings: list[AuditFinding], cfg: AuditConfig, *, global_root: Path | None = None
) -> None:
    try:
        root = (global_root or Path("~/.agents")).expanduser().resolve()
        entries = [
            *scope_entries(None, root / "skills", root / "supagents", "global"),
            *scope_entries(None, repo / ".agents/skills", repo / ".agents/supagents", "local"),
        ]
        combined = dedupe_entries(entries)
        dup_skills = duplicate_entries(combined, "skill")
        dup_subagents = duplicate_subagents(repo, combined)
    except (DotError, OSError, RuntimeError) as error:
        findings.append(AuditFinding("fail", "context-unreadable", ".agents", str(error)))
        return
    for dup in dup_skills:
        _emit(
            findings,
            cfg,
            "dup-skill",
            ".agents/skills",
            f"duplicate skill {dup['name']!r} across global and local",
        )
    for dup in dup_subagents:
        _emit(findings, cfg, "dup-subagent", ".agents/supagents", f"duplicate subagent {dup['name']!r}")


def _check_cliff(repo: Path, findings: list[AuditFinding], cfg: AuditConfig) -> None:
    present, text, error = _read_repo_text(repo / "cliff.toml")
    if not present:
        return
    if text is None:
        findings.append(AuditFinding("fail", "cliff-invalid", "cliff.toml", f"cannot read UTF-8 ({error})"))
        return
    try:
        data = tomllib.loads(text)
    except tomllib.TOMLDecodeError as parse_error:
        findings.append(AuditFinding("fail", "cliff-invalid", "cliff.toml", f"invalid TOML ({parse_error})"))
        return
    git_cfg = data.get("git")
    if git_cfg is None:
        return
    if not isinstance(git_cfg, dict):
        findings.append(AuditFinding("fail", "cliff-invalid", "cliff.toml", "[git] must be a TOML table"))
        return
    parsers = git_cfg.get("commit_parsers", [])
    if isinstance(parsers, list) and any(
        isinstance(p, dict) and _EMOJI_RE.search(str(p.get("group", ""))) is not None for p in parsers
    ):
        _emit(findings, cfg, "cliff-emoji", "cliff.toml", "commit_parsers group contains emoji")


def _check_mise(repo: Path, findings: list[AuditFinding], cfg: AuditConfig) -> None:
    present, text, error = _read_repo_text(repo / "mise.toml")
    if not present:
        return
    if text is None:
        findings.append(AuditFinding("fail", "mise-invalid", "mise.toml", f"cannot read UTF-8 ({error})"))
        return
    try:
        mise_cfg = tomllib.loads(text)
    except tomllib.TOMLDecodeError as parse_error:
        findings.append(AuditFinding("fail", "mise-invalid", "mise.toml", f"invalid TOML ({parse_error})"))
        return
    settings = mise_cfg.get("settings")
    if settings is not None and not isinstance(settings, dict):
        findings.append(AuditFinding("fail", "mise-invalid", "mise.toml", "[settings] must be a TOML table"))
    elif isinstance(settings, dict) and settings.get("lockfile") is True and not (repo / "mise.lock").is_file():
        _emit(findings, cfg, "mise-lock", "mise.toml", "lockfile = true without mise.lock")


def _check_actions(repo: Path, findings: list[AuditFinding], cfg: AuditConfig, *, is_dot_github: bool) -> int:
    wf_dir = repo / ".github" / "workflows"
    wf_count = 0
    if wf_dir.is_dir():
        try:
            wf_entries = list(wf_dir.iterdir())
        except OSError as error:
            findings.append(
                AuditFinding("fail", "workflows-unreadable", ".github/workflows", f"cannot list workflows ({error})")
            )
        else:
            wf_count = sum(1 for entry in wf_entries if entry.is_file() and entry.suffix.lower() in {".yml", ".yaml"})
            if wf_count > cfg.workflows_warn_count:
                msg = (
                    f"{wf_count} workflows (> {cfg.workflows_warn_count} target); prefer ci + security (+ optional cd)"
                )
                _emit(findings, cfg, "workflow-sprawl", ".github/workflows", msg)
    if (repo / ".github" / "actions" / "setup-mise" / "action.yml").is_file() and not is_dot_github:
        msg = "local setup-mise copy; fmind/* repos can reuse fmind/.github/actions/setup-mise@<sha>"
        _emit(findings, cfg, "local-setup-mise", ".github/actions/setup-mise/action.yml", msg)
    return wf_count


def _check_community(repo: Path, findings: list[AuditFinding], cfg: AuditConfig) -> None:
    for rel in _COMMUNITY_BOILERPLATE:
        if (repo / rel).exists(follow_symlinks=False):
            _emit(findings, cfg, "boilerplate", rel, "per-repo community file; inherit from <owner>/.github")
    present, sec_text, error = _read_repo_text(repo / "SECURITY.md")
    if not present:
        return
    if sec_text is None:
        findings.append(AuditFinding("fail", "security-unreadable", "SECURITY.md", f"cannot read UTF-8 ({error})"))
        return
    if _SCOPED_SECURITY_RE.search(sec_text) is None:
        msg = "generic SECURITY.md without repo-specific scope; rely on <owner>/.github"
        _emit(findings, cfg, "generic-security", "SECURITY.md", msg)


def _format_bullet_smell(smell: BulletSmell, max_words: int) -> str:
    if smell.count == 1:
        return f"line {smell.first_line}: bullet has {smell.max_words} words (> {max_words} target)"
    return f"{smell.count} bullets > {max_words} words (max {smell.max_words} at line {smell.first_line})"


def _check_smells(
    repo: Path,
    findings: list[AuditFinding],
    cfg: AuditConfig,
    *,
    agents_tokens: int | None,
    agents_text: str | None,
    workflows: int,
) -> RepoMetrics:
    scan = scan_repo_smells(
        repo,
        agents_tokens=agents_tokens,
        agents_text=agents_text,
        workflows=workflows,
        skill_warn_tokens=cfg.skill_warn_tokens,
        subagent_warn_tokens=cfg.subagent_warn_tokens,
        bullet_warn_words=cfg.bullet_warn_words,
        file_warn_lines=cfg.file_warn_lines,
    )
    for doc in scan.oversized_skills:
        msg = (
            f"{doc.tokens:,} estimated tokens (> {cfg.skill_warn_tokens:,} target); split deep detail into references/"
        )
        _emit(findings, cfg, "skill-size", doc.path, msg)
    for doc in scan.oversized_supagents:
        msg = f"{doc.tokens:,} estimated tokens (> {cfg.subagent_warn_tokens:,} target); move domain rules to a skill"
        _emit(findings, cfg, "subagent-size", doc.path, msg)
    for smell in scan.dense_bullets:
        _emit(findings, cfg, "bullet-density", smell.path, _format_bullet_smell(smell, cfg.bullet_warn_words))
    for item in scan.metrics.large_files:
        msg = f"{item.loc:,} LOC (> {cfg.file_warn_lines:,} guideline); check module cohesion"
        _emit(findings, cfg, "file-size", item.path, msg)
    return scan.metrics


def _git_config_path(repo: Path) -> Path | None:
    dot_git = repo / ".git"
    if dot_git.is_dir():
        return dot_git / "config"
    if not dot_git.is_file():
        return None
    try:
        header = dot_git.read_text(encoding="utf-8").strip()
    except OSError, UnicodeDecodeError:
        return None
    if not header.startswith("gitdir:"):
        return None
    raw_dir = Path(header.removeprefix("gitdir:").strip())
    git_dir = raw_dir if raw_dir.is_absolute() else (repo / raw_dir)
    common = git_dir / "commondir"
    if common.is_file():
        try:
            common_raw = Path(common.read_text(encoding="utf-8").strip())
            git_dir = common_raw if common_raw.is_absolute() else (git_dir / common_raw)
        except OSError, UnicodeDecodeError:
            return None
    return git_dir / "config"


def _is_dot_github_repo(repo: Path, name: str) -> bool:
    if name == ".github":
        return True
    cfg = _git_config_path(repo)
    if cfg is None or not cfg.is_file():
        return False
    try:
        text = cfg.read_text(encoding="utf-8")
    except OSError, UnicodeDecodeError:
        return False
    in_remote = False
    for line in text.splitlines():
        stripped = line.strip()
        if stripped.startswith("["):
            in_remote = _REMOTE_SECTION_RE.fullmatch(stripped) is not None
        elif in_remote and (match := _REMOTE_URL_RE.match(line)):
            url = match.group(1).strip().strip('"').rstrip("/")
            if _DOT_GITHUB_REMOTE_RE.search(url):
                return True
    return False


def audit_repository(
    repo: Path,
    *,
    display_name: str | None = None,
    global_root: Path | None = None,
    audit_config: AuditConfig | None = None,
) -> RepoAudit:
    """Inspect one repository root for agent-layer, governance, and complexity smells."""
    cfg = audit_config or AuditConfig()
    _, resolved = _resolve_dir(repo)
    name = display_name or resolved.name
    is_dot_github = _is_dot_github_repo(resolved, name)
    findings: list[AuditFinding] = []
    agents_tokens, agents_text = _check_agents(resolved, findings, cfg)
    for rel in _HOST_DUPLICATES:
        if (resolved / rel).exists(follow_symlinks=False):
            _emit(findings, cfg, "host-dup", rel, "duplicate host instruction path; keep AGENTS.md single-sourced")
    _check_agent_duplicates(resolved, findings, cfg, global_root=global_root)
    if not is_dot_github:
        _check_community(resolved, findings, cfg)
    _check_cliff(resolved, findings, cfg)
    _check_mise(resolved, findings, cfg)
    workflows = _check_actions(resolved, findings, cfg, is_dot_github=is_dot_github)
    metrics = _check_smells(
        resolved, findings, cfg, agents_tokens=agents_tokens, agents_text=agents_text, workflows=workflows
    )
    status: Literal["pass", "warn", "fail"] = (
        "fail" if any(f.severity == "fail" for f in findings) else ("warn" if findings else "pass")
    )
    return RepoAudit(name, str(resolved), status, agents_tokens, metrics, findings)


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
    audit_config: AuditConfig | None = None,
) -> dict[str, Any]:
    """Audit one or more repositories (or workspace folders of repositories)."""
    cfg = audit_config or AuditConfig()
    repos = [
        audit_repository(target, display_name=label, global_root=global_root, audit_config=cfg)
        for target, label in _expand_targets(paths)
    ]
    return {
        "schema": "dot.audit/v2",
        "profile": cfg.profile,
        "ok": all(r.status != "fail" for r in repos),
        "repos": [r.to_dict() for r in repos],
    }


def _format_row(repo: dict[str, Any]) -> tuple[str, ...]:
    f_cnt = sum(1 for f in repo["findings"] if f["severity"] == "fail")
    w_cnt = sum(1 for f in repo["findings"] if f["severity"] == "warn")
    codes = ", ".join(dict.fromkeys(f["code"] for f in repo["findings"])) or "clean"
    tok = f"{repo['agents_tokens']:,}" if repo["agents_tokens"] is not None else "-"
    metrics = repo["metrics"]
    loc = f"{metrics['source_loc']:,}" if metrics["source_files"] else "-"
    wf = str(metrics["workflows"]) if metrics["workflows"] else "-"
    return (repo["name"], repo["status"].upper(), tok, loc, wf, str(f_cnt), str(w_cnt), codes)


def _write_metrics_block(out: IO[str], metrics: dict[str, Any]) -> None:
    parts = [f"{metrics['source_files']} source files ({metrics['source_loc']:,} LOC)"]
    if metrics["skills"]:
        parts.append(f"{metrics['skills']} skills (max {metrics['max_skill_tokens']:,}t)")
    if metrics["supagents"]:
        parts.append(f"{metrics['supagents']} supagents (max {metrics['max_supagent_tokens']:,}t)")
    parts.append(f"{metrics['workflows']} workflows")
    out.write(f"  metrics: {', '.join(parts)}\n")
    if metrics["large_files"]:
        top = ", ".join(f"{item['path']} ({item['loc']:,} LOC)" for item in metrics["large_files"][:5])
        out.write(f"  large files: {top}\n")


def _print_report(
    out: IO[str], report: dict[str, Any], *, quiet: bool = False, show_metrics: bool = False, no_color: bool = False
) -> None:
    color = use_color(out, no_color=no_color)
    repos: list[dict[str, Any]] = report["repos"]
    if quiet:
        fails = sum(1 for r in repos if r["status"] == "fail")
        warns = sum(1 for r in repos if r["status"] == "warn")
        badge = style("PASS" if report["ok"] else "FAIL", "pass" if report["ok"] else "fail", enabled=color)
        out.write(f"{badge} audited {len(repos)} repo(s): {fails} fail, {warns} warn\n")
        return

    headers = ("REPO", "STATUS", "AGENTS", "LOC", "WF", "FAIL", "WARN", "SUMMARY")
    rows = [_format_row(r) for r in repos]

    def _tone(row_idx: int, col_idx: int, cell: str) -> str:
        if col_idx == 0:
            return "bold"
        if col_idx == 1:
            return repos[row_idx]["status"]
        if (col_idx in {2, 3, 4} and cell == "-") or (col_idx == 7 and cell == "clean"):
            return "dim"
        return ""

    write_table(out, headers, rows, right=(2, 3, 4, 5, 6), cell_style=_tone, no_color=no_color)
    for r in repos:
        if not r["findings"] and not show_metrics:
            continue
        out.write(f"\n{style(r['name'], 'bold', enabled=color)} ({display_path(r['path'])})\n")
        if show_metrics:
            _write_metrics_block(out, r["metrics"])
        for f in r["findings"]:
            tag = style(f["severity"].upper(), f["severity"], enabled=color)
            out.write(f"  {tag} [{f['code']}] {f['path']}: {f['message']}\n")


def _audit(state: State, args: argparse.Namespace) -> None:
    if args.quiet and args.metrics:
        raise UsageError("--quiet cannot be combined with --metrics")
    cfg = state.config.audit
    if args.profile is not None:
        cfg = dataclasses.replace(cfg, profile=args.profile)
    report = audit_paths(args.paths, audit_config=cfg)
    if args.as_json:
        payload = {**report, "repos": [r for r in report["repos"] if r["findings"]]} if args.quiet else report
        write_json(state.stdout, payload)
    else:
        _print_report(state.stdout, report, quiet=args.quiet, show_metrics=args.metrics, no_color=state.no_color)
    if args.check and not report["ok"]:
        raise SystemExit(1)
