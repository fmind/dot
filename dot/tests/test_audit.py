"""Unit tests for `dot audit` repository hygiene and governance drift."""

from __future__ import annotations

import json
from pathlib import Path

import pytest

from fmind_dot.audit import audit_paths, audit_repository
from fmind_dot.cli import app
from fmind_dot.errors import DotError
from tests.fakes import CliRunner

runner = CliRunner()


def _init_repo(path: Path) -> Path:
    (path / ".git").mkdir(parents=True)
    return path


def _skill(root: Path, name: str) -> Path:
    d = root / name
    d.mkdir(parents=True, exist_ok=True)
    skill = d / "SKILL.md"
    skill.write_text(f"---\nname: {name}\ndescription: Demo skill.\n---\n\n# {name}\n", encoding="utf-8")
    return skill


def test_clean_repo_and_dot_github_exemption_pass(tmp_path: Path) -> None:
    groot = tmp_path / "global_agents"
    repo = _init_repo(tmp_path / "clean")
    (repo / "AGENTS.md").write_text("# AGENTS.md\n\nShort constitution.\n", encoding="utf-8")
    (repo / "SECURITY.md").write_text("# Security\n\n## Scope\n\nCustom trust boundary.\n", encoding="utf-8")
    (repo / "cliff.toml").write_text(
        '[git]\ncommit_parsers = [{ message = "^feat", group = "<!-- 0 -->Sécurité & Améliorations" }]\n',
        encoding="utf-8",
    )
    (repo / "mise.toml").write_text("[settings]\nlockfile = true\n[tool_config]\nlocked = true\n", encoding="utf-8")
    (repo / "mise.lock").write_text("# lock\n", encoding="utf-8")

    result = audit_repository(repo, global_root=groot)
    assert result.status == "pass"
    assert result.findings == []
    assert result.agents_tokens is not None
    assert result.agents_tokens < 100
    assert result.workflows == 0

    # A `.github` repo (including via symlink label) is exempt from community boilerplate & setup-mise warnings.
    target = _init_repo(tmp_path / "dot-github-src")
    (target / "CONTRIBUTING.md").write_text("# Contributing\n", encoding="utf-8")
    (target / "SECURITY.md").write_text("# Security\n", encoding="utf-8")
    (target / ".github/actions/setup-mise").mkdir(parents=True)
    (target / ".github/actions/setup-mise/action.yml").write_text("name: setup\n", encoding="utf-8")
    ws = tmp_path / "ws"
    ws.mkdir()
    (ws / ".github").symlink_to(target)

    doc = audit_paths([ws], global_root=groot)
    assert doc["schema"] == "dot.audit/v3"
    assert doc["ok"] is True
    assert doc["repos"][0]["name"] == ".github"
    assert doc["repos"][0]["findings"] == []

    # A `.github` repo cloned under another folder name (e.g., `github`) is also exempt via origin remote URL,
    # and exported `workflow_call`-only templates do not trigger `workflow-sprawl`.
    for idx, url in enumerate(("git@github.com:fmind/.github.git", "https://github.com/fmind/.github")):
        cloned = _init_repo(tmp_path / f"github-{idx}")
        (cloned / ".git/config").write_text(f'[remote "origin"]\n\turl = {url}\n', encoding="utf-8")
        (cloned / "CONTRIBUTING.md").write_text("# Contributing\n", encoding="utf-8")
        (cloned / "SECURITY.md").write_text("# Security\n", encoding="utf-8")
        wf = cloned / ".github/workflows"
        wf.mkdir(parents=True)
        (wf / "ci.yml").write_text("name: CI\non: [push, pull_request]\n", encoding="utf-8")
        (wf / "security.yml").write_text("name: Security\non: [schedule]\n", encoding="utf-8")
        (wf / "reusable-map.yml").write_text("name: R1\non:\n  workflow_call:\n", encoding="utf-8")
        (wf / "reusable-str.yml").write_text("name: R2\non: workflow_call\n", encoding="utf-8")
        (wf / "reusable-list.yml").write_text("name: R3\non: [workflow_call]\n", encoding="utf-8")
        res = audit_repository(cloned, global_root=groot)
        assert res.status == "pass", res.findings
        assert res.workflows == 5
        assert res.findings == []

    # Mixed triggers (`push` + `workflow_call`) and invalid YAML still count toward `workflow-sprawl`.
    mixed = _init_repo(tmp_path / "mixed-wf")
    (mixed / ".git/config").write_text('[remote "origin"]\n\turl = git@github.com:fmind/app.git\n', encoding="utf-8")
    mwf = mixed / ".github/workflows"
    mwf.mkdir(parents=True)
    for wf_name in ("ci.yml", "security.yml", "cd.yml"):
        (mwf / wf_name).write_text("name: wf\non: { push: {}, workflow_call: {} }\n", encoding="utf-8")
    (mwf / "broken.yml").write_text("on: [unterminated\n", encoding="utf-8")
    mixed_res = audit_repository(mixed, global_root=groot)
    assert mixed_res.workflows == 4
    assert [f.code for f in mixed_res.findings] == ["workflow-sprawl"]


