"""Apply or check the solo-maintainer GitHub settings baseline for one repository through gh."""

import argparse
import json
import os
import re
import shlex
import shutil
import subprocess
import sys
import urllib.parse
from dataclasses import dataclass
from typing import Any

Record = dict[str, object]

TIMEOUT = 120
FEATURES = ("issues", "wiki", "projects", "discussions")
PUBLISHING_ENVIRONMENTS = ("pypi", "release")
RELEASE_TAGS = "v*"
RULESET_NAME = "Protect default branch"
TAG_RULESET_NAME = "Protect release tags"
TAG_RULESET_NAMES = frozenset({TAG_RULESET_NAME, "Immutable release tags", "Immutable version tags"})
# Blocks deletion and force pushes without requiring pull requests or signatures, so direct pushes keep working.
RULESET: Record = {
    "name": RULESET_NAME,
    "target": "branch",
    "enforcement": "active",
    "conditions": {"ref_name": {"include": ["~DEFAULT_BRANCH"], "exclude": []}},
    "rules": [{"type": "deletion"}, {"type": "non_fast_forward"}],
    "bypass_actors": [{"actor_id": 5, "actor_type": "RepositoryRole", "bypass_mode": "always"}],
}
# Blocks deleting, updating, or force-pushing v* release tags before or after release publication.
TAG_RULESET: Record = {
    "name": TAG_RULESET_NAME,
    "target": "tag",
    "enforcement": "active",
    "conditions": {"ref_name": {"include": ["refs/tags/v*"], "exclude": []}},
    "rules": [{"type": "deletion"}, {"type": "update"}, {"type": "non_fast_forward"}],
    "bypass_actors": [{"actor_id": 5, "actor_type": "RepositoryRole", "bypass_mode": "always"}],
}
MERGE_FLAGS = (
    "--delete-branch-on-merge",
    "--enable-squash-merge",
    "--squash-merge-commit-message",
    "pr-title-description",
    "--enable-merge-commit=false",
    "--enable-rebase-merge=false",
    "--allow-update-branch",
)
MERGE_POLICY: Record = {
    "delete_branch_on_merge": True,
    "allow_squash_merge": True,
    "allow_merge_commit": False,
    "allow_rebase_merge": False,
    "allow_update_branch": True,
    "squash_merge_commit_title": "PR_TITLE",
    "squash_merge_commit_message": "PR_BODY",
}
REPOSITORY = re.compile(r"[A-Za-z0-9_-]+/[A-Za-z0-9._-]+")


class BaselineError(Exception):
    """A failed gh call or an unsafe state that must stop the run."""


class NotFoundError(BaselineError):
    """gh answered HTTP 404."""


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
            env={**os.environ, "GH_PROMPT_DISABLED": "1"},
            timeout=TIMEOUT,
            check=False,
        )
    except subprocess.TimeoutExpired as error:
        raise BaselineError(f"{shown}: timed out after {TIMEOUT} s") from error
    if result.returncode:
        detail = result.stderr.strip() or result.stdout.strip() or f"exit status {result.returncode}"
        error_type = NotFoundError if "(HTTP 404)" in result.stderr else BaselineError
        raise error_type(f"{shown}: {detail}")
    return result.stdout


def _as_record(value: object, where: str) -> Record:
    if not isinstance(value, dict):
        raise BaselineError(f"{where}: expected a JSON object")
    return value


def _as_records(value: object, where: str) -> list[Record]:
    if not isinstance(value, list):
        raise BaselineError(f"{where}: expected a JSON array")
    return [_as_record(item, where) for item in value]


def api_get(path: str, *, paginate: bool = False, key: str | None = None) -> Any:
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
        for item in (_as_records(_as_record(page, path).get(key) or [], path) if key else _as_records(page, path))
    ]


def enabled(path: str, *, no_content: bool = False) -> bool:
    """Read an endpoint that answers 404 while its feature is off."""
    try:
        if no_content:
            gh("api", "--method", "GET", path)
            return True
        return _as_record(api_get(path), path).get("enabled") is True
    except NotFoundError:
        return False


def write(method: str, path: str, body: Record | None = None) -> None:
    sys.stderr.write(f"{method} {path}\n")
    gh("api", "--method", method, *(("--input", "-") if body is not None else ()), path, body=body)


