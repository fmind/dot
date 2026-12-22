"""Pure baseline constants, State dataclass, and planning helpers for settings_baseline.py."""

from __future__ import annotations

import json
from collections.abc import Mapping
from dataclasses import dataclass
from types import MappingProxyType
from typing import Protocol

Record = dict[str, object]

FEATURES = ("issues", "wiki", "projects", "discussions")
PUBLISHING_ENVIRONMENTS = ("pypi", "release")
RELEASE_TAGS = "v*"
RULESET_NAME = "Protect default branch"
TAG_RULESET_NAME = "Protect release tags"
TAG_RULESET_NAMES = frozenset({TAG_RULESET_NAME, "Immutable release tags", "Immutable version tags"})
# Blocks deletion and force pushes without requiring pull requests or signatures, so direct pushes keep working.
RULESET: Mapping[str, object] = MappingProxyType(
    {
        "name": RULESET_NAME,
        "target": "branch",
        "enforcement": "active",
        "conditions": {"ref_name": {"include": ["~DEFAULT_BRANCH"], "exclude": []}},
        "rules": [{"type": "deletion"}, {"type": "non_fast_forward"}],
        "bypass_actors": [{"actor_id": 5, "actor_type": "RepositoryRole", "bypass_mode": "always"}],
    }
)
# Blocks deleting, updating, or force-pushing v* release tags before or after release publication.
TAG_RULESET: Mapping[str, object] = MappingProxyType(
    {
        "name": TAG_RULESET_NAME,
        "target": "tag",
        "enforcement": "active",
        "conditions": {"ref_name": {"include": ["refs/tags/v*"], "exclude": []}},
        "rules": [{"type": "deletion"}, {"type": "update"}, {"type": "non_fast_forward"}],
        "bypass_actors": [{"actor_id": 5, "actor_type": "RepositoryRole", "bypass_mode": "always"}],
    }
)
MERGE_FLAGS = (
    "--delete-branch-on-merge",
    "--enable-squash-merge",
    "--squash-merge-commit-message",
    "pr-title-description",
    "--enable-merge-commit=false",
    "--enable-rebase-merge=false",
    "--allow-update-branch",
)
MERGE_POLICY: Mapping[str, object] = MappingProxyType(
    {
        "delete_branch_on_merge": True,
        "allow_squash_merge": True,
        "allow_merge_commit": False,
        "allow_rebase_merge": False,
        "allow_update_branch": True,
        "squash_merge_commit_title": "PR_TITLE",
        "squash_merge_commit_message": "PR_BODY",
    }
)


class BaselineOptions(Protocol):
    """Typed CLI options consumed by baseline planning."""

    disable: list[str]
    skip_sha_pinning: bool
    skip_code_scanning: bool


class BaselineError(Exception):
    """A failed gh call or an unsafe state that must stop the run."""


class NotFoundError(BaselineError):
    """gh answered HTTP 404."""


def as_record(value: object, where: str) -> Record:
    """Validate that value is a JSON object dict and return it."""
    if not isinstance(value, dict):
        raise BaselineError(f"{where}: expected a JSON object")
    return dict(value)


def as_records(value: object, where: str) -> list[Record]:
    """Validate that value is a JSON array of objects and return it."""
    if not isinstance(value, list):
        raise BaselineError(f"{where}: expected a JSON array")
    return [as_record(item, where) for item in value]


@dataclass(frozen=True, slots=True)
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
    missing_tag_policies: frozenset[str] = frozenset()


def environment_body(name: str, environment: Record) -> Record:
    """PUT replaces an environment's settings, so carry its reviewers and wait timer forward."""
    rules = as_records(environment.get("protection_rules") or [], name)
    timers = [rule.get("wait_timer") for rule in rules if rule.get("type") == "wait_timer"]
    raw_timer = timers[0] if timers else 0
    if raw_timer is None:
        wait_timer = 0
    elif isinstance(raw_timer, bool) or not isinstance(raw_timer, int) or raw_timer < 0:
        raise BaselineError(f"environment {name}: invalid wait_timer value {raw_timer!r}")
    else:
        wait_timer = raw_timer
    reviewer_rules = [rule for rule in rules if rule.get("type") == "required_reviewers"]
    reviewers: list[Record] = []
    for rule in reviewer_rules:
        for item in as_records(rule.get("reviewers") or [], name):
            reviewer = as_record(item.get("reviewer"), name)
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
        "wait_timer": wait_timer,
        "prevent_self_review": (reviewer_rules[0].get("prevent_self_review") if reviewer_rules else None) is True,
        "can_admins_bypass": bypass if isinstance(bypass, bool) else True,
        "reviewers": reviewers or None,
        "deployment_branch_policy": {"protected_branches": False, "custom_branch_policies": True},
    }


def duplicates(state: State) -> str | None:
    """Report duplicate repository-owned rulesets that require manual cleanup."""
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


def _copy_ruleset(template: Mapping[str, object]) -> Record:
    return dict(json.loads(json.dumps(dict(template))))


@dataclass(slots=True)
class _PlanDraft:
    expected: Record
    notes: list[str]
    writes: list[tuple[str, str, Record | None]]


