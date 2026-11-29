"""Zero-config repository hygiene audit for AGENTS.md, duplicate skills/subagents, boilerplate, and workflows."""

from __future__ import annotations

import argparse
import re
import tomllib
from collections.abc import Sequence
from dataclasses import asdict, dataclass
from pathlib import Path
from typing import IO, Any, Literal

from fmind_dot.context_budget import LOCAL_AGENTS_WARN_TOKENS, estimated_tokens
from fmind_dot.context_discovery import duplicate_subagents, scope_entries
from fmind_dot.errors import DotError
from fmind_dot.reporting import display_path, style, use_color, write_json, write_table
from fmind_dot.state import State

AGENTS_TARGET_TOKENS = 1_000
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
_FENCE_RE = re.compile(r"^\s*(`{3,}|~{3,})")
_INLINE_CODE_RE = re.compile(r"(`+)[^\n]*?\1")
_REMOTE_SECTION_RE = re.compile(r'^\[\s*remote\s+"[^"]+"\s*\]$', re.IGNORECASE)
_REMOTE_URL_RE = re.compile(r"^\s*url\s*=\s*(.+?)\s*$", re.IGNORECASE)
_DOT_GITHUB_REMOTE_RE = re.compile(r"[/:]\.github(?:\.git)?$", re.IGNORECASE)