@dataclass(frozen=True)
class State:
    """Repository facts that drive the decisions, plus the flat read-back that is printed and compared."""

    repository: str
    public: bool
    secret_scanning: bool
    actions: Record
    environments: dict[str, Record]
    publishes: bool
    other_policies: dict[str, list[Record]]
    owned_rulesets: list[int]
    owned_tag_rulesets: list[int]
    report: Record


def deployment_policies(base: str, environment: str) -> tuple[bool, list[Record]]:
    """Return whether the `v*` tag policy exists, and every other policy, which still allows deployments."""
    policies = api_get(
        f"{base}/environments/{environment}/deployment-branch-policies?per_page=100",
        paginate=True,
        key="branch_policies",
    )
    others = [item for item in policies if (item.get("type"), item.get("name")) != ("tag", RELEASE_TAGS)]
    return len(others) < len(policies), others


def _ruleset_id(item: Record, base: str) -> int:
    ruleset_id = item.get("id")
    if not isinstance(ruleset_id, int) or isinstance(ruleset_id, bool):
        raise BaselineError(f"{base}/rulesets: unexpected ruleset id")
    return ruleset_id


def _tag_ruleset_covers_releases(base: str, item: Record) -> bool:
    if item.get("enforcement") != "active" or item.get("target") != "tag":
        return False
    detail = (
        item
        if ("conditions" in item and "rules" in item)
        else _as_record(
            api_get(f"{base}/rulesets/{_ruleset_id(item, base)}?includes_parents=true"),
            f"{base}/rulesets/{item.get('id')}",
        )
    )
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


def _inspect_rulesets(base: str, report: Record) -> tuple[list[int], list[int]]:
    rulesets = api_get(f"{base}/rulesets?includes_parents=true&per_page=100", paginate=True)
    repo_rulesets = [item for item in rulesets if item.get("source_type", "Repository") == "Repository"]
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
    report["rulesets"] = [{key: item.get(key) for key in ("id", "name", "enforcement")} for item in rulesets]
    report["release_tags_protected"] = any(_tag_ruleset_covers_releases(base, item) for item in rulesets)
    return owned, owned_tags


def _inspect_code_scanning(base: str, report: Record) -> None:
    cs_path = f"{base}/code-scanning/default-setup"
    try:
        report["code_scanning_default"] = _as_record(api_get(cs_path), cs_path).get("state")
    except NotFoundError:
        report["code_scanning_default"] = None


def inspect(repository: str) -> State:
    """Read everything with GET requests only; any failed read stops the run before a decision depends on it."""
    base = f"repos/{repository}"
    repo = _as_record(api_get(base), base)
    public = repo.get("visibility") == "public"
    raw_analysis = repo.get("security_and_analysis")
    analysis: Record = raw_analysis if isinstance(raw_analysis, dict) else {}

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
    actions = _as_record(api_get(f"{base}/actions/permissions"), f"{base}/actions/permissions")
    report |= {
        "actions_enabled": actions.get("enabled"),
        "allowed_actions": actions.get("allowed_actions"),
        "sha_pinning_required": actions.get("sha_pinning_required"),
    }
    if actions.get("enabled") is True:
        workflow = _as_record(api_get(f"{base}/actions/permissions/workflow"), f"{base}/actions/permissions/workflow")
        report |= {
            key: workflow.get(key) for key in ("default_workflow_permissions", "can_approve_pull_request_reviews")
        }
        if public:
            approval = _as_record(
                api_get(f"{base}/actions/permissions/fork-pr-contributor-approval"),
                f"{base}/actions/permissions/fork-pr-contributor-approval",
            )
            report["fork_pr_approval_policy"] = approval.get("approval_policy")
    environments: dict[str, Record] = {}
    other_policies: dict[str, list[Record]] = {}
    owned: list[int] = []
    owned_tags: list[int] = []
    publishes = False
    if public:
        environments = {
            str(item.get("name")): item
            for item in api_get(f"{base}/environments?per_page=100", paginate=True, key="environments")
            if item.get("name") in PUBLISHING_ENVIRONMENTS
        }
        report["releases"] = bool(_as_records(api_get(f"{base}/releases?per_page=1"), "releases"))
        # A published release or a publishing environment shows the repository ships GitHub releases.
        publishes = report["releases"] is True or bool(environments)
        report["immutable_releases"] = enabled(f"{base}/immutable-releases")
        for name, environment in environments.items():
            policy = environment.get("deployment_branch_policy")
            custom = isinstance(policy, dict) and policy.get("custom_branch_policies") is True
            release_tags, other_policies[name] = deployment_policies(base, name) if custom else (False, [])
            report[f"environment.{name}.release_tags_only"] = release_tags and not other_policies[name]
        pvr_path = f"{base}/private-vulnerability-reporting"
        report["private_vulnerability_reporting"] = _as_record(api_get(pvr_path), pvr_path).get("enabled")
        if actions.get("enabled") is True:
            _inspect_code_scanning(base, report)
        owned, owned_tags = _inspect_rulesets(base, report)
        branch = repo.get("default_branch")
        if not isinstance(branch, str) or not branch:
            raise BaselineError(f"{base}: missing default_branch")
        # Effective rules merge organization and repository rulesets.
        encoded_branch = urllib.parse.quote(branch, safe="")
        rules = api_get(f"{base}/rules/branches/{encoded_branch}?per_page=100", paginate=True)
        report["default_branch_protected"] = {"deletion", "non_fast_forward"} <= {rule.get("type") for rule in rules}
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
    )


