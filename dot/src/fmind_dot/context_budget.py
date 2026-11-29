"""Offline, portable estimates of shared agent instruction and discovery costs."""

from __future__ import annotations

import argparse
from pathlib import Path
from typing import IO, Any

from fmind_dot.context_discovery import (
    MAX_INPUT_BYTES,
    ContextEntry,
    EntryKind,
    Scope,
    UniqueKeySafeLoader,
    duplicate_subagents,
    estimated_tokens,
    parse_frontmatter,
    scope_entries,
)
from fmind_dot.errors import DotError, UsageError
from fmind_dot.reporting import display_path, style, use_color, write_json, write_table
from fmind_dot.state import State

__all__ = [
    "CONTEXT_TOKEN_LIMIT",
    "GLOBAL_AGENTS_WARN_TOKENS",
    "LOCAL_AGENTS_WARN_TOKENS",
    "MAX_INPUT_BYTES",
    "SUBAGENT_TOKEN_LIMIT",
    "ContextEntry",
    "EntryKind",
    "Scope",
    "UniqueKeySafeLoader",
    "context_report",
    "estimated_tokens",
    "parse_frontmatter",
]

CONTEXT_TOKEN_LIMIT = 5_000
GLOBAL_AGENTS_WARN_TOKENS = 2_200
LOCAL_AGENTS_WARN_TOKENS = 1_200
SUBAGENT_TOKEN_LIMIT = 2_000
DUPLICATE_GUIDANCE = (
    "Hosts resolve duplicate skill names differently (scope precedence, both listed, or an arbitrary winner). "
    "Rename one skill or remove a copy so each name is unique across global and local scopes."
)
DUPLICATE_SUBAGENT_GUIDANCE = (
    "Hosts resolve duplicate subagent names differently (scope precedence, both listed, or an arbitrary winner). "
    "Rename one subagent or remove a copy so each name is unique across global and local scopes."
)
_QUIET_JSON_KEYS = ("schema", "passed", "budgets", "subagent_budgets", "duplicates", "duplicate_subagents")


def _totals(entries: list[ContextEntry]) -> dict[str, int]:
    agents = sum(e.characters for e in entries if e.kind == "agents")
    skills = sum(e.discovery_characters for e in entries if e.kind == "skill")
    subagents = sum(e.discovery_characters for e in entries if e.kind == "subagent")
    skill_body = sum(e.characters for e in entries if e.kind == "skill")
    subagent_body = sum(e.characters for e in entries if e.kind == "subagent")
    return {
        "agents_files": sum(e.kind == "agents" for e in entries),
        "skills": sum(e.kind == "skill" for e in entries),
        "subagents": sum(e.kind == "subagent" for e in entries),
        "agents_characters": agents,
        "agents_estimated_tokens": estimated_tokens(agents),
        "skill_index_characters": skills,
        "skill_index_estimated_tokens": estimated_tokens(skills),
        "subagent_index_characters": subagents,
        "subagent_index_estimated_tokens": estimated_tokens(subagents),
        "context_estimated_tokens": estimated_tokens(agents + skills),
        "startup_estimated_tokens": estimated_tokens(agents + skills + subagents),
        "on_demand_skill_file_estimated_tokens": estimated_tokens(skill_body),
        "on_demand_subagent_file_estimated_tokens": estimated_tokens(subagent_body),
    }


def _duplicates(entries: list[ContextEntry], kind: EntryKind) -> list[dict[str, Any]]:
    by_name: dict[str, list[str]] = {}
    for entry in entries:
        if entry.kind == kind:
            by_name.setdefault(entry.name, []).append(entry.path)
    return [{"name": name, "paths": paths} for name, paths in sorted(by_name.items()) if len(paths) > 1]


def _budget(estimated: int, limit: int) -> dict[str, Any]:
    return {
        "limit_exclusive": limit,
        "estimated_tokens": estimated,
        "remaining": limit - 1 - estimated,
        "passed": estimated < limit,
    }