__all__ = [
    "AGENTS_TARGET_TOKENS",
    "AuditFinding",
    "RepoAudit",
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
    findings: list[AuditFinding]

    def to_dict(self) -> dict[str, Any]:
        return {
            "name": self.name,
            "path": self.path,
            "status": self.status,
            "agents_tokens": self.agents_tokens,
            "findings": [asdict(f) for f in self.findings],
        }


def _resolve_dir(path: Path) -> tuple[Path, Path]:
    try:
        expanded = path.expanduser()
        resolved = expanded.resolve()
    except (OSError, RuntimeError) as error:
        raise DotError(f"invalid path {path}: {error}") from error
    if not resolved.is_dir():
        raise DotError(f"directory does not exist: {path}")
    return expanded, resolved


def _strip_code(text: str) -> str:
    lines: list[str] = []
    fence_char, fence_len = "", 0
    for line in text.splitlines():
        match = _FENCE_RE.match(line)
        if not fence_char:
            if match is not None:
                marker = match.group(1)
                if marker[0] == "`" and "`" in line[match.end() :]:
                    lines.append(_INLINE_CODE_RE.sub("", line))
                else:
                    fence_char, fence_len = marker[0], len(marker)
            else:
                lines.append(_INLINE_CODE_RE.sub("", line))
        elif match is not None:
            marker = match.group(1)
            if marker[0] == fence_char and len(marker) >= fence_len and line[match.end() :].strip() == "":
                fence_char, fence_len = "", 0
    return "\n".join(lines)


def _check_agents(repo: Path, findings: list[AuditFinding]) -> int | None:
    agents = repo / "AGENTS.md"
    if not agents.is_file():
        return None
    try:
        text = agents.read_text(encoding="utf-8")
    except (OSError, UnicodeDecodeError) as error:
        findings.append(AuditFinding("fail", "agents-unreadable", "AGENTS.md", f"cannot read UTF-8 ({error})"))
        return None
    tokens = estimated_tokens(len(text))
    if tokens > LOCAL_AGENTS_WARN_TOKENS:
        msg = f"{tokens:,} estimated tokens (> {LOCAL_AGENTS_WARN_TOKENS:,}); move how-tos to .agents/skills/ or specs to openspec/"
        findings.append(AuditFinding("fail", "agents-size", "AGENTS.md", msg))
    elif tokens > AGENTS_TARGET_TOKENS:
        findings.append(
            AuditFinding(
                "warn", "agents-size", "AGENTS.md", f"{tokens:,} estimated tokens (> {AGENTS_TARGET_TOKENS:,} target)"
            )
        )
    if "\u2014" in _strip_code(text):
        findings.append(AuditFinding("fail", "agents-emdash", "AGENTS.md", "contains em dash outside code spans"))
    return tokens


def _check_agent_duplicates(repo: Path, findings: list[AuditFinding], *, global_root: Path | None = None) -> None:
    try:
        root = (global_root or Path("~/.agents")).expanduser().resolve()
        no_agents = root / ".dot-audit-skip-agents"
        entries = [
            *scope_entries(no_agents, root / "skills", root / "supagents", "global"),
            *scope_entries(no_agents, repo / ".agents/skills", repo / ".agents/supagents", "local"),
        ]
        seen = {Path(e.path).resolve(): e for e in reversed(entries)}
        combined = list(reversed(list(seen.values())))
        dup_subagents = duplicate_subagents(repo, combined)
    except (DotError, OSError, RuntimeError) as error:
        findings.append(AuditFinding("fail", "context-unreadable", ".agents", str(error)))
        return
    skills_by_name: dict[str, list[str]] = {}
    for entry in combined:
        if entry.kind == "skill":
            skills_by_name.setdefault(entry.name, []).append(entry.path)
    for name, paths in sorted(skills_by_name.items()):
        if len(paths) > 1:
            findings.append(
                AuditFinding("fail", "dup-skill", ".agents/skills", f"duplicate skill {name!r} across global and local")
            )
    findings.extend(
        AuditFinding("fail", "dup-subagent", ".agents/supagents", f"duplicate subagent {dup['name']!r}")
        for dup in dup_subagents
    )


def _check_cliff(repo: Path, findings: list[AuditFinding]) -> None:
    cliff = repo / "cliff.toml"
    if not cliff.is_file():
        return
    try:
        data = tomllib.loads(cliff.read_text(encoding="utf-8"))
    except (OSError, UnicodeDecodeError, tomllib.TOMLDecodeError) as error:
        findings.append(AuditFinding("fail", "cliff-invalid", "cliff.toml", f"invalid TOML ({error})"))
        return
    git_cfg = data.get("git")
    if git_cfg is None:
        return
    if not isinstance(git_cfg, dict):
        findings.append(AuditFinding("fail", "cliff-invalid", "cliff.toml", "[git] must be a TOML table"))
        return
    parsers = git_cfg.get("commit_parsers", [])
    if isinstance(parsers, list) and any(
        isinstance(p, dict) and not str(p.get("group", "")).isascii() for p in parsers
    ):
        findings.append(
            AuditFinding("fail", "cliff-emoji", "cliff.toml", "commit_parsers group contains non-ASCII or emoji")
        )


def _check_mise(repo: Path, findings: list[AuditFinding]) -> None:
    mise_toml = repo / "mise.toml"
    if not mise_toml.is_file():
        return
    try:
        mise_cfg = tomllib.loads(mise_toml.read_text(encoding="utf-8"))
    except (OSError, UnicodeDecodeError, tomllib.TOMLDecodeError) as error:
        findings.append(AuditFinding("fail", "mise-invalid", "mise.toml", f"invalid TOML ({error})"))
        return
    settings = mise_cfg.get("settings")
    if settings is not None and not isinstance(settings, dict):
        findings.append(AuditFinding("fail", "mise-invalid", "mise.toml", "[settings] must be a TOML table"))
    elif isinstance(settings, dict) and settings.get("lockfile") is True and not (repo / "mise.lock").is_file():
        findings.append(AuditFinding("warn", "mise-lock", "mise.toml", "lockfile = true without mise.lock"))


def _check_actions(repo: Path, findings: list[AuditFinding], *, is_dot_github: bool) -> None:
    wf_dir = repo / ".github" / "workflows"
    if wf_dir.is_dir():
        try:
            list(wf_dir.iterdir())
        except OSError as error:
            findings.append(
                AuditFinding("fail", "workflows-unreadable", ".github/workflows", f"cannot list workflows ({error})")
            )
    if (repo / ".github" / "actions" / "setup-mise" / "action.yml").is_file() and not is_dot_github:
        msg = "local setup-mise copy; fmind/* repos can reuse fmind/.github/actions/setup-mise@<sha>"
        findings.append(AuditFinding("warn", "local-setup-mise", ".github/actions/setup-mise/action.yml", msg))


def _check_community(repo: Path, findings: list[AuditFinding]) -> None:
    findings.extend(
        AuditFinding("warn", "boilerplate", rel, "per-repo community file; inherit from <owner>/.github")
        for rel in _COMMUNITY_BOILERPLATE
        if (repo / rel).exists(follow_symlinks=False)
    )
    sec = repo / "SECURITY.md"
    if not sec.is_file():
        return
    try:
        sec_text = sec.read_text(encoding="utf-8")
    except (OSError, UnicodeDecodeError) as error:
        findings.append(AuditFinding("fail", "security-unreadable", "SECURITY.md", f"cannot read UTF-8 ({error})"))
        return
    if _SCOPED_SECURITY_RE.search(sec_text) is None:
        msg = "generic SECURITY.md without repo-specific scope; rely on <owner>/.github"
        findings.append(AuditFinding("warn", "generic-security", "SECURITY.md", msg))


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


def audit_repository(repo: Path, *, display_name: str | None = None, global_root: Path | None = None) -> RepoAudit:
    """Inspect one repository root for agent-layer and governance hygiene."""
    _, resolved = _resolve_dir(repo)
    name = display_name or resolved.name
    is_dot_github = _is_dot_github_repo(resolved, name)
    findings: list[AuditFinding] = []
    agents_tokens = _check_agents(resolved, findings)
    findings.extend(
        AuditFinding("fail", "host-dup", rel, "duplicate host instruction path; keep AGENTS.md single-sourced")
        for rel in _HOST_DUPLICATES
        if (resolved / rel).exists(follow_symlinks=False)
    )
    _check_agent_duplicates(resolved, findings, global_root=global_root)
    if not is_dot_github:
        _check_community(resolved, findings)
    _check_cliff(resolved, findings)
    _check_mise(resolved, findings)
    _check_actions(resolved, findings, is_dot_github=is_dot_github)
    status: Literal["pass", "warn", "fail"] = (
        "fail" if any(f.severity == "fail" for f in findings) else ("warn" if findings else "pass")
    )
    return RepoAudit(name, str(resolved), status, agents_tokens, findings)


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


def audit_paths(paths: Sequence[Path], *, global_root: Path | None = None) -> dict[str, Any]:
    """Audit one or more repositories (or workspace folders of repositories)."""
    repos = [
        audit_repository(target, display_name=label, global_root=global_root)
        for target, label in _expand_targets(paths)
    ]
    return {
        "schema": "dot.audit/v1",
        "ok": all(r.status != "fail" for r in repos),
        "repos": [r.to_dict() for r in repos],
    }


def _format_row(repo: dict[str, Any]) -> tuple[str, ...]:
    f_cnt = sum(1 for f in repo["findings"] if f["severity"] == "fail")
    w_cnt = sum(1 for f in repo["findings"] if f["severity"] == "warn")
    codes = ", ".join(dict.fromkeys(f["code"] for f in repo["findings"])) or "clean"
    tok = f"{repo['agents_tokens']:,}" if repo["agents_tokens"] is not None else "-"
    return (repo["name"], repo["status"].upper(), tok, str(f_cnt), str(w_cnt), codes)


def _print_report(out: IO[str], report: dict[str, Any], *, quiet: bool = False, no_color: bool = False) -> None:
    color = use_color(out, no_color=no_color)
    repos: list[dict[str, Any]] = report["repos"]
    if quiet:
        fails = sum(1 for r in repos if r["status"] == "fail")
        warns = sum(1 for r in repos if r["status"] == "warn")
        badge = style("PASS" if report["ok"] else "FAIL", "pass" if report["ok"] else "fail", enabled=color)
        out.write(f"{badge} audited {len(repos)} repo(s): {fails} fail, {warns} warn\n")
        return

    headers = ("REPO", "STATUS", "AGENTS", "FAIL", "WARN", "SUMMARY")
    rows = [_format_row(r) for r in repos]

    def _tone(row_idx: int, col_idx: int, cell: str) -> str:
        if col_idx == 0:
            return "bold"
        if col_idx == 1:
            return repos[row_idx]["status"]
        if (col_idx == 2 and cell == "-") or (col_idx == 5 and cell == "clean"):
            return "dim"
        return ""

    write_table(out, headers, rows, right=(2, 3, 4), cell_style=_tone, no_color=no_color)
    for r in (r for r in repos if r["findings"]):
        out.write(f"\n{style(r['name'], 'bold', enabled=color)} ({display_path(r['path'])})\n")
        for f in r["findings"]:
            tag = style(f["severity"].upper(), f["severity"], enabled=color)
            out.write(f"  {tag} [{f['code']}] {f['path']}: {f['message']}\n")


def _audit(state: State, args: argparse.Namespace) -> None:
    report = audit_paths(args.paths)
    if args.as_json:
        payload = {**report, "repos": [r for r in report["repos"] if r["findings"]]} if args.quiet else report
        write_json(state.stdout, payload)
    else:
        _print_report(state.stdout, report, quiet=args.quiet, no_color=state.no_color)
    if args.check and not report["ok"]:
        raise SystemExit(1)
