#!/usr/bin/env python3
"""Apply or check the solo-maintainer GitHub settings baseline for one repository or an owner."""

from __future__ import annotations

import argparse
import json
import re
import shlex
import sys
from collections.abc import Sequence
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

_SCRIPTS_DIR = str(Path(__file__).resolve().parent)
if _SCRIPTS_DIR not in sys.path:
    sys.path.insert(0, _SCRIPTS_DIR)

from _baseline_gh import (  # noqa: E402
    DEFAULT_BRANCH_RULES,
    PLAN_GATED_403_MARKERS,
    TIMEOUT,
    _log_stderr,
    api_get,
    deployment_policies,
    enabled,
    gh,
    inspect,
    write,
)
from _baseline_plan import (  # noqa: E402
    FEATURES,
    MERGE_FLAGS,
    BaselineError,
    Record,
    State,
    as_records,
    duplicates,
    leftover_policies,
    plan,
)

__all__ = [
    "DEFAULT_BRANCH_RULES",
    "MAX_WORKERS",
    "OWNER",
    "OWNER_REPO_LIMIT",
    "PLAN_GATED_403_MARKERS",
    "REPOSITORY",
    "TIMEOUT",
    "api_get",
    "apply",
    "deployment_policies",
    "enabled",
    "gh",
    "inspect",
    "list_owner_repositories",
    "main",
    "owner_name",
    "positive_int",
    "repository_name",
    "write",
]

OWNER_REPO_LIMIT = 1000
MAX_WORKERS = 16
OWNER = re.compile(r"[A-Za-z0-9_][A-Za-z0-9_-]*")
REPOSITORY = re.compile(r"[A-Za-z0-9_][A-Za-z0-9_-]*/[A-Za-z0-9._-]+")


def apply(state: State, args: argparse.Namespace) -> None:
    """Change only what the baseline owns."""
    if problem := duplicates(state):
        raise BaselineError(f"{problem}; nothing was changed")
    _, _, writes = plan(state, args)
    flags = [*MERGE_FLAGS, *(f"--enable-{feature}=false" for feature in dict.fromkeys(args.disable))]
    if state.secret_scanning:
        flags += ["--enable-secret-scanning", "--enable-secret-scanning-push-protection"]
    _log_stderr(shlex.join(["gh", "repo", "edit", state.repository, *flags]) + "\n")
    gh("repo", "edit", state.repository, *flags)
    for method, path, body in writes:
        write(method, path, body)


def owner_name(value: str) -> str:
    """Validate an OWNER CLI argument."""
    if not OWNER.fullmatch(value):
        raise argparse.ArgumentTypeError(f"expected OWNER, got {value!r}")
    return value


def positive_int(value: str) -> int:
    """Validate a bounded worker count CLI argument (1..MAX_WORKERS)."""
    try:
        parsed = int(value)
    except ValueError as error:
        raise argparse.ArgumentTypeError(f"expected integer between 1 and {MAX_WORKERS}, got {value!r}") from error
    if parsed < 1 or parsed > MAX_WORKERS:
        raise argparse.ArgumentTypeError(f"expected integer between 1 and {MAX_WORKERS}, got {value!r}")
    return parsed


def repository_name(value: str) -> str:
    """Validate an OWNER/REPO CLI argument."""
    if not REPOSITORY.fullmatch(value) or value.split("/", 1)[1] in {".", ".."}:
        raise argparse.ArgumentTypeError(f"expected OWNER/REPO, got {value!r}")
    return value


def list_owner_repositories(owner: str) -> list[str]:
    """List unarchived repositories owned by OWNER in deterministic sorted order."""
    raw = gh("repo", "list", "--no-archived", "--limit", str(OWNER_REPO_LIMIT), "--json", "nameWithOwner", "--", owner)
    try:
        entries = as_records(json.loads(raw), f"gh repo list {owner}")
    except json.JSONDecodeError as error:
        raise BaselineError(f"gh repo list {owner}: gh returned invalid JSON") from error
    if len(entries) >= OWNER_REPO_LIMIT:
        raise BaselineError(f"gh repo list {owner}: reached --limit {OWNER_REPO_LIMIT}; refusing partial owner audit")
    repos: list[str] = []
    for entry in entries:
        name = entry.get("nameWithOwner")
        if not isinstance(name, str) or not REPOSITORY.fullmatch(name):
            raise BaselineError(f"gh repo list {owner}: invalid repository name {name!r}")
        repo_owner, repo_slug = name.split("/", 1)
        if repo_owner.lower() != owner.lower() or repo_slug in {".", ".."}:
            raise BaselineError(f"gh repo list {owner}: unexpected repository owner in {name!r}")
        repos.append(name)
    return sorted(repos, key=str.lower)


