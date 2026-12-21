"""Run the GitHub settings baseline script against a fake gh that records every call."""

import json
import os
import subprocess
import sys
from collections.abc import Callable
from pathlib import Path
from typing import Any

import pytest

from repo_helpers import ROOT, load_script

SCRIPT = ROOT / "skills/github/references/repository/scripts/settings_baseline.py"
_BASELINE: Any = load_script("settings_baseline", SCRIPT)
BASE = "repos/owner/repo"
# Canned GET responses keyed by "GET path"; an unlisted GET answers 404 like a disabled feature.
# The read-back starts with the first repository GET after a mutation; from then on "after" overrides "before".
FAKE_GH = """
import json, os, sys
from pathlib import Path
log = Path(os.environ["FAKE_GH_LOG"])
args = sys.argv[1:]
body = sys.stdin.read() if "--input" in args else ""
with log.open("a") as stream:
    stream.write(json.dumps({"args": args, "body": json.loads(body) if body else None}) + "\\n")
if args[0] != "api" or args[2] != "GET":
    sys.exit(0)
mutated = after = False
for line in log.read_text().splitlines():
    call = json.loads(line)["args"]
    if call[0] != "api" or call[2] != "GET":
        mutated = True
    elif mutated and call[-1] == "repos/owner/repo":
        after = True
scenario = json.loads(Path(os.environ["FAKE_GH_SCENARIO"]).read_text())
responses = {**scenario["before"], **(scenario.get("after", {}) if after else {})}
if f"GET {args[-1]}" not in responses:
    sys.stderr.write("gh: Not Found (HTTP 404)\\n")
    sys.exit(1)
print(json.dumps(responses[f"GET {args[-1]}"]))
"""
MERGED = {
    "delete_branch_on_merge": True,
    "allow_squash_merge": True,
    "allow_merge_commit": False,
    "allow_rebase_merge": False,
    "allow_update_branch": True,
    "squash_merge_commit_title": "PR_TITLE",
    "squash_merge_commit_message": "PR_BODY",
}
REVIEWERS = {
    "type": "required_reviewers",
    "prevent_self_review": True,
    "reviewers": [{"type": "User", "reviewer": {"id": 7, "login": "owner"}}],
}


def repository(visibility: str, **fields: Any) -> dict[str, Any]:
    return {"visibility": visibility, "default_branch": "main", "security_and_analysis": {}, **fields}


def public_before(rulesets: list[dict[str, Any]] | None = None) -> dict[str, Any]:
    return {
        f"GET {BASE}": repository("public", allow_merge_commit=True),
        f"GET {BASE}/actions/permissions": {
            "enabled": True,
            "allowed_actions": "selected",
            "sha_pinning_required": False,
        },
        f"GET {BASE}/actions/permissions/workflow": {
            "default_workflow_permissions": "write",
            "can_approve_pull_request_reviews": True,
        },
        f"GET {BASE}/actions/permissions/fork-pr-contributor-approval": {"approval_policy": "first_time_contributors"},
        f"GET {BASE}/environments?per_page=100": [
            {
                "environments": [
                    {"name": "pypi", "protection_rules": [{"type": "wait_timer", "wait_timer": 5}, REVIEWERS]},
                    {"name": "docs"},
                ]
            }
        ],
        f"GET {BASE}/releases?per_page=1": [{"id": 1}],
        f"GET {BASE}/private-vulnerability-reporting": {"enabled": False},
        f"GET {BASE}/code-scanning/default-setup": {"state": "not-configured"},
        f"GET {BASE}/rulesets?includes_parents=true&per_page=100": [rulesets or []],
        f"GET {BASE}/rules/branches/main?per_page=100": [[]],
        f"GET {BASE}/environments/pypi/deployment-branch-policies?per_page=100": [{"branch_policies": []}],
    }