def test_warns_non_blocking_and_fails_on_duplicates_and_host_dup(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.setenv("HOME", str(tmp_path))
    groot = tmp_path / ".agents"
    _skill(groot / "skills", "write")
    (groot / "supagents").mkdir(parents=True)
    (groot / "supagents/fmind-review-code.md").write_text(
        "---\nname: fmind-review-code\ndescription: Global.\n---\n\n# Global\n", encoding="utf-8"
    )

    repo = _init_repo(tmp_path / "warnrepo")
    (repo / "AGENTS.md").write_text("a" * 4_200, encoding="utf-8")
    (repo / "CONTRIBUTING.md").write_text("# Contributing\n", encoding="utf-8")
    (repo / "SECURITY.md").write_text("# Security\n\nEmail us.\n", encoding="utf-8")
    (repo / "cliff.toml").write_text(
        '[git]\ncommit_parsers = [{ message = "^feat", group = "<!-- 0 -->🚀 Features" }]\n', encoding="utf-8"
    )
    (repo / "mise.toml").write_text("[settings]\nlockfile = true\n", encoding="utf-8")
    (repo / ".github/actions/setup-mise").mkdir(parents=True)
    (repo / ".github/actions/setup-mise/action.yml").write_text("name: setup\n", encoding="utf-8")
    wf = repo / ".github/workflows"
    wf.mkdir(parents=True)
    for name in ("ci.yml", "security.yml", "cd.yml", "extra.yaml"):
        (wf / name).write_text("name: wf\n", encoding="utf-8")
    (wf / "ci.yml").write_text(
        "name: CI\njobs:\n  gate:\n    uses: fmind/.github/.github/workflows/mise-ci.yml@14333076f41b81cbd784d076f68983ed24c1f884 # v1.1.0\n",
        encoding="utf-8",
    )
    (wf / "security.yml").write_text(
        "name: Security\njobs:\n  scan:\n    uses: fmind/.github/.github/workflows/mise-security.yml@v1.1.0\n",
        encoding="utf-8",
    )

    # Warnings alone pass --check.
    checked = runner.invoke(app, ["audit", str(repo), "--check", "--json"])
    assert checked.exit_code == 0, checked.stderr
    doc = json.loads(checked.stdout)
    assert doc["schema"] == "dot.audit/v3"
    assert doc["ok"] is True
    item = doc["repos"][0]
    assert item["status"] == "warn"
    assert item["workflows"] == 4
    assert {f["code"] for f in item["findings"]} == {
        "agents-size",
        "boilerplate",
        "generic-security",
        "cliff-emoji",
        "mise-lock",
        "workflow-sprawl",
        "local-setup-mise",
        "retired-mise-ci",
        "stale-dot-github",
    }

    # Generic profile disables fmind-only warnings and softens host-dup to warn.
    (repo / "CLAUDE.md").symlink_to(repo / "missing-target")
    gen = runner.invoke(app, ["audit", str(repo), "--profile", "generic", "--check", "--json"])
    assert gen.exit_code == 0, gen.stderr
    gen_doc = json.loads(gen.stdout)
    assert gen_doc["profile"] == "generic"
    assert ("warn", "host-dup") in {(f["severity"], f["code"]) for f in gen_doc["repos"][0]["findings"]}
    assert not (
        {"boilerplate", "generic-security", "local-setup-mise", "retired-mise-ci", "stale-dot-github"}
        & {f["code"] for f in gen_doc["repos"][0]["findings"]}
    )

    # mise.lock present without [tool_config] locked = true warns `mise-unlocked`.
    unlocked = _init_repo(tmp_path / "unlocked")
    (unlocked / "mise.toml").write_text("[settings]\nlockfile = true\n", encoding="utf-8")
    (unlocked / "mise.lock").write_text("# lock\n", encoding="utf-8")
    unlocked_res = audit_repository(unlocked, global_root=groot)
    assert [(f.severity, f.code) for f in unlocked_res.findings] == [("warn", "mise-unlocked")]

    # Config file can set default audit profile.
    cfg_file = tmp_path / "custom-dot.yaml"
    cfg_file.write_text("audit:\n  profile: generic\n", encoding="utf-8")
    cfg_res = runner.invoke(app, ["-c", str(cfg_file), "audit", str(repo), "--check", "--json"])
    assert cfg_res.exit_code == 0
    assert json.loads(cfg_res.stdout)["profile"] == "generic"

    # Under fmind profile, host-dup, dup-skill, and dup-subagent all fail.
    _skill(repo / ".agents/skills", "write")
    (repo / ".agents/supagents").mkdir(parents=True)
    (repo / ".agents/supagents/fmind-review-code.md").write_text(
        "---\nname: fmind-review-code\ndescription: Local.\n---\n\n# Local\n", encoding="utf-8"
    )
    res = audit_repository(repo, global_root=groot)
    assert res.status == "fail"
    assert {("fail", "host-dup"), ("fail", "dup-skill"), ("fail", "dup-subagent")} <= {
        (f.severity, f.code) for f in res.findings
    }


def test_fails_closed_on_unreadable_utf8_symlinks_toml_skills_and_workflows(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    groot = tmp_path / "global_agents"
    repo = _init_repo(tmp_path / "broken")
    (repo / "AGENTS.md").write_bytes(b"\xff\xfeinvalid")
    (repo / "SECURITY.md").write_bytes(b"\xff\xfeinvalid")
    (repo / "cliff.toml").write_text('git = "not-a-table"\n', encoding="utf-8")
    (repo / "mise.toml").write_text("settings = []\ntool_config = []\n", encoding="utf-8")
    bad_skill = repo / ".agents/skills/bad"
    bad_skill.mkdir(parents=True)
    (bad_skill / "SKILL.md").write_bytes(b"\xff\xfe")

    expected = {
        ("fail", "agents-unreadable"),
        ("fail", "security-unreadable"),
        ("fail", "cliff-invalid"),
        ("fail", "mise-invalid"),
    }
    res = audit_repository(repo, global_root=groot)
    assert res.status == "fail"
    assert {(f.severity, f.code) for f in res.findings} == expected | {("fail", "context-unreadable")}

    # Broken and external symlinks at contract files fail closed without dereferencing targets.
    outside = tmp_path / "outside.txt"
    outside.write_text("SECRET_OUTSIDE_CONTENT = not toml!\n", encoding="utf-8")
    for label, target_fn in (("broken_links", lambda p, n: p / f"missing-{n}"), ("ext_links", lambda _p, _n: outside)):
        linked = _init_repo(tmp_path / label)
        for name in ("AGENTS.md", "SECURITY.md", "cliff.toml", "mise.toml"):
            (linked / name).symlink_to(target_fn(linked, name))
        link_res = audit_repository(linked, global_root=groot)
        assert link_res.status == "fail"
        assert {(f.severity, f.code) for f in link_res.findings} == expected
        assert all("SECRET_OUTSIDE_CONTENT" not in f.message for f in link_res.findings)

    # Unreadable workflow files still count toward active workflows without crashing.
    bad_wf = _init_repo(tmp_path / "bad-wf")
    bwf = bad_wf / ".github/workflows"
    bwf.mkdir(parents=True)
    for wf_name in ("ci.yml", "security.yml", "cd.yml"):
        (bwf / wf_name).write_text("name: wf\non: [push]\n", encoding="utf-8")
    (bwf / "unreadable.yml").write_bytes(b"\xff\xfeinvalid")
    bad_wf_res = audit_repository(bad_wf, global_root=groot)
    assert bad_wf_res.workflows == 4
    assert [f.code for f in bad_wf_res.findings] == ["workflow-sprawl"]

    # Unreadable .github/workflows fails closed even under generic profile.
    edge = _init_repo(tmp_path / "edge")
    wf = edge / ".github/workflows"
    wf.mkdir(parents=True)
    orig_iterdir = Path.iterdir
    monkeypatch.setattr(
        Path,
        "iterdir",
        lambda self: (_ for _ in ()).throw(PermissionError("denied")) if self == wf else orig_iterdir(self),
    )
    wf_res = audit_repository(edge, global_root=groot, profile="generic")
    assert wf_res.status == "fail"
    assert [(f.severity, f.code) for f in wf_res.findings] == [("fail", "workflows-unreadable")]


def test_workspace_discovery_quiet_json_parent_path_and_invalid_paths(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.setenv("HOME", str(tmp_path))
    ws = tmp_path / "workspace"
    alpha = _init_repo(ws / "alpha")
    beta = _init_repo(ws / "beta")
    (beta / "CLAUDE.md").write_text("dup\n", encoding="utf-8")

    table = runner.invoke(app, ["audit", str(ws), str(alpha)])
    assert table.exit_code == 0
    assert {"alpha", "beta", "host-dup"} <= {tok for tok in ("alpha", "beta", "host-dup") if tok in table.stdout}

    q_json = runner.invoke(app, ["audit", str(ws), "--json", "-q"])
    assert q_json.exit_code == 0
    assert [r["name"] for r in json.loads(q_json.stdout)["repos"]] == ["beta"]

    failed = runner.invoke(app, ["audit", str(ws), "--check", "-q"])
    assert failed.exit_code == 1
    assert "FAIL audited 2 repo(s): 1 fail, 0 warn" in failed.stdout

    child = alpha / "sub"
    child.mkdir()
    monkeypatch.chdir(child)
    parent_res = runner.invoke(app, ["audit", "..", "--json"])
    assert parent_res.exit_code == 0
    assert json.loads(parent_res.stdout)["repos"][0]["name"] == "alpha"

    with pytest.raises(DotError, match="does not exist"):
        audit_paths([tmp_path / "missing"])
    with pytest.raises(DotError, match="invalid path"):
        audit_paths([Path("~nonexistent_user_for_dot_audit/repo")])
