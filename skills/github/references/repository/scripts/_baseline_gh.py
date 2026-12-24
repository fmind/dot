"""GitHub CLI (`gh`) subprocess, API, and read-only inspection helpers for settings_baseline.py."""

from __future__ import annotations

import json
import os
import shlex
import shutil
import subprocess
import sys
import threading
import urllib.parse
from pathlib import Path
from typing import Any

_SCRIPTS_DIR = str(Path(__file__).resolve().parent)
if _SCRIPTS_DIR not in sys.path:
    sys.path.insert(0, _SCRIPTS_DIR)

from _baseline_plan import (  # noqa: E402
    FEATURES,
    MERGE_POLICY,
    PUBLISHING_ENVIRONMENTS,
    RELEASE_TAGS,
    RULESET_NAME,
    TAG_RULESET_NAMES,
    BaselineError,
    ForbiddenError,
    NotFoundError,
    Record,
    State,
    as_record,
    as_records,
)

_STDERR_LOCK = threading.Lock()

TIMEOUT = 120
DEFAULT_BRANCH_RULES = frozenset({"deletion", "non_fast_forward", "required_linear_history"})
PLAN_GATED_403_MARKERS = (
    "upgrade to github ",
    "make this repository public to enable this feature",
    "not available on your current plan",
)


def _log_stderr(line: str) -> None:
    with _STDERR_LOCK:
        sys.stderr.write(line)
        sys.stderr.flush()


def gh(*args: str, body: object = None) -> str:
    """Run gh without a shell or prompts; a failure keeps gh's own error text."""
    executable = shutil.which("gh")
    if executable is None:
        raise BaselineError("gh is not on PATH; install it and run `gh auth login`.")
    command = [executable, *args]
    shown = shlex.join(["gh", *args])
    try:
        result = subprocess.run(
            command,
            input="" if body is None else json.dumps(body),
            capture_output=True,
            text=True,
            encoding="utf-8",
            errors="replace",
            env={**os.environ, "GH_PROMPT_DISABLED": "1"},
            timeout=TIMEOUT,
            check=False,
        )
    except subprocess.TimeoutExpired as error:
        raise BaselineError(f"{shown}: timed out after {TIMEOUT} s") from error
    except OSError as error:
        raise BaselineError(f"{shown}: failed to execute gh ({type(error).__name__})") from error
    if result.returncode:
        detail = result.stderr.strip() or result.stdout.strip() or f"exit status {result.returncode}"
        if "(HTTP 403)" in result.stderr and any(marker in result.stderr.lower() for marker in PLAN_GATED_403_MARKERS):
            error_type: type[BaselineError] = ForbiddenError
        elif "(HTTP 404)" in result.stderr:
            error_type = NotFoundError
        else:
            error_type = BaselineError
        raise error_type(f"{shown}: {detail}")
    return result.stdout


def api_get(path: str, *, paginate: bool = False, key: str | None = None) -> Any:
    """Fetch a GitHub API JSON endpoint via gh, optionally slurping paginated responses."""
    pages = ("--paginate", "--slurp") if paginate else ()
    try:
        parsed = json.loads(gh("api", "--method", "GET", *pages, path))
    except json.JSONDecodeError as error:
        raise BaselineError(f"GET {path}: gh returned invalid JSON") from error
    if not paginate:
        return parsed
    if not isinstance(parsed, list):
        raise BaselineError(f"{path}: expected a JSON array of pages")
    return [
        item
        for page in parsed
        for item in (as_records(as_record(page, path).get(key) or [], path) if key else as_records(page, path))
    ]


def enabled(path: str, *, no_content: bool = False) -> bool:
    """Read an endpoint that answers 404 while its feature is off."""
    try:
        if no_content:
            gh("api", "--method", "GET", path)
            return True
        return as_record(api_get(path), path).get("enabled") is True
    except NotFoundError:
        return False


def write(method: str, path: str, body: Record | None = None) -> None:
    """Log and execute one mutating GitHub API request via gh."""
    _log_stderr(f"{method} {path}\n")
    gh("api", "--method", method, *(("--input", "-") if body is not None else ()), path, body=body)


def deployment_policies(base: str, environment: str) -> tuple[bool, list[Record]]:
    """Return whether the `v*` tag policy exists, and every other policy, which still allows deployments."""
    encoded_env = urllib.parse.quote(environment, safe="")
    policies = api_get(
        f"{base}/environments/{encoded_env}/deployment-branch-policies?per_page=100",
        paginate=True,
        key="branch_policies",
    )
    if not isinstance(policies, list):
        raise BaselineError(f"{base}/environments/{encoded_env}: expected policy list")
    others: list[Record] = []
    matched = False
    for item in policies:
        if not isinstance(item, dict):
            raise BaselineError(f"{base}/environments/{encoded_env}: expected policy object")
        if (item.get("type"), item.get("name")) == ("tag", RELEASE_TAGS):
            matched = True
        else:
            others.append(item)
    return matched, others