def public_after() -> dict[str, Any]:
    pypi = {"name": "pypi", "deployment_branch_policy": {"protected_branches": False, "custom_branch_policies": True}}
    return {
        f"GET {BASE}": repository(
            "public",
            **MERGED,
            has_wiki=False,
            security_and_analysis={
                "secret_scanning": {"status": "enabled"},
                "secret_scanning_push_protection": {"status": "enabled"},
            },
        ),
        f"GET {BASE}/automated-security-fixes": {"enabled": True, "paused": False},
        f"GET {BASE}/vulnerability-alerts": None,
        f"GET {BASE}/actions/permissions": {
            "enabled": True,
            "allowed_actions": "selected",
            "sha_pinning_required": True,
        },
        f"GET {BASE}/actions/permissions/workflow": {
            "default_workflow_permissions": "read",
            "can_approve_pull_request_reviews": False,
        },
        f"GET {BASE}/actions/permissions/fork-pr-contributor-approval": {
            "approval_policy": "all_external_contributors"
        },
        f"GET {BASE}/environments?per_page=100": [{"environments": [pypi]}],
        f"GET {BASE}/immutable-releases": {"enabled": True, "enforced_by_owner": False},
        f"GET {BASE}/private-vulnerability-reporting": {"enabled": True},
        f"GET {BASE}/code-scanning/default-setup": {"state": "configured"},
        f"GET {BASE}/rulesets?includes_parents=true&per_page=100": [
            [
                {"id": 3, "name": "Protect default branch", "enforcement": "active", "target": "branch"},
                {
                    "id": 4,
                    "name": "Protect release tags",
                    "enforcement": "active",
                    "target": "tag",
                    "conditions": {"ref_name": {"include": ["refs/tags/v*"], "exclude": []}},
                    "rules": [{"type": "deletion"}, {"type": "update"}, {"type": "non_fast_forward"}],
                },
            ]
        ],
        f"GET {BASE}/rules/branches/main?per_page=100": [[{"type": "deletion"}, {"type": "non_fast_forward"}]],
        f"GET {BASE}/environments/pypi/deployment-branch-policies?per_page=100": [
            {"branch_policies": [{"name": "v*", "type": "tag"}]}
        ],
    }


BaselineResult = tuple[subprocess.CompletedProcess[str], list[dict[str, Any]]]


def run_baseline_subprocess(
    tmp_path: Path, scenario: dict[str, Any], *args: str, repo: str = "owner/repo"
) -> BaselineResult:
    gh = tmp_path / "gh"
    gh.write_text(f"#!{sys.executable}\n{FAKE_GH}", encoding="utf-8")
    gh.chmod(0o700)
    (tmp_path / "scenario.json").write_text(json.dumps(scenario), encoding="utf-8")
    log = tmp_path / "calls.jsonl"
    env = {
        **os.environ,
        "PATH": str(tmp_path),
        "FAKE_GH_LOG": str(log),
        "FAKE_GH_SCENARIO": str(tmp_path / "scenario.json"),
    }
    result = subprocess.run(
        [sys.executable, "-I", str(SCRIPT), repo, *args],
        capture_output=True,
        text=True,
        env=env,
        check=False,
        timeout=120,
    )
    calls = [json.loads(line) for line in log.read_text(encoding="utf-8").splitlines()] if log.exists() else []
    return result, calls


@pytest.fixture
def run_baseline(monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]) -> Callable[..., BaselineResult]:
    def _run(scenario: dict[str, Any], *args: str, repo: str = "owner/repo") -> BaselineResult:
        calls: list[dict[str, Any]] = []
        mutated = False
        after = False

        def fake_gh(*gh_args: str, body: object = None) -> str:
            nonlocal mutated, after
            arg_list = list(gh_args)
            calls.append({"args": arg_list, "body": body})
            if arg_list[0] != "api" or arg_list[2] != "GET":
                mutated = True
                return ""
            if mutated and arg_list[-1] == "repos/owner/repo":
                after = True
            responses = {**scenario["before"], **(scenario.get("after", {}) if after else {})}
            key = f"GET {arg_list[-1]}"
            if scenario.get("errors", {}).get(key) == 403:
                raise _BASELINE.BaselineError(
                    f"gh {' '.join(arg_list)}: gh: Resource not accessible by integration (HTTP 403)"
                )
            if key not in responses:
                raise _BASELINE.NotFoundError(f"gh {' '.join(arg_list)}: gh: Not Found (HTTP 404)")
            return json.dumps(responses[key])

        monkeypatch.setattr(_BASELINE, "gh", fake_gh)
        capsys.readouterr()
        try:
            rc = int(_BASELINE.main([repo, *args]))
        except SystemExit as exc:
            rc = exc.code if isinstance(exc.code, int) else 1
        captured = capsys.readouterr()
        return subprocess.CompletedProcess([str(SCRIPT), repo, *args], rc, captured.out, captured.err), calls

    return _run