def _warnings(totals: dict[str, dict[str, int]]) -> list[str]:
    warnings: list[str] = []
    if (global_agents := totals["global"]["agents_estimated_tokens"]) > GLOBAL_AGENTS_WARN_TOKENS:
        warnings.append(
            f"Global AGENTS.md is {global_agents:,} estimated tokens (> {GLOBAL_AGENTS_WARN_TOKENS:,} target); "
            "move channel craft or tool workflows into skills/."
        )
    if (local_agents := totals["local"]["agents_estimated_tokens"]) > LOCAL_AGENTS_WARN_TOKENS:
        warnings.append(
            f"Local AGENTS.md is {local_agents:,} estimated tokens (> {LOCAL_AGENTS_WARN_TOKENS:,} target); "
            "move procedures to .agents/skills/ and technical specs to openspec/specs/."
        )
    return warnings


def _resolve_root(path: Path) -> Path:
    try:
        return path.expanduser().resolve()
    except (OSError, RuntimeError) as error:
        raise DotError(f"invalid path {path}: {error}") from error


def context_report(project: Path, *, global_root: Path | None = None, source: Path | None = None) -> dict[str, Any]:
    if not (project := _resolve_root(project)).is_dir():
        raise DotError(f"project directory does not exist: {project}")
    if source is not None:
        src = _resolve_root(source)
        if not (src / "skills").is_dir() or not (src / "dot_agents/AGENTS.md").is_file():
            raise DotError(f"invalid dot source: {src}; expected skills/ and dot_agents/AGENTS.md")
        global_agents, global_skills, global_subagents = (
            src / "dot_agents/AGENTS.md",
            src / "skills",
            src / "dot_agents/supagents",
        )
    else:
        root = _resolve_root(global_root or Path("~/.agents"))
        global_agents, global_skills, global_subagents = root / "AGENTS.md", root / "skills", root / "supagents"
    local_agents, local_skills, local_subagents = (
        project / "AGENTS.md",
        project / ".agents/skills",
        project / ".agents/supagents",
    )
    global_entries = scope_entries(global_agents, global_skills, global_subagents, "global")
    local_entries = scope_entries(local_agents, local_skills, local_subagents, "local")
    seen = {Path(e.path).resolve(): e for e in reversed([*global_entries, *local_entries])}
    combined = list(reversed(list(seen.values())))
    duplicates = _duplicates(combined, "skill")
    dup_subagents = duplicate_subagents(project, combined)
    totals = {"global": _totals(global_entries), "local": _totals(local_entries), "combined": _totals(combined)}
    budgets = {s: _budget(totals[s]["context_estimated_tokens"], CONTEXT_TOKEN_LIMIT) for s in ("global", "local")}
    subagent_budgets = {
        s: _budget(totals[s]["subagent_index_estimated_tokens"], SUBAGENT_TOKEN_LIMIT) for s in ("global", "local")
    }
    return {
        "schema": "dot.context/v6",
        "measurement": "ceil(characters / 4); portable estimate, not host tokenization or billing",
        "coverage": "Shared roots only; excludes host/plugin catalogs, ancestor/nested instructions and references. Combined counts identical resolved files once; distinct same-name skills or subagents both count and fail --check.",
        "roots": {
            "global": {"agents": str(global_agents), "skills": str(global_skills), "subagents": str(global_subagents)},
            "local": {"agents": str(local_agents), "skills": str(local_skills), "subagents": str(local_subagents)},
        },
        "totals": totals,
        "budgets": budgets,
        "subagent_budgets": subagent_budgets,
        "passed": all(b["passed"] for b in [*budgets.values(), *subagent_budgets.values()])
        and not duplicates
        and not dup_subagents,
        "duplicates": duplicates,
        "duplicate_subagents": dup_subagents,
        "warnings": _warnings(totals),
        "entries": [entry.to_dict() for entry in [*global_entries, *local_entries]],
    }