def environment_body(name: str, environment: Record) -> Record:
    """PUT replaces an environment's settings, so carry its reviewers and wait timer forward."""
    rules = _as_records(environment.get("protection_rules") or [], name)
    timers = [rule.get("wait_timer") for rule in rules if rule.get("type") == "wait_timer"]
    reviewer_rules = [rule for rule in rules if rule.get("type") == "required_reviewers"]
    reviewers: list[Record] = []
    for rule in reviewer_rules:
        for item in _as_records(rule.get("reviewers") or [], name):
            reviewer = _as_record(item.get("reviewer"), name)
            reviewer_id = reviewer.get("id")
            if (
                item.get("type") not in {"User", "Team"}
                or not isinstance(reviewer_id, int)
                or isinstance(reviewer_id, bool)
            ):
                raise BaselineError(f"environment {name}: unexpected reviewer shape; refusing to drop it")
            reviewers.append({"type": item["type"], "id": reviewer_id})
    bypass = environment.get("can_admins_bypass")
    return {
        "wait_timer": (timers[0] if timers else None) or 0,
        "prevent_self_review": (reviewer_rules[0].get("prevent_self_review") if reviewer_rules else None) is True,
        "can_admins_bypass": bypass if isinstance(bypass, bool) else True,
        "reviewers": reviewers or None,
        "deployment_branch_policy": {"protected_branches": False, "custom_branch_policies": True},
    }


def duplicates(state: State) -> str | None:
    if len(state.owned_rulesets) >= 2:
        ids = ", ".join(str(item) for item in state.owned_rulesets)
        return f"duplicate {RULESET_NAME!r} rulesets {ids}: delete extras only with the user's approval, then rerun"
    if len(state.owned_tag_rulesets) >= 2:
        ids = ", ".join(str(item) for item in state.owned_tag_rulesets)
        return f"duplicate {TAG_RULESET_NAME!r} rulesets {ids}: delete extras only with the user's approval, then rerun"
    return None


def leftover_policies(state: State) -> list[str]:
    """Name the policies the baseline never deletes: each still lets its branch or tag deploy."""
    problems: list[str] = []
    for name, policies in state.other_policies.items():
        if policies:
            found = ", ".join(f"{item.get('type')} {item.get('name')!r} id {item.get('id')}" for item in policies)
            path = f"repos/{state.repository}/environments/{name}/deployment-branch-policies/ID"
            problems.append(
                f"environment {name}: policies other than tag {RELEASE_TAGS!r} still allow deployments ({found}); "
                f"delete each only with the user's approval (`gh api --method DELETE {path}`), then rerun"
            )
    return problems