def mutations(calls: list[dict[str, Any]]) -> list[tuple[str, ...]]:
    found: list[tuple[str, ...]] = []
    for call in calls:
        args = call["args"]
        if args[:2] == ["repo", "edit"]:
            found.append(tuple(args))
        elif args[2] != "GET":
            found.append((args[2], args[-1]))
    return found


def bodies(calls: list[dict[str, Any]]) -> dict[str, Any]:
    return {call["args"][-1]: call["body"] for call in calls if call["body"] is not None}


def test_public_apply_sets_every_baseline_setting(tmp_path: Path) -> None:
    result, calls = run_baseline_subprocess(
        tmp_path, {"before": public_before(), "after": public_after()}, "--apply", "--disable", "wiki"
    )
    assert result.returncode == 0, result.stderr
    assert mutations(calls) == [
        (
            "repo",
            "edit",
            "owner/repo",
            "--delete-branch-on-merge",
            "--enable-squash-merge",
            "--squash-merge-commit-message",
            "pr-title-description",
            "--enable-merge-commit=false",
            "--enable-rebase-merge=false",
            "--allow-update-branch",
            "--enable-wiki=false",
            "--enable-secret-scanning",
            "--enable-secret-scanning-push-protection",
        ),
        ("PUT", f"{BASE}/vulnerability-alerts"),
        ("PUT", f"{BASE}/automated-security-fixes"),
        ("PUT", f"{BASE}/actions/permissions"),
        ("PUT", f"{BASE}/actions/permissions/workflow"),
        ("PUT", f"{BASE}/actions/permissions/fork-pr-contributor-approval"),
        ("PUT", f"{BASE}/immutable-releases"),
        ("PUT", f"{BASE}/environments/pypi"),
        ("POST", f"{BASE}/environments/pypi/deployment-branch-policies"),
        ("PUT", f"{BASE}/private-vulnerability-reporting"),
        ("PATCH", f"{BASE}/code-scanning/default-setup"),
        ("POST", f"{BASE}/rulesets"),
        ("POST", f"{BASE}/rulesets"),
    ]
    sent = bodies(calls)
    assert sent[f"{BASE}/code-scanning/default-setup"] == {"state": "configured"}
    ruleset_posts = [
        call["body"] for call in calls if call["args"][2] == "POST" and call["args"][-1] == f"{BASE}/rulesets"
    ]
    assert [r["name"] for r in ruleset_posts] == ["Protect default branch", "Protect release tags"]
    assert ruleset_posts[1]["target"] == "tag"
    assert ruleset_posts[1]["conditions"] == {"ref_name": {"include": ["refs/tags/v*"], "exclude": []}}
    assert [r["type"] for r in ruleset_posts[1]["rules"]] == ["deletion", "update", "non_fast_forward"]
    assert sent[f"{BASE}/actions/permissions"] == {
        "enabled": True,
        "allowed_actions": "selected",
        "sha_pinning_required": True,
    }
    assert sent[f"{BASE}/environments/pypi"] == {
        "wait_timer": 5,
        "prevent_self_review": True,
        "can_admins_bypass": True,
        "reviewers": [{"type": "User", "id": 7}],
        "deployment_branch_policy": {"protected_branches": False, "custom_branch_policies": True},
    }
    assert sent[f"{BASE}/environments/pypi/deployment-branch-policies"] == {"name": "v*", "type": "tag"}
    report = json.loads(result.stdout)
    assert report["drift"] == []
    assert report["changed"]["allow_merge_commit"] == [True, False]