def _print_table(out: IO[str], report: dict[str, Any], *, no_color: bool = False) -> None:
    headers = ("SCOPE", "AGENTS", "SKILLS", "CONTEXT", "LEFT", "SUBAGENTS", "SUBLEFT", "STARTUP", "STATUS")
    rows: list[tuple[str, ...]] = []
    for scope, totals in report["totals"].items():
        budget, sub_budget = report["budgets"].get(scope), report["subagent_budgets"].get(scope)
        if budget and sub_budget:
            rem, srem = f"{budget['remaining']:,}", f"{sub_budget['remaining']:,}"
            st = "PASS" if budget["passed"] and sub_budget["passed"] else "OVER BUDGET"
        else:
            rem, srem, st = "-", "-", "-"
        rows.append(
            (
                scope,
                f"{totals['agents_estimated_tokens']:,}",
                f"{totals['skill_index_estimated_tokens']:,}",
                f"{totals['context_estimated_tokens']:,}",
                rem,
                f"{totals['subagent_index_estimated_tokens']:,}",
                srem,
                f"{totals['startup_estimated_tokens']:,}",
                st,
            )
        )

    def _tone(row_idx: int, col_idx: int, cell: str) -> str:
        if cell == "-":
            return "dim"
        if col_idx == 0:
            return "bold"
        if col_idx == 1:
            scope = rows[row_idx][0]
            limit = GLOBAL_AGENTS_WARN_TOKENS if scope == "global" else LOCAL_AGENTS_WARN_TOKENS
            if scope in {"global", "local"} and report["totals"][scope]["agents_estimated_tokens"] > limit:
                return "warn"
        if col_idx == 8:
            return "pass" if cell == "PASS" else "fail"
        return "bold" if rows[row_idx][0] == "combined" else ""

    write_table(out, headers, rows, right=(1, 2, 3, 4, 5, 6, 7), cell_style=_tone, no_color=no_color)


def _print_details(out: IO[str], report: dict[str, Any], *, no_color: bool = False) -> None:
    out.write("\n")
    ondemand_rows = [
        (
            scope,
            f"{t['skills']:,}",
            f"{t['on_demand_skill_file_estimated_tokens']:,}",
            f"{t['subagents']:,}",
            f"{t['on_demand_subagent_file_estimated_tokens']:,}",
        )
        for scope, t in report["totals"].items()
    ]
    write_table(
        out,
        ("ON-DEMAND", "SKILLS", "SKILL_TOK", "SUBAGENTS", "SUB_TOK"),
        ondemand_rows,
        right=(1, 2, 3, 4),
        cell_style=lambda r, c, _: "bold" if c == 0 or ondemand_rows[r][0] == "combined" else "",
        no_color=no_color,
    )
    out.write("\n")
    source_rows = [
        (scope, kind, display_path(path))
        for scope, roots in report["roots"].items()
        for kind, path in (
            ("AGENTS.md", roots["agents"]),
            ("skills", roots["skills"]),
            ("subagents", roots["subagents"]),
        )
    ]
    write_table(
        out,
        ("SCOPE", "KIND", "PATH"),
        source_rows,
        cell_style=lambda _r, c, _: "bold" if c == 0 else ("dim" if c == 2 else ""),
        no_color=no_color,
    )


def _print_report(out: IO[str], report: dict[str, Any], *, details: bool, no_color: bool = False) -> None:
    _print_table(out, report, no_color=no_color)
    color = use_color(out, no_color=no_color)
    for title, items, guidance in (
        ("Duplicate skill names (FAIL)", report["duplicates"], DUPLICATE_GUIDANCE),
        ("Duplicate subagent names (FAIL)", report["duplicate_subagents"], DUPLICATE_SUBAGENT_GUIDANCE),
    ):
        if not items:
            continue
        out.write(f"\n{style(title, 'fail', enabled=color)}\n")
        for item in items:
            out.write(f"  {style(item['name'], 'bold', enabled=color)}\n")
            out.writelines(f"    {display_path(path)}\n" for path in item["paths"])
        out.write(f"{guidance}\n")
    if report["warnings"]:
        out.write(f"\n{style('Warnings (non-blocking)', 'warn', enabled=color)}\n")
        out.writelines(f"  {warning}\n" for warning in report["warnings"])
    if details:
        _print_details(out, report, no_color=no_color)