def _plan_actions(
    state: State,
    base: str,
    *,
    skip_sha_pinning: bool,
    expected: Record,
    notes: list[str],
    writes: list[tuple[str, str, Record | None]],
) -> None:
    if state.actions.get("enabled") is not True:
        notes.append("GitHub Actions is disabled; Actions hardening left untouched")
        return
    if not skip_sha_pinning:
        expected["sha_pinning_required"] = True
        body: Record = {"enabled": True, "allowed_actions": state.actions.get("allowed_actions")}
        writes.append(
            (
                "PUT",
                f"{base}/actions/permissions",
                {k: v for k, v in body.items() if v is not None} | {"sha_pinning_required": True},
            )
        )
    expected |= {"default_workflow_permissions": "read", "can_approve_pull_request_reviews": False}
    writes.append(
        (
            "PUT",
            f"{base}/actions/permissions/workflow",
            {"default_workflow_permissions": "read", "can_approve_pull_request_reviews": False},
        )
    )
    if state.public:
        expected["fork_pr_approval_policy"] = "all_external_contributors"
        writes.append(
            (
                "PUT",
                f"{base}/actions/permissions/fork-pr-contributor-approval",
                {"approval_policy": "all_external_contributors"},
            )
        )


def _plan_public_security(
    state: State,
    base: str,
    expected: Record,
    notes: list[str],
    writes: list[tuple[str, str, Record | None]],
    *,
    skip_code_scanning: bool = False,
) -> None:
    expected |= {"private_vulnerability_reporting": True, "default_branch_protected": True}
    writes.append(("PUT", f"{base}/private-vulnerability-reporting", None))
    if skip_code_scanning:
        notes.append("CodeQL default setup skipped (--skip-code-scanning or advanced setup workflow)")
    elif state.actions.get("enabled") is True:
        cs_state = state.report.get("code_scanning_default")
        if cs_state in {"not-configured", "configured"}:
            expected["code_scanning_default"] = "configured"
            if cs_state == "not-configured":
                writes.append(("PATCH", f"{base}/code-scanning/default-setup", {"state": "configured"}))
        elif cs_state is None:
            notes.append("CodeQL default setup is unavailable for this repository; left unchanged")
    if state.owned_rulesets:
        writes.append(("PUT", f"{base}/rulesets/{state.owned_rulesets[0]}", RULESET))
    elif state.report.get("default_branch_protected") is True:
        notes.append("another ruleset already blocks deletion and force pushes on the default branch")
    else:
        writes.append(("POST", f"{base}/rulesets", RULESET))
    if state.publishes:
        expected["release_tags_protected"] = True
        if state.owned_tag_rulesets:
            writes.append(("PUT", f"{base}/rulesets/{state.owned_tag_rulesets[0]}", TAG_RULESET))
        elif state.report.get("release_tags_protected") is True:
            notes.append("another active tag ruleset already protects release tags")
        else:
            writes.append(("POST", f"{base}/rulesets", TAG_RULESET))


def _plan(state: State, args: argparse.Namespace) -> tuple[Record, list[str], list[tuple[str, str, Record | None]]]:
    """Compute desired read-back expectations, skip notes, and idempotent API writes from one decision tree."""
    base = f"repos/{state.repository}"
    expected: Record = {
        **MERGE_POLICY,
        **{f"has_{f}": False for f in args.disable},
        "vulnerability_alerts": True,
        "automated_security_fixes": True,
    }
    notes: list[str] = []
    writes: list[tuple[str, str, Record | None]] = [
        ("PUT", f"{base}/vulnerability-alerts", None),
        ("PUT", f"{base}/automated-security-fixes", None),
    ]
    if state.secret_scanning:
        expected |= {"secret_scanning": "enabled", "secret_scanning_push_protection": "enabled"}
    else:
        notes.append("secret scanning is unavailable (no security_and_analysis.secret_scanning); left unchanged")
    # Only touch Actions when it is on: this endpoint's `enabled` field would switch it on.
    _plan_actions(state, base, skip_sha_pinning=args.skip_sha_pinning, expected=expected, notes=notes, writes=writes)
    if not state.public:
        notes.append("private repository: fork PR approval, releases, vulnerability reporting, and rulesets skipped")
        return expected, notes, writes
    if state.publishes:
        expected["immutable_releases"] = True
        writes.append(("PUT", f"{base}/immutable-releases", None))
        for name, environment in state.environments.items():
            expected[f"environment.{name}.release_tags_only"] = True
            writes.append(("PUT", f"{base}/environments/{name}", environment_body(name, environment)))
    else:
        notes.append("no GitHub release or pypi/release environment yet; immutable releases skipped")
    _plan_public_security(
        state, base, expected, notes, writes, skip_code_scanning=bool(getattr(args, "skip_code_scanning", False))
    )
    return expected, notes, writes