def test_other_deployment_policies_are_drift_and_never_deleted(
    run_baseline: Callable[..., BaselineResult], subtests: pytest.Subtests
) -> None:
    # A `v*` tag policy does not limit deployments while another branch or tag policy still allows them.
    policies = f"{BASE}/environments/pypi/deployment-branch-policies"
    state = (
        public_before()
        | public_after()
        | {
            f"GET {policies}?per_page=100": [
                {
                    "branch_policies": [
                        {"id": 4, "name": "v*", "type": "tag"},
                        {"id": 5, "name": "main", "type": "branch"},
                        {"id": 6, "name": "*", "type": "tag"},
                    ]
                }
            ]
        }
    )
    for mode, flags in (("default", ()), ("check", ("--check",)), ("apply", ("--apply",))):
        with subtests.test(mode=mode):
            result, calls = run_baseline({"before": state}, *flags)
            assert result.returncode == 1, result.stderr
            report = json.loads(result.stdout)
            assert report["state"]["environment.pypi.release_tags_only"] is False
            assert report["drift"] == [
                "environment.pypi.release_tags_only: expected true, found false",
                (
                    "environment pypi: policies other than tag 'v*' still allow deployments "
                    "(branch 'main' id 5, tag '*' id 6); delete each only with the user's approval "
                    f"(`gh api --method DELETE {policies}/ID`), then rerun"
                ),
            ]
            if mode != "apply":
                assert mutations(calls) == []
            changed = [call for call in mutations(calls) if policies in call[-1]]
            assert changed == [], "the baseline neither deletes other policies nor adds a second v* policy"


def test_private_repository_without_secret_scanning_reports_the_gap(
    run_baseline: Callable[..., BaselineResult],
) -> None:
    before = {
        f"GET {BASE}": repository("private"),
        f"GET {BASE}/actions/permissions": {"enabled": False},
    }
    after = {
        f"GET {BASE}": repository("private", **MERGED),
        f"GET {BASE}/automated-security-fixes": {"enabled": True},
        f"GET {BASE}/vulnerability-alerts": None,
    }
    result, calls = run_baseline({"before": before, "after": after}, "--apply")
    assert result.returncode == 0, result.stderr
    edit, *rest = mutations(calls)
    assert "--enable-secret-scanning" not in edit
    assert rest == [("PUT", f"{BASE}/vulnerability-alerts"), ("PUT", f"{BASE}/automated-security-fixes")]
    notes = json.loads(result.stdout)["notes"]
    assert any("secret scanning is unavailable" in note for note in notes)
    assert any("Actions is disabled" in note for note in notes)


def test_duplicate_rulesets_stop_before_any_change(run_baseline: Callable[..., BaselineResult]) -> None:
    owned = [
        {"id": 7, "name": "Protect default branch", "target": "branch"},
        {"id": 9, "name": "Protect default branch", "target": "branch"},
    ]
    result, calls = run_baseline({"before": public_before(owned)}, "--apply")
    assert result.returncode == 1
    assert "rulesets 7, 9" in result.stderr
    assert "nothing was changed" in result.stderr
    assert mutations(calls) == []


def test_default_and_check_only_read_and_report_drift(
    run_baseline: Callable[..., BaselineResult], subtests: pytest.Subtests
) -> None:
    for mode, flags in (("default", ()), ("check", ("--check",))):
        with subtests.test(mode=mode):
            result, calls = run_baseline({"before": public_before()}, *flags)
            assert result.returncode == 1
            assert calls
            assert mutations(calls) == []
            report = json.loads(result.stdout)
            assert "changed" not in report
            drift = report["drift"]
            assert "allow_merge_commit: expected false, found true" in drift
            assert "vulnerability_alerts: expected true, found false" in drift
            assert "automated_security_fixes: expected true, found false" in drift
            assert "default_branch_protected: expected true, found false" in drift
            assert "release_tags_protected: expected true, found false" in drift
            assert 'code_scanning_default: expected "configured", found "not-configured"' in drift
            assert isinstance(report["planned_writes"], list)
            assert report["planned_writes"]


def test_invalid_repository_is_a_usage_error(run_baseline: Callable[..., BaselineResult]) -> None:
    result, calls = run_baseline({"before": {}}, "--check", repo="../escape")
    assert result.returncode == 2
    assert calls == []