def _write_check_errors(err: IO[str], report: dict[str, Any]) -> None:
    for scope, b in report["budgets"].items():
        if not b["passed"]:
            err.write(
                f"{scope.capitalize()} context budget exceeded: {b['estimated_tokens']:,} >= "
                f"{b['limit_exclusive']:,} estimated tokens; trim AGENTS.md or skill descriptions.\n"
            )
    for scope, b in report["subagent_budgets"].items():
        if not b["passed"]:
            err.write(
                f"{scope.capitalize()} subagent budget exceeded: {b['estimated_tokens']:,} >= "
                f"{b['limit_exclusive']:,} estimated tokens; trim subagent descriptions.\n"
            )
    if report["duplicates"]:
        names = ", ".join(i["name"] for i in report["duplicates"])
        err.write(f"Duplicate skill names: {names}. {DUPLICATE_GUIDANCE}\n")
    if report["duplicate_subagents"]:
        names = ", ".join(i["name"] for i in report["duplicate_subagents"])
        err.write(f"Duplicate subagent names: {names}. {DUPLICATE_SUBAGENT_GUIDANCE}\n")


def _write_pass_line(out: IO[str], report: dict[str, Any], *, quiet: bool, no_color: bool) -> None:
    ctx = ", ".join(f"{s} {b['estimated_tokens']:,}" for s, b in report["budgets"].items())
    sub = ", ".join(f"{s} {b['estimated_tokens']:,}" for s, b in report["subagent_budgets"].items())
    color = use_color(out, no_color=no_color)
    badge = style("PASS", "pass", enabled=color)
    warn_suffix = ""
    if report["warnings"] and not quiet:
        warn_parts = [
            f"{scope} AGENTS.md {tok:,} > {limit:,}"
            for scope, limit in (("global", GLOBAL_AGENTS_WARN_TOKENS), ("local", LOCAL_AGENTS_WARN_TOKENS))
            if (tok := report["totals"][scope]["agents_estimated_tokens"]) > limit
        ]
        warn_suffix = f"; {style('WARN', 'warn', enabled=color)} {', '.join(warn_parts)}"
    out.write(
        f"{badge} context < {CONTEXT_TOKEN_LIMIT:,} ({ctx}); subagents < {SUBAGENT_TOKEN_LIMIT:,} ({sub}){warn_suffix}\n"
    )


def _context(state: State, args: argparse.Namespace) -> None:
    if args.quiet and args.details:
        raise UsageError("--quiet cannot be combined with --details")
    for flag, value in (("--project", args.project), ("--source", args.source)):
        if value is not None:
            try:
                value.expanduser()
            except RuntimeError:
                raise UsageError(f"{flag}: {value}") from None
    report = context_report(args.project, source=args.source)
    if args.as_json:
        write_json(state.stdout, {k: report[k] for k in _QUIET_JSON_KEYS} if args.quiet else report)
        if args.check and not report["passed"]:
            _write_check_errors(state.stderr, report)
    elif (args.check or args.quiet) and report["passed"] and not args.details:
        _write_pass_line(state.stdout, report, quiet=args.quiet, no_color=state.no_color)
    elif args.quiet and not report["passed"]:
        _write_check_errors(state.stdout, report)
    else:
        _print_report(state.stdout, report, details=args.details, no_color=state.no_color)
    if args.check and not report["passed"]:
        raise SystemExit(1)
