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
# Blocks deletion, force pushes, and merge commits without requiring PRs or signatures, so direct pushes keep working.
RULESET: Mapping[str, object] = MappingProxyType(
    {
        "name": RULESET_NAME,
        "target": "branch",
        "enforcement": "active",
        "conditions": {"ref_name": {"include": ["~DEFAULT_BRANCH"], "exclude": []}},
        "rules": [{"type": "deletion"}, {"type": "non_fast_forward"}, {"type": "required_linear_history"}],
        "bypass_actors": [],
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
        "bypass_actors": [],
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


class BaselineError(Exception):
    """A failed gh call or an unsafe state that must stop the run."""


class NotFoundError(BaselineError):
    """gh answered HTTP 404."""


class ForbiddenError(BaselineError):
    """gh answered HTTP 403."""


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
    rulesets_available: bool = True
    environments_available: bool = True
    immutable_releases_available: bool = True
    owned_ruleset_detail: Record | None = None
    owned_tag_ruleset_detail: Record | None = None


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


def _merge_ruleset_rules(existing: Record, merged: Record, name: object) -> list[Record]:
    raw_existing = existing.get("rules")
    if not isinstance(raw_existing, list):
        raise BaselineError(f"ruleset {name!r}: expected rules list; refusing to overwrite")
    preserved: list[Record] = []
    present_types: set[str] = set()
    for rule in raw_existing:
        if not isinstance(rule, dict):
            raise BaselineError(f"ruleset {name!r}: unexpected rule entry; refusing to overwrite")
        rule_type = rule.get("type")
        if not isinstance(rule_type, str) or not rule_type:
            raise BaselineError(f"ruleset {name!r}: rule missing type string; refusing to overwrite")
        preserved.append(dict(json.loads(json.dumps(rule))))
        present_types.add(rule_type)
    raw_required = merged.get("rules")
    required = raw_required if isinstance(raw_required, list) else []
    for rule in required:
        if isinstance(rule, dict) and isinstance(rule.get("type"), str) and rule["type"] not in present_types:
            preserved.append(dict(rule))
            present_types.add(rule["type"])
    return preserved


def _merge_ruleset_conditions(existing: Record, merged: Record, name: object) -> None:
    raw_conditions = existing.get("conditions")
    if not isinstance(raw_conditions, dict):
        raise BaselineError(f"ruleset {name!r}: expected conditions object; refusing to overwrite")
    raw_ref_name = raw_conditions.get("ref_name")
    if not isinstance(raw_ref_name, dict):
        raise BaselineError(f"ruleset {name!r}: expected conditions.ref_name object; refusing to overwrite")
    raw_include = raw_ref_name.get("include")
    if not isinstance(raw_include, list) or not all(isinstance(entry, str) and entry for entry in raw_include):
        raise BaselineError(
            f"ruleset {name!r}: expected conditions.ref_name.include string list; refusing to overwrite"
        )
    merged_conditions = as_record(merged.get("conditions"), f"ruleset {name!r} conditions")
    merged_ref_name = as_record(merged_conditions.get("ref_name"), f"ruleset {name!r} ref_name")
    tmpl_include = merged_ref_name.get("include")
    combined_include = list(tmpl_include) if isinstance(tmpl_include, list) else []
    for entry in raw_include:
        if entry not in combined_include:
            combined_include.append(entry)
    merged_ref_name["include"] = combined_include
    merged_ref_name["exclude"] = []
    merged_conditions["ref_name"] = merged_ref_name
    merged["conditions"] = merged_conditions


def _merge_ruleset(existing: Record | None, template: Mapping[str, object]) -> Record:
    merged = _copy_ruleset(template)
    name = merged.get("name")
    if existing is None:
        raise BaselineError(f"ruleset {name!r}: missing existing definition; refusing to overwrite")
    merged["rules"] = _merge_ruleset_rules(existing, merged, name)
    _merge_ruleset_conditions(existing, merged, name)
    return merged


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


def protects_releases(state: State) -> bool:
    """Return True when the repository ships releases or is a public repo with Actions enabled."""
    return state.publishes or (state.public and state.actions.get("enabled") is True)


def _plan_releases(state: State, base: str, draft: _PlanDraft) -> None:
    if not state.environments_available:
        draft.notes.append("private repository environments unavailable (HTTP 403); skipped")
    if not protects_releases(state):
        draft.notes.append(
            "no GitHub release, publishing environment, or public Actions workflow; immutable releases skipped"
        )
        return
    if state.immutable_releases_available:
        draft.expected["immutable_releases"] = True
        draft.writes.append(("PUT", f"{base}/immutable-releases", None))
    else:
        draft.notes.append("private repository immutable releases unavailable (HTTP 403); skipped")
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


def _plan_rulesets_and_releases(state: State, base: str, draft: _PlanDraft) -> None:
    _plan_releases(state, base, draft)
    if state.public:
        draft.expected["private_vulnerability_reporting"] = True
        draft.writes.append(("PUT", f"{base}/private-vulnerability-reporting", None))
    else:
        draft.notes.append("private repository: fork PR approval and private vulnerability reporting skipped")
    if not state.rulesets_available:
        draft.notes.append("private repository rulesets unavailable (HTTP 403); skipped")
        return
    draft.expected["default_branch_protected"] = True
    if state.report.get("default_branch_protected") is True:
        draft.notes.append(
            "default branch already blocks deletion, force pushes, and merge commits; existing ruleset preserved"
        )
    elif state.owned_rulesets:
        draft.writes.append(
            ("PUT", f"{base}/rulesets/{state.owned_rulesets[0]}", _merge_ruleset(state.owned_ruleset_detail, RULESET))
        )
    else:
        draft.writes.append(("POST", f"{base}/rulesets", _copy_ruleset(RULESET)))
    if protects_releases(state):
        draft.expected["release_tags_protected"] = True
        if state.report.get("release_tags_protected") is True:
            draft.notes.append("active tag ruleset already protects release tags; existing ruleset preserved")
        elif state.owned_tag_rulesets:
            draft.writes.append(
                (
                    "PUT",
                    f"{base}/rulesets/{state.owned_tag_rulesets[0]}",
                    _merge_ruleset(state.owned_tag_ruleset_detail, TAG_RULESET),
                )
            )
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
    _plan_rulesets_and_releases(state, base, draft)
    return draft.expected, draft.notes, draft.writes


def expectations(state: State, args: BaselineOptions) -> tuple[Record, list[str]]:
    """Return the expected read-back values and notes about settings left unchanged."""
    expected, notes, _ = plan(state, args)
    return expected, notes