def _drift_for(
    state: State, args: argparse.Namespace
) -> tuple[list[str], list[str], list[tuple[str, str, Record | None]]]:
    expected, notes, planned_writes = plan(state, args)
    found = state.report
    drift = [
        f"{key}: expected {json.dumps(value)}, found {json.dumps(found.get(key))}"
        for key, value in expected.items()
        if found.get(key) != value
    ]
    if problem := duplicates(state):
        drift.append(problem)
    drift += leftover_policies(state)
    return drift, notes, planned_writes


def _run_repository(repository: str, args: argparse.Namespace) -> tuple[Record, bool]:
    before = inspect(repository)
    if problem := duplicates(before):
        if args.apply:
            raise BaselineError(f"{problem}; nothing was changed")
        return {
            "repository": repository,
            "state": before.report,
            "notes": [],
            "drift": [problem],
            "planned_writes": [],
        }, True
    drift, notes, planned_writes = _drift_for(before, args)
    after = before
    applied = False
    if args.apply and drift:
        apply(before, args)
        after = inspect(repository)
        drift, notes, planned_writes = _drift_for(after, args)
        applied = True
    found = after.report
    result: Record = {"repository": repository, "state": found, "notes": notes, "drift": drift}
    if args.apply:
        result["changed"] = (
            {key: [before.report.get(key), value] for key, value in found.items() if before.report.get(key) != value}
            if applied
            else {}
        )
    else:
        result["planned_writes"] = [{"method": method, "path": path} for method, path, _ in planned_writes]
    return result, bool(drift)


def _run_owner(owner: str, args: argparse.Namespace) -> int:
    try:
        repositories = list_owner_repositories(owner)
    except BaselineError as error:
        sys.stderr.write(json.dumps({"ok": False, "error": str(error)}) + "\n")
        return 1

    def check_one(repo: str) -> tuple[Record, bool, bool]:
        try:
            report, has_drift = _run_repository(repo, args)
            return report, has_drift, False
        except BaselineError as error:
            return {"repository": repo, "ok": False, "error": str(error)}, False, True

    with ThreadPoolExecutor(max_workers=args.workers) as pool:
        outcomes = list(pool.map(check_one, repositories))
    outcomes.sort(key=lambda item: str(item[0]["repository"]).lower())
    drifted = sum(1 for _, has_drift, has_error in outcomes if not has_error and has_drift)
    errors = sum(1 for _, _, has_error in outcomes if has_error)
    clean = len(outcomes) - drifted - errors
    summary: Record = {
        "owner": owner,
        "total": len(outcomes),
        "clean": clean,
        "drifted": drifted,
        "errors": errors,
        "repositories": [report for report, _, _ in outcomes],
    }
    sys.stdout.write(json.dumps(summary, indent=2) + "\n")
    return 0 if drifted == 0 and errors == 0 else 1


def main(argv: Sequence[str] | None = None) -> int:
    """Parse CLI arguments and check or apply the GitHub repository settings baseline."""
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    if sys.version_info >= (3, 14):
        parser.suggest_on_error = True
    parser.add_argument("repository", nargs="?", metavar="OWNER/REPO", type=repository_name)
    parser.add_argument("--owner", metavar="OWNER", type=owner_name, help="check or apply all unarchived repos")
    parser.add_argument(
        "--workers", type=positive_int, default=8, help="concurrent workers for --owner mode (1-16, default: 8)"
    )
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument(
        "--apply", action="store_true", help="apply baseline settings before reading back (default: GET-only check)"
    )
    mode.add_argument("--check", action="store_true", help="only read back and compare (default; GET requests only)")
    parser.add_argument(
        "--disable", action="append", default=[], choices=FEATURES, help="turn a sidebar feature off (repeatable)"
    )
    parser.add_argument(
        "--skip-sha-pinning",
        action="store_true",
        help="leave the SHA-pin requirement as is while any uses: is unpinned",
    )
    args = parser.parse_args(argv)
    if bool(args.repository) == bool(args.owner):
        parser.error("specify either OWNER/REPO or --owner OWNER")
    if args.owner:
        return _run_owner(args.owner, args)
    try:
        result, has_drift = _run_repository(args.repository, args)
    except BaselineError as error:
        sys.stderr.write(json.dumps({"ok": False, "error": str(error)}) + "\n")
        return 1
    sys.stdout.write(json.dumps(result, indent=2) + "\n")
    return 1 if has_drift else 0


if __name__ == "__main__":
    raise SystemExit(main())