def _ruleset_id(item: Record, base: str) -> int:
    ruleset_id = item.get("id")
    if not isinstance(ruleset_id, int) or isinstance(ruleset_id, bool):
        raise BaselineError(f"{base}/rulesets: unexpected ruleset id")
    return ruleset_id


def _has_complete_ruleset_detail(item: Record) -> bool:
    conditions = item.get("conditions")
    ref_name = conditions.get("ref_name") if isinstance(conditions, dict) else None
    return (
        isinstance(ref_name, dict) and isinstance(ref_name.get("include"), list) and isinstance(item.get("rules"), list)
    )


def _ruleset_detail(base: str, item: Record) -> Record:
    if _has_complete_ruleset_detail(item):
        return item
    ruleset_id = _ruleset_id(item, base)
    return as_record(
        api_get(f"{base}/rulesets/{ruleset_id}?includes_parents=true"),
        f"{base}/rulesets/{ruleset_id}",
    )


def _tag_ruleset_covers_releases(base: str, item: Record, detail_cache: dict[int, Record]) -> bool:
    if item.get("enforcement") != "active" or item.get("target") != "tag":
        return False
    ruleset_id = _ruleset_id(item, base)
    detail = detail_cache.setdefault(ruleset_id, _ruleset_detail(base, item))
    conditions = detail.get("conditions")
    ref_name = conditions.get("ref_name") if isinstance(conditions, dict) else None
    include = ref_name.get("include") if isinstance(ref_name, dict) else None
    exclude = ref_name.get("exclude") if isinstance(ref_name, dict) else None
    if not isinstance(include, list) or not any(pat in {"refs/tags/v*", "~ALL"} for pat in include):
        return False
    if exclude not in (None, []):
        return False
    rules = detail.get("rules")
    return isinstance(rules, list) and {"deletion", "update"} <= {
        rule.get("type") for rule in rules if isinstance(rule, dict)
    }


def _owned_detail(
    base: str, items_by_id: dict[int, Record], detail_cache: dict[int, Record], ruleset_id: int
) -> Record:
    if ruleset_id in detail_cache:
        return detail_cache[ruleset_id]
    item = items_by_id[ruleset_id]
    if _has_complete_ruleset_detail(item):
        return item
    return as_record(api_get(f"{base}/rulesets/{ruleset_id}"), f"{base}/rulesets/{ruleset_id}")


def _inspect_rulesets(base: str, report: Record) -> tuple[list[int], list[int], dict[int, Record], dict[int, Record]]:
    rulesets = api_get(f"{base}/rulesets?includes_parents=true&per_page=100", paginate=True)
    repo_rulesets = [item for item in rulesets if item.get("source_type", "Repository") == "Repository"]
    items_by_id: dict[int, Record] = {
        _ruleset_id(item, base): as_record(item, f"{base}/rulesets") for item in repo_rulesets
    }
    owned = [
        _ruleset_id(item, base)
        for item in repo_rulesets
        if item.get("target", "branch") == "branch" and item.get("name") == RULESET_NAME
    ]
    owned_tags = [
        _ruleset_id(item, base)
        for item in repo_rulesets
        if item.get("target") == "tag" and item.get("name") in TAG_RULESET_NAMES
    ]
    detail_cache: dict[int, Record] = {}
    report["rulesets"] = [{key: item.get(key) for key in ("id", "name", "enforcement")} for item in rulesets]
    report["release_tags_protected"] = any(_tag_ruleset_covers_releases(base, item, detail_cache) for item in rulesets)
    return owned, owned_tags, items_by_id, detail_cache


def _inspect_actions(base: str, *, public: bool, report: Record) -> Record:
    actions = as_record(api_get(f"{base}/actions/permissions"), f"{base}/actions/permissions")
    report |= {
        "actions_enabled": actions.get("enabled"),
        "allowed_actions": actions.get("allowed_actions"),
        "sha_pinning_required": actions.get("sha_pinning_required"),
    }
    if actions.get("enabled") is True:
        workflow = as_record(api_get(f"{base}/actions/permissions/workflow"), f"{base}/actions/permissions/workflow")
        report |= {
            key: workflow.get(key) for key in ("default_workflow_permissions", "can_approve_pull_request_reviews")
        }
        if public:
            approval = as_record(
                api_get(f"{base}/actions/permissions/fork-pr-contributor-approval"),
                f"{base}/actions/permissions/fork-pr-contributor-approval",
            )
            report["fork_pr_approval_policy"] = approval.get("approval_policy")
    return actions