def test_environment_preserves_false_admin_bypass_and_flags_missing_vulnerability_alerts(
    run_baseline: Callable[..., BaselineResult],
) -> None:
    before = public_before()
    before[f"GET {BASE}/environments?per_page=100"] = [
        {
            "environments": [
                {
                    "name": "pypi",
                    "can_admins_bypass": False,
                    "protection_rules": [{"type": "wait_timer", "wait_timer": 5}, REVIEWERS],
                }
            ]
        }
    ]
    after = public_after()
    del after[f"GET {BASE}/vulnerability-alerts"]
    result, calls = run_baseline({"before": before, "after": after}, "--apply", "--disable", "wiki")
    assert result.returncode == 1
    assert bodies(calls)[f"{BASE}/environments/pypi"]["can_admins_bypass"] is False
    report = json.loads(result.stdout)
    assert "vulnerability_alerts: expected true, found false" in report["drift"]


def test_default_branch_with_slash_is_url_encoded(run_baseline: Callable[..., BaselineResult]) -> None:
    before = public_before()
    before[f"GET {BASE}"] = repository("public", default_branch="release/v1", **MERGED)
    del before[f"GET {BASE}/rules/branches/main?per_page=100"]
    before[f"GET {BASE}/rules/branches/release%2Fv1?per_page=100"] = [
        [{"type": "deletion"}, {"type": "non_fast_forward"}]
    ]
    result, calls = run_baseline({"before": before}, "--check")
    assert any(call["args"][-1] == f"{BASE}/rules/branches/release%2Fv1?per_page=100" for call in calls)
    assert json.loads(result.stdout)["state"]["default_branch_protected"] is True


def test_skip_code_scanning_leaves_default_setup_untouched(run_baseline: Callable[..., BaselineResult]) -> None:
    after = public_after()
    after[f"GET {BASE}/code-scanning/default-setup"] = {"state": "not-configured"}
    result, calls = run_baseline(
        {"before": public_before(), "after": after}, "--apply", "--disable", "wiki", "--skip-code-scanning"
    )
    assert result.returncode == 0, result.stderr
    assert ("PATCH", f"{BASE}/code-scanning/default-setup") not in mutations(calls)
    report = json.loads(result.stdout)
    assert report["drift"] == []
    assert any("--skip-code-scanning" in note for note in report["notes"])


def test_code_scanning_http_403_fails_closed(run_baseline: Callable[..., BaselineResult]) -> None:
    before = public_before()
    del before[f"GET {BASE}/code-scanning/default-setup"]
    errors = {f"GET {BASE}/code-scanning/default-setup": 403}
    result, calls = run_baseline({"before": before, "errors": errors}, "--apply", "--disable", "wiki")
    assert result.returncode == 1
    assert "HTTP 403" in result.stderr
    assert mutations(calls) == []


def test_code_scanning_async_202_not_configured_readback_has_no_false_drift(
    run_baseline: Callable[..., BaselineResult],
) -> None:
    after = public_after()
    after[f"GET {BASE}/code-scanning/default-setup"] = {"state": "not-configured"}
    result, calls = run_baseline({"before": public_before(), "after": after}, "--apply", "--disable", "wiki")
    assert result.returncode == 0, result.stderr
    assert ("PATCH", f"{BASE}/code-scanning/default-setup") in mutations(calls)
    report = json.loads(result.stdout)
    assert report["drift"] == []
    assert any("HTTP 202" in note for note in report["notes"])


def test_unrelated_active_tag_ruleset_does_not_protect_releases(run_baseline: Callable[..., BaselineResult]) -> None:
    rulesets = [
        {
            "id": 10,
            "name": "Wrong pattern",
            "enforcement": "active",
            "target": "tag",
            "conditions": {"ref_name": {"include": ["refs/tags/dev-*"], "exclude": []}},
            "rules": [{"type": "deletion"}, {"type": "update"}, {"type": "non_fast_forward"}],
        },
        {
            "id": 11,
            "name": "Missing update rule",
            "enforcement": "active",
            "target": "tag",
            "conditions": {"ref_name": {"include": ["refs/tags/v*"], "exclude": []}},
            "rules": [{"type": "deletion"}, {"type": "non_fast_forward"}],
        },
    ]
    result, _ = run_baseline({"before": public_before(rulesets)}, "--check")
    assert result.returncode == 1
    report = json.loads(result.stdout)
    assert report["state"]["release_tags_protected"] is False
    assert "release_tags_protected: expected true, found false" in report["drift"]