def _plan_actions(state: State, base: str, draft: _PlanDraft, *, skip_sha_pinning: bool) -> None:
    if state.actions.get("enabled") is not True:
        draft.notes.append("GitHub Actions is disabled; Actions hardening left untouched")
        return
    if not skip_sha_pinning:
        draft.expected["sha_pinning_required"] = True
        body: Record = {"enabled": True, "allowed_actions": state.actions.get("allowed_actions")}
        draft.writes.append(
            (
                "PUT",
                f"{base}/actions/permissions",
                {k: v for k, v in body.items() if v is not None} | {"sha_pinning_required": True},
            )
        )
    draft.expected |= {"default_workflow_permissions": "read", "can_approve_pull_request_reviews": False}
    draft.writes.append(
        (
            "PUT",
            f"{base}/actions/permissions/workflow",
            {"default_workflow_permissions": "read", "can_approve_pull_request_reviews": False},
        )
    )
    if state.public:
        draft.expected["fork_pr_approval_policy"] = "all_external_contributors"
        draft.writes.append(
            (
                "PUT",
                f"{base}/actions/permissions/fork-pr-contributor-approval",
                {"approval_policy": "all_external_contributors"},
            )
        )


def _plan_code_scanning(state: State, base: str, draft: _PlanDraft, *, skip_code_scanning: bool) -> None:
    if skip_code_scanning:
        draft.notes.append("CodeQL default setup skipped (--skip-code-scanning or advanced setup workflow)")
        return
    if state.actions.get("enabled") is not True:
        return
    cs_state = state.report.get("code_scanning_default")
    if cs_state in {"not-configured", "configured"}:
        draft.expected["code_scanning_default"] = "configured"
        if cs_state == "not-configured":
            draft.writes.append(("PATCH", f"{base}/code-scanning/default-setup", {"state": "configured"}))
    elif cs_state is None:
        draft.notes.append("CodeQL default setup is unavailable for this repository; left unchanged")


def _plan_public_security(state: State, base: str, draft: _PlanDraft, *, skip_code_scanning: bool = False) -> None:
    draft.expected |= {"private_vulnerability_reporting": True, "default_branch_protected": True}
    draft.writes.append(("PUT", f"{base}/private-vulnerability-reporting", None))
    _plan_code_scanning(state, base, draft, skip_code_scanning=skip_code_scanning)
    if state.owned_rulesets:
        draft.writes.append(("PUT", f"{base}/rulesets/{state.owned_rulesets[0]}", _copy_ruleset(RULESET)))
    elif state.report.get("default_branch_protected") is True:
        draft.notes.append("another ruleset already blocks deletion and force pushes on the default branch")
    else:
        draft.writes.append(("POST", f"{base}/rulesets", _copy_ruleset(RULESET)))
    if state.publishes:
        draft.expected["release_tags_protected"] = True
        if state.owned_tag_rulesets:
            draft.writes.append(("PUT", f"{base}/rulesets/{state.owned_tag_rulesets[0]}", _copy_ruleset(TAG_RULESET)))
        elif state.report.get("release_tags_protected") is True:
            draft.notes.append("another active tag ruleset already protects release tags")
        else:
            draft.writes.append(("POST", f"{base}/rulesets", _copy_ruleset(TAG_RULESET)))


def plan(state: State, args: BaselineOptions) -> tuple[Record, list[str], list[tuple[str, str, Record | None]]]:
    """Compute desired read-back expectations, skip notes, and idempotent API writes from one decision tree."""
    base = f"repos/{state.repository}"
    draft = _PlanDraft(
        expected={
            **MERGE_POLICY,
            **{f"has_{f}": False for f in args.disable},
            "vulnerability_alerts": True,
            "automated_security_fixes": True,
        },
        notes=[],
        writes=[
            ("PUT", f"{base}/vulnerability-alerts", None),
            ("PUT", f"{base}/automated-security-fixes", None),
        ],
    )
    if state.secret_scanning:
        draft.expected |= {"secret_scanning": "enabled", "secret_scanning_push_protection": "enabled"}
    else:
        draft.notes.append("secret scanning is unavailable (no security_and_analysis.secret_scanning); left unchanged")
    # Only touch Actions when it is on: this endpoint's `enabled` field would switch it on.
    _plan_actions(state, base, draft, skip_sha_pinning=args.skip_sha_pinning)
    if not state.public:
        draft.notes.append(
            "private repository: fork PR approval, releases, vulnerability reporting, and rulesets skipped"
        )
        return draft.expected, draft.notes, draft.writes
    if state.publishes:
        draft.expected["immutable_releases"] = True
        draft.writes.append(("PUT", f"{base}/immutable-releases", None))
        for name, environment in state.environments.items():
            draft.expected[f"environment.{name}.release_tags_only"] = True
            draft.writes.append(("PUT", f"{base}/environments/{name}", environment_body(name, environment)))
            if name in state.missing_tag_policies:
                draft.writes.append(
                    (
                        "POST",
                        f"{base}/environments/{name}/deployment-branch-policies",
                        {"name": RELEASE_TAGS, "type": "tag"},
                    )
                )
    else:
        draft.notes.append("no GitHub release or pypi/release environment yet; immutable releases skipped")
    _plan_public_security(state, base, draft, skip_code_scanning=args.skip_code_scanning)
    return draft.expected, draft.notes, draft.writes


def expectations(state: State, args: BaselineOptions) -> tuple[Record, list[str]]:
    """Return the expected read-back values and notes about settings left unchanged."""
    expected, notes, _ = plan(state, args)
    return expected, notes