def _inspect_publishing(
    base: str, *, public: bool, report: Record
) -> tuple[dict[str, Record], dict[str, list[Record]], set[str], bool, bool, bool]:
    environments: dict[str, Record] = {}
    environments_available = True
    try:
        environments = {
            str(item.get("name")): item
            for item in api_get(f"{base}/environments?per_page=100", paginate=True, key="environments")
            if item.get("name") in PUBLISHING_ENVIRONMENTS
        }
    except ForbiddenError:
        if public:
            raise
        environments_available = False
    report["releases"] = bool(as_records(api_get(f"{base}/releases?per_page=1"), "releases"))
    # A published release or a publishing environment shows the repository ships GitHub releases.
    publishes = report["releases"] is True or bool(environments)
    immutable_releases_available = True
    if public or publishes:
        try:
            report["immutable_releases"] = enabled(f"{base}/immutable-releases")
        except ForbiddenError:
            if public:
                raise
            immutable_releases_available = False
    other_policies: dict[str, list[Record]] = {}
    missing_tag_policies: set[str] = set()
    for name, environment in environments.items():
        policy = environment.get("deployment_branch_policy")
        custom = isinstance(policy, dict) and policy.get("custom_branch_policies") is True
        release_tags, other_policies[name] = deployment_policies(base, name) if custom else (False, [])
        if not release_tags:
            missing_tag_policies.add(name)
        report[f"environment.{name}.release_tags_only"] = release_tags and not other_policies[name]
    return (
        environments,
        other_policies,
        missing_tag_policies,
        publishes,
        environments_available,
        immutable_releases_available,
    )


def _inspect_protection(
    base: str, repo: Record, *, public: bool, report: Record
) -> tuple[list[int], list[int], bool, Record | None, Record | None]:
    try:
        owned, owned_tags, items_by_id, detail_cache = _inspect_rulesets(base, report)
        branch = repo.get("default_branch")
        if not isinstance(branch, str) or not branch:
            raise BaselineError(f"{base}: missing default_branch")
        # Effective rules merge organization and repository rulesets.
        encoded_branch = urllib.parse.quote(branch, safe="")
        rules = api_get(f"{base}/rules/branches/{encoded_branch}?per_page=100", paginate=True)
        report["default_branch_protected"] = {rule.get("type") for rule in rules} >= DEFAULT_BRANCH_RULES
        owned_detail = (
            _owned_detail(base, items_by_id, detail_cache, owned[0])
            if len(owned) == 1 and report["default_branch_protected"] is not True
            else None
        )
        owned_tag_detail = (
            _owned_detail(base, items_by_id, detail_cache, owned_tags[0])
            if len(owned_tags) == 1 and report["release_tags_protected"] is not True
            else None
        )
    except ForbiddenError:
        if public:
            raise
        return [], [], False, None, None
    return owned, owned_tags, True, owned_detail, owned_tag_detail


def inspect(repository: str) -> State:
    """Read everything with GET requests only; any failed read stops the run before a decision depends on it."""
    base = f"repos/{repository}"
    repo = as_record(api_get(base), base)
    public = repo.get("visibility") == "public"
    raw_analysis = repo.get("security_and_analysis")
    analysis: dict[Any, Any] = raw_analysis if isinstance(raw_analysis, dict) else {}

    def status(name: str) -> object:
        value = analysis.get(name)
        return value.get("status") if isinstance(value, dict) else None

    report: Record = {
        "visibility": repo.get("visibility"),
        "default_branch": repo.get("default_branch"),
        **{key: repo.get(key) for key in MERGE_POLICY},
        **{f"has_{feature}": repo.get(f"has_{feature}") for feature in FEATURES},
        "secret_scanning": status("secret_scanning"),
        "secret_scanning_push_protection": status("secret_scanning_push_protection"),
        "vulnerability_alerts": enabled(f"{base}/vulnerability-alerts", no_content=True),
        "automated_security_fixes": enabled(f"{base}/automated-security-fixes"),
    }
    actions = _inspect_actions(base, public=public, report=report)
    (
        environments,
        other_policies,
        missing_tag_policies,
        publishes,
        environments_available,
        immutable_releases_available,
    ) = _inspect_publishing(base, public=public, report=report)
    if public:
        pvr_path = f"{base}/private-vulnerability-reporting"
        report["private_vulnerability_reporting"] = as_record(api_get(pvr_path), pvr_path).get("enabled")
    owned, owned_tags, rulesets_available, owned_detail, owned_tag_detail = _inspect_protection(
        base, repo, public=public, report=report
    )
    return State(
        repository=repository,
        public=public,
        secret_scanning=public or bool(status("secret_scanning")),
        actions=actions,
        environments=environments,
        publishes=publishes,
        other_policies=other_policies,
        owned_rulesets=owned,
        owned_tag_rulesets=owned_tags,
        report=report,
        missing_tag_policies=frozenset(missing_tag_policies),
        rulesets_available=rulesets_available,
        environments_available=environments_available,
        immutable_releases_available=immutable_releases_available,
        owned_ruleset_detail=owned_detail,
        owned_tag_ruleset_detail=owned_tag_detail,
    )