def test_tag_ruleset_exclude_patterns_fail_closed(
    run_baseline: Callable[..., BaselineResult], subtests: pytest.Subtests
) -> None:
    for exclude in (["refs/tags/v1*"], ["refs/tags/*"], "refs/tags/v1*"):
        with subtests.test(exclude=exclude):
            rulesets = [
                {
                    "id": 12,
                    "name": "Partial exclude",
                    "enforcement": "active",
                    "target": "tag",
                    "conditions": {"ref_name": {"include": ["refs/tags/v*"], "exclude": exclude}},
                    "rules": [{"type": "deletion"}, {"type": "update"}, {"type": "non_fast_forward"}],
                }
            ]
            result, _ = run_baseline({"before": public_before(rulesets)}, "--check")
            assert result.returncode == 1
            assert json.loads(result.stdout)["state"]["release_tags_protected"] is False


def test_org_parent_tag_ruleset_summary_fetches_detail_without_mutation(
    run_baseline: Callable[..., BaselineResult],
) -> None:
    org_summary = {
        "id": 99,
        "name": "Protect release tags",
        "source_type": "Organization",
        "enforcement": "active",
        "target": "tag",
    }
    org_detail = {
        **org_summary,
        "conditions": {"ref_name": {"include": ["refs/tags/v*"], "exclude": []}},
        "rules": [{"type": "deletion"}, {"type": "update"}, {"type": "non_fast_forward"}],
    }
    detail_key = f"GET {BASE}/rulesets/99?includes_parents=true"
    before = public_before([org_summary])
    before[detail_key] = org_detail
    after = public_after()
    after[f"GET {BASE}/rulesets?includes_parents=true&per_page=100"] = [
        [
            {"id": 3, "name": "Protect default branch", "enforcement": "active", "target": "branch"},
            org_summary,
        ]
    ]
    after[detail_key] = org_detail
    result, calls = run_baseline({"before": before, "after": after}, "--apply", "--disable", "wiki")
    assert result.returncode == 0, result.stderr
    assert any(call["args"][-1] == f"{BASE}/rulesets/99?includes_parents=true" for call in calls)
    assert ("PUT", f"{BASE}/rulesets/99") not in mutations(calls)
    ruleset_posts = [
        call["body"] for call in calls if call["args"][2] == "POST" and call["args"][-1] == f"{BASE}/rulesets"
    ]
    assert [r["name"] for r in ruleset_posts] == ["Protect default branch"]
    report = json.loads(result.stdout)
    assert report["state"]["release_tags_protected"] is True
    assert report["drift"] == []
    assert any("another active tag ruleset already protects release tags" in note for note in report["notes"])


def test_legacy_tag_ruleset_is_accepted_and_upgraded_without_branch_collision(
    run_baseline: Callable[..., BaselineResult],
) -> None:
    legacy_rulesets = [
        {
            "id": 21,
            "name": "Immutable release tags",
            "enforcement": "active",
            "target": "tag",
            "conditions": {"ref_name": {"include": ["refs/tags/v*"], "exclude": []}},
            "rules": [{"type": "deletion"}, {"type": "update"}],
        },
        {
            "id": 22,
            "name": "Protect release tags",
            "enforcement": "active",
            "target": "branch",
            "conditions": {"ref_name": {"include": ["~DEFAULT_BRANCH"], "exclude": []}},
            "rules": [{"type": "deletion"}, {"type": "non_fast_forward"}],
        },
    ]
    before = public_before(legacy_rulesets)
    check_res, _ = run_baseline({"before": before}, "--check")
    check_report = json.loads(check_res.stdout)
    assert check_report["state"]["release_tags_protected"] is True
    assert any(w["method"] == "PUT" and w["path"].endswith("/rulesets/21") for w in check_report["planned_writes"])

    apply_res, calls = run_baseline({"before": before, "after": public_after()}, "--apply", "--disable", "wiki")
    assert apply_res.returncode == 0, apply_res.stderr
    assert ("PUT", f"{BASE}/rulesets/21") in mutations(calls)
    assert ("PUT", f"{BASE}/rulesets/22") not in mutations(calls)