def apply(state: State, args: argparse.Namespace) -> bool:
    """Change only what the baseline owns; return True when async CodeQL default setup was queued."""
    if problem := duplicates(state):
        raise BaselineError(f"{problem}; nothing was changed")
    _, _, writes = _plan(state, args)
    flags = [*MERGE_FLAGS, *(f"--enable-{feature}=false" for feature in args.disable)]
    if state.secret_scanning:
        flags += ["--enable-secret-scanning", "--enable-secret-scanning-push-protection"]
    sys.stderr.write(shlex.join(["gh", "repo", "edit", state.repository, *flags]) + "\n")
    gh("repo", "edit", state.repository, *flags)
    base = f"repos/{state.repository}"
    code_scanning_queued = False
    for method, path, body in writes:
        write(method, path, body)
        if method == "PATCH" and path == f"{base}/code-scanning/default-setup":
            code_scanning_queued = True
        if state.public and state.publishes and path.startswith(f"{base}/environments/"):
            env_name = path.rsplit("/", 1)[-1]
            if not deployment_policies(base, env_name)[0]:
                write("POST", f"{path}/deployment-branch-policies", {"name": RELEASE_TAGS, "type": "tag"})
    return code_scanning_queued


def expectations(state: State, args: argparse.Namespace) -> tuple[Record, list[str]]:
    """Return the expected read-back values and notes about settings left unchanged."""
    expected, notes, _ = _plan(state, args)
    return expected, notes


def repository_name(value: str) -> str:
    if not REPOSITORY.fullmatch(value) or value.split("/", 1)[1] in {".", ".."}:
        raise argparse.ArgumentTypeError(f"expected OWNER/REPO, got {value!r}")
    return value


def main(argv: list[str] | None = None) -> int:
    parser_kwargs: dict[str, Any] = {"suggest_on_error": True} if sys.version_info >= (3, 14) else {}
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False, **parser_kwargs)
    parser.add_argument("repository", metavar="OWNER/REPO", type=repository_name)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument(
        "--apply", action="store_true", help="apply baseline settings before reading back (default: GET-only check)"
    )
    mode.add_argument("--check", action="store_true", help="only read back and compare (default; GET requests only)")
    parser.add_argument(
        "--disable", action="append", default=[], choices=FEATURES, help="turn a sidebar feature off (repeatable)"
    )
    parser.add_argument(
        "--skip-code-scanning",
        action="store_true",
        help="leave CodeQL default setup untouched (for repositories using CodeQL Advanced Setup workflows)",
    )
    parser.add_argument(
        "--skip-sha-pinning",
        action="store_true",
        help="leave the SHA-pin requirement as is while any uses: is unpinned",
    )
    args = parser.parse_args(argv)
    code_scanning_queued = False
    try:
        before = after = inspect(args.repository)
        if args.apply:
            code_scanning_queued = apply(before, args)
            after = inspect(args.repository)
    except BaselineError as error:
        sys.stderr.write(f"error: {error}\n")
        return 1
    expected, notes, planned_writes = _plan(after, args)
    found = after.report
    if code_scanning_queued and found.get("code_scanning_default") == "not-configured":
        notes.append("CodeQL default setup queued asynchronously (HTTP 202); rerun --check once setup completes")
        expected.pop("code_scanning_default", None)
    drift = [
        f"{key}: expected {json.dumps(value)}, found {json.dumps(found.get(key))}"
        for key, value in expected.items()
        if found.get(key) != value
    ]
    problem = duplicates(after)
    if problem:
        drift.append(problem)
    drift += leftover_policies(after)
    result: Record = {"repository": args.repository, "state": found, "notes": notes, "drift": drift}
    if args.apply:
        result["changed"] = {
            key: [before.report.get(key), value] for key, value in found.items() if before.report.get(key) != value
        }
    else:
        result["planned_writes"] = [{"method": method, "path": path} for method, path, _ in planned_writes]
    sys.stdout.write(json.dumps(result, indent=2) + "\n")
    return 1 if drift else 0


if __name__ == "__main__":
    raise SystemExit(main())
