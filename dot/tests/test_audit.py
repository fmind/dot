"""Unit tests for `dot audit` repository hygiene, complexity smells, profiles, and metrics."""

from __future__ import annotations

import json
import os
import shutil
import subprocess
from pathlib import Path

import pytest

from fmind_dot import audit_metrics
from fmind_dot.audit import audit_paths, audit_repository
from fmind_dot.cli import app
from fmind_dot.config import AuditConfig
from fmind_dot.errors import CommandTimeoutError, DotError
from tests.fakes import CliRunner

runner = CliRunner()


def _init_repo(path: Path) -> Path:
    (path / ".git").mkdir(parents=True)
    return path


def _skill(root: Path, name: str, body: str = "") -> Path:
    d = root / name
    d.mkdir(parents=True, exist_ok=True)
    skill = d / "SKILL.md"
    skill.write_text(f"---\nname: {name}\ndescription: Demo skill.\n---\n\n# {name}\n\n{body}", encoding="utf-8")
    return skill


def test_clean_repo_scoped_security_and_french_cliff_headings_pass(tmp_path: Path) -> None:
    groot = tmp_path / "global_agents"
    repo = _init_repo(tmp_path / "clean")
    (repo / "AGENTS.md").write_text("# AGENTS.md\n\nShort constitution.\n", encoding="utf-8")
    (repo / "SECURITY.md").write_text("# Security\n\n## Scope\n\nCustom trust boundary.\n", encoding="utf-8")
    (repo / "cliff.toml").write_text(
        '[git]\ncommit_parsers = [{ message = "^feat", group = "<!-- 0 -->Sécurité & Améliorations" }]\n',
        encoding="utf-8",
    )
    (repo / "mise.toml").write_text("[settings]\nlockfile = true\n", encoding="utf-8")
    (repo / "mise.lock").write_text("# lock\n", encoding="utf-8")
    (repo / "app.py").write_text("x = 1\n", encoding="utf-8")

    result = audit_repository(repo, global_root=groot)
    assert result.status == "pass"
    assert result.findings == []
    assert result.agents_tokens is not None
    assert result.agents_tokens < 100
    assert result.metrics.source_files == 1
    assert result.metrics.source_loc == 1
    assert result.metrics.large_files == ()


def test_dot_github_repo_and_symlink_exempt_from_community_warnings(tmp_path: Path) -> None:
    groot = tmp_path / "global_agents"
    target = _init_repo(tmp_path / "dot-github-src")
    (target / "CONTRIBUTING.md").write_text("# Contributing\n", encoding="utf-8")
    (target / "CODE_OF_CONDUCT.md").write_text("# CoC\n", encoding="utf-8")
    (target / "SECURITY.md").write_text("# Security\n", encoding="utf-8")
    (target / ".github" / "actions" / "setup-mise").mkdir(parents=True)
    (target / ".github" / "actions" / "setup-mise" / "action.yml").write_text("name: setup\n", encoding="utf-8")

    ws = tmp_path / "ws"
    ws.mkdir()
    (ws / ".github").symlink_to(target)

    doc = audit_paths([ws], global_root=groot)
    assert doc["schema"] == "dot.audit/v2"
    assert doc["ok"] is True
    assert doc["repos"][0]["name"] == ".github"
    assert doc["repos"][0]["findings"] == []

    # A checkout cloned into a non-dot directory (for example ~/fmind/github) is recognized via its remote URL.
    renamed = _init_repo(tmp_path / "github")
    (renamed / ".git" / "config").write_text(
        '[remote "origin"]\n\turl = git@github.com:example/.github.git\n', encoding="utf-8"
    )
    (renamed / "CONTRIBUTING.md").write_text("# Contributing\n", encoding="utf-8")
    (renamed / "SECURITY.md").write_text("# Security\n", encoding="utf-8")
    assert audit_repository(renamed, global_root=groot).findings == []

    # Worktree pointing at a .github common dir is recognized too; unrelated remotes stay audited.
    wt = tmp_path / "github-wt"
    wt.mkdir()
    wt_git = renamed / ".git" / "worktrees" / "wt"
    wt_git.mkdir(parents=True)
    (wt_git / "commondir").write_text("../..\n", encoding="utf-8")
    (wt / ".git").write_text(f"gitdir: {wt_git}\n", encoding="utf-8")
    (wt / "CONTRIBUTING.md").write_text("# Contributing\n", encoding="utf-8")
    assert audit_repository(wt, global_root=groot).findings == []

    other = _init_repo(tmp_path / "github-other")
    (other / ".git" / "config").write_text('[remote "origin"]\n\turl = git@github.com:example/github.git\n')
    (other / "CONTRIBUTING.md").write_text("# Contributing\n", encoding="utf-8")
    assert [f.code for f in audit_repository(other, global_root=groot).findings] == ["boilerplate"]


def test_smells_warn_non_blocking_while_duplicates_and_host_dup_fail(tmp_path: Path) -> None:
    groot = tmp_path / "global_agents"
    _skill(groot / "skills", "write")
    repo = _init_repo(tmp_path / "mixed")
    (repo / "AGENTS.md").write_text("# AGENTS.md\n\n" + ("a" * 5_000), encoding="utf-8")
    (repo / "CLAUDE.md").symlink_to(repo / "missing-target")
    _skill(repo / ".agents" / "skills", "write")
    (repo / "cliff.toml").write_text(
        '[git]\ncommit_parsers = [{ message = "^feat", group = "<!-- 0 -->🚀 Features" }]\n', encoding="utf-8"
    )

    result = audit_repository(repo, global_root=groot)
    assert result.status == "fail"
    codes = {(f.severity, f.code) for f in result.findings}
    assert codes == {
        ("warn", "agents-size"),
        ("fail", "host-dup"),
        ("fail", "dup-skill"),
        ("warn", "cliff-emoji"),
    }


def test_detects_skill_supagent_bullet_file_and_workflow_smells(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.setenv("HOME", str(tmp_path))
    repo = _init_repo(tmp_path / "smelly")
    long_bullet = "- " + " ".join(["word"] * 100) + "\n"
    (repo / "AGENTS.md").write_text("# AGENTS.md\n\n" + long_bullet, encoding="utf-8")

    # Oversized skill reference and dense bullets inside SKILL.md and references/; templates/ stay excluded.
    skill_md = _skill(repo / ".agents" / "skills", "ops", body=long_bullet)
    refs = skill_md.parent / "references"
    (refs / "templates").mkdir(parents=True)
    (refs / "big.md").write_text("word " * 1_300, encoding="utf-8")
    char_wall = "- " + " ".join([f"`path/to/very_long_segment_{i}.json`" for i in range(25)]) + "\n"
    (refs / "dense.md").write_text("# Dense\n\n" + char_wall, encoding="utf-8")
    (refs / "templates" / "scaffold.md").write_text("word " * 2_000 + "\n" + char_wall, encoding="utf-8")

    # Oversized subagent; _partial.md stays ignored.
    sup = repo / ".agents" / "supagents"
    sup.mkdir(parents=True)
    (sup / "_base.md").write_text("word " * 2_000, encoding="utf-8")
    (sup / "team-review.md").write_text("---\nname: team-review\ndescription: Review.\n---\n" + ("word " * 1_300))

    # Source file over 600 LOC vs standalone skill scripts, test files (dir or filename), and staticfiles (excluded).
    (repo / "src").mkdir()
    (repo / "src" / "monolith.py").write_text("x = 1\n" * 620, encoding="utf-8")
    (repo / "skills" / "demo" / "scripts").mkdir(parents=True)
    (repo / "skills" / "demo" / "scripts" / "standalone.py").write_text("x = 1\n" * 650, encoding="utf-8")
    (repo / "src" / "test_monolith.py").write_text("assert True\n" * 650, encoding="utf-8")
    (repo / "src" / "widget.test.ts").write_text("export {};\n" * 650, encoding="utf-8")
    (repo / "tests").mkdir()
    (repo / "tests" / "test_big.py").write_text("assert True\n" * 650, encoding="utf-8")
    (repo / "staticfiles").mkdir()
    (repo / "staticfiles" / "vendor.js").write_text("var x = 1;\n" * 650, encoding="utf-8")

    # 4 workflows trigger workflow-sprawl (> 3).
    wf = repo / ".github" / "workflows"
    wf.mkdir(parents=True)
    for name in ("ci.yml", "security.yml", "cd.yml", "extra.yaml"):
        (wf / name).write_text("name: wf\n", encoding="utf-8")

    checked = runner.invoke(app, ["audit", str(repo), "--check", "--json"])
    assert checked.exit_code == 0, checked.stderr
    doc = json.loads(checked.stdout)
    assert doc["schema"] == "dot.audit/v2"
    assert doc["profile"] == "fmind"
    assert doc["ok"] is True
    item = doc["repos"][0]
    assert item["status"] == "warn"
    assert item["metrics"]["skills"] == 1
    assert item["metrics"]["supagents"] == 1
    assert item["metrics"]["workflows"] == 4
    assert item["metrics"]["source_files"] == 2
    assert item["metrics"]["source_loc"] == 1_270
    assert item["metrics"]["large_files"] == [{"path": "src/monolith.py", "loc": 620}]

    findings = {(f["severity"], f["code"], f["path"]) for f in item["findings"]}
    assert ("warn", "skill-size", ".agents/skills/ops/references/big.md") in findings
    assert ("warn", "subagent-size", ".agents/supagents/team-review.md") in findings
    assert ("warn", "bullet-density", "AGENTS.md") in findings
    assert ("warn", "bullet-density", ".agents/skills/ops/SKILL.md") in findings
    assert ("warn", "bullet-density", ".agents/skills/ops/references/dense.md") in findings
    assert ("warn", "file-size", "src/monolith.py") in findings
    assert ("warn", "workflow-sprawl", ".github/workflows") in findings
    assert not any("templates/scaffold.md" in f["path"] for f in item["findings"])
    assert not any("standalone.py" in f["path"] for f in item["findings"])
    assert not any("test_big.py" in f["path"] for f in item["findings"])


def test_profiles_config_overrides_and_metrics_flag(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("HOME", str(tmp_path))
    repo = _init_repo(tmp_path / "workrepo")
    (repo / "CLAUDE.md").write_text("team instructions\n", encoding="utf-8")
    (repo / "CONTRIBUTING.md").write_text("# Contributing\n", encoding="utf-8")
    (repo / "SECURITY.md").write_text("# Security\n\nEmail security.\n", encoding="utf-8")
    act = repo / ".github" / "actions" / "setup-mise"
    act.mkdir(parents=True)
    (act / "action.yml").write_text("name: setup\n", encoding="utf-8")
    (repo / "app.py").write_text("x = 1\n" * 60, encoding="utf-8")

    # Generic profile via CLI disables fmind-only warnings and softens host-dup to warn.
    gen = runner.invoke(app, ["audit", str(repo), "--profile", "generic", "--check", "--json"])
    assert gen.exit_code == 0, gen.stderr
    gen_doc = json.loads(gen.stdout)
    assert gen_doc["profile"] == "generic"
    assert gen_doc["ok"] is True
    assert [(f["severity"], f["code"]) for f in gen_doc["repos"][0]["findings"]] == [("warn", "host-dup")]

    # dot.yaml can tune thresholds and promote or mute specific rules.
    cfg_file = tmp_path / "custom-dot.yaml"
    cfg_file.write_text(
        "audit:\n  profile: generic\n  file_warn_lines: 50\n  rules:\n    host-dup: ignore\n    file-size: fail\n",
        encoding="utf-8",
    )
    tuned = runner.invoke(app, ["-c", str(cfg_file), "audit", str(repo), "--check", "--json"])
    assert tuned.exit_code == 1
    tuned_doc = json.loads(tuned.stdout)
    assert tuned_doc["ok"] is False
    assert [(f["severity"], f["code"]) for f in tuned_doc["repos"][0]["findings"]] == [("fail", "file-size")]

    # --metrics renders complexity metrics even on clean repos; --quiet --metrics exits 2.
    clean = _init_repo(tmp_path / "clean")
    (clean / "main.py").write_text("print('hi')\n", encoding="utf-8")
    met = runner.invoke(app, ["audit", str(clean), "--metrics"])
    assert met.exit_code == 0
    assert "metrics: 1 source files (1 LOC)" in met.stdout
    conflict = runner.invoke(app, ["audit", str(clean), "--quiet", "--metrics"])
    assert conflict.exit_code == 2


def test_fails_on_duplicate_subagent_and_unreadable_skill(tmp_path: Path) -> None:
    groot = tmp_path / "global_agents"
    (groot / "supagents").mkdir(parents=True)
    (groot / "supagents" / "fmind-review-code.md").write_text(
        "---\nname: fmind-review-code\ndescription: Global reviewer.\n---\n\n# Global\n", encoding="utf-8"
    )
    repo = _init_repo(tmp_path / "shadow")
    (repo / ".agents" / "supagents").mkdir(parents=True)
    (repo / ".agents" / "supagents" / "fmind-review-code.md").write_text(
        "---\nname: fmind-review-code\ndescription: Local shadow.\n---\n\n# Local\n", encoding="utf-8"
    )
    result = audit_repository(repo, global_root=groot)
    assert result.status == "fail"
    assert ("fail", "dup-subagent") in {(f.severity, f.code) for f in result.findings}

    broken = _init_repo(tmp_path / "broken_skill")
    bad_skill = broken / ".agents" / "skills" / "bad"
    bad_skill.mkdir(parents=True)
    (bad_skill / "SKILL.md").write_bytes(b"\xff\xfe")
    broken_res = audit_repository(broken, global_root=groot)
    assert broken_res.status == "fail"
    assert ("fail", "context-unreadable") in {(f.severity, f.code) for f in broken_res.findings}


def test_fails_closed_on_unreadable_utf8_and_malformed_toml(tmp_path: Path) -> None:
    groot = tmp_path / "global_agents"
    repo = _init_repo(tmp_path / "broken")
    (repo / "AGENTS.md").write_bytes(b"\xff\xfeinvalid")
    (repo / "SECURITY.md").write_bytes(b"\xff\xfeinvalid")
    (repo / "cliff.toml").write_text('git = "not-a-table"\n', encoding="utf-8")
    (repo / "mise.toml").write_text("settings = []\n", encoding="utf-8")

    result = audit_repository(repo, global_root=groot)
    assert result.status == "fail"
    codes = {(f.severity, f.code) for f in result.findings}
    assert codes == {
        ("fail", "agents-unreadable"),
        ("fail", "security-unreadable"),
        ("fail", "cliff-invalid"),
        ("fail", "mise-invalid"),
    }

    # Broken and external symlinks at repo contract files fail closed instead of dereferencing targets.
    broken_links = _init_repo(tmp_path / "broken_links")
    for name in ("AGENTS.md", "SECURITY.md", "cliff.toml", "mise.toml"):
        (broken_links / name).symlink_to(broken_links / f"missing-{name}")
    link_res = audit_repository(broken_links, global_root=groot)
    assert link_res.status == "fail"
    assert {(f.severity, f.code) for f in link_res.findings} == codes

    outside = tmp_path / "outside.txt"
    outside.write_text("SECRET_OUTSIDE_CONTENT = not toml!\n", encoding="utf-8")
    ext_links = _init_repo(tmp_path / "ext_links")
    for name in ("AGENTS.md", "SECURITY.md", "cliff.toml", "mise.toml"):
        (ext_links / name).symlink_to(outside)
    ext_res = audit_repository(ext_links, global_root=groot)
    assert ext_res.status == "fail"
    assert {(f.severity, f.code) for f in ext_res.findings} == codes
    assert all("SECRET_OUTSIDE_CONTENT" not in f.message for f in ext_res.findings)


def test_warns_non_blocking_on_boilerplate_lock_and_setup_mise(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("HOME", str(tmp_path))
    repo = _init_repo(tmp_path / "warnrepo")
    (repo / "AGENTS.md").write_text("a" * 4_200, encoding="utf-8")  # 1,050 tokens
    (repo / "CONTRIBUTING.md").write_text("# Contributing\n", encoding="utf-8")
    (repo / "SECURITY.md").write_text("# Security\n\nEmail us.\n", encoding="utf-8")
    (repo / "mise.toml").write_text("[settings]\nlockfile = true\n", encoding="utf-8")
    act = repo / ".github" / "actions" / "setup-mise"
    act.mkdir(parents=True)
    (act / "action.yml").write_text("name: setup\n", encoding="utf-8")

    checked = runner.invoke(app, ["audit", str(repo), "--check", "--json"])
    assert checked.exit_code == 0
    doc = json.loads(checked.stdout)
    assert doc["schema"] == "dot.audit/v2"
    assert doc["ok"] is True
    codes = {f["code"] for f in doc["repos"][0]["findings"]}
    assert codes == {
        "agents-size",
        "boilerplate",
        "generic-security",
        "mise-lock",
        "local-setup-mise",
    }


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
    assert "alpha" in table.stdout
    assert "beta" in table.stdout
    assert "host-dup" in table.stdout

    # --quiet --json filters clean repos out of the payload.
    q_json = runner.invoke(app, ["audit", str(ws), "--json", "-q"])
    assert q_json.exit_code == 0
    filtered = json.loads(q_json.stdout)
    assert [r["name"] for r in filtered["repos"]] == ["beta"]

    failed = runner.invoke(app, ["audit", str(ws), "--check", "-q"])
    assert failed.exit_code == 1
    assert "FAIL audited 2 repo(s): 1 fail, 0 warn" in failed.stdout

    # Relative `..` resolves to the real directory name instead of "..".
    child = alpha / "sub"
    child.mkdir()
    monkeypatch.chdir(child)
    parent_res = runner.invoke(app, ["audit", "..", "--json"])
    assert parent_res.exit_code == 0
    assert json.loads(parent_res.stdout)["repos"][0]["name"] == "alpha"

    # Missing path and invalid tilde user raise DotError (never raw RuntimeError).
    with pytest.raises(DotError, match="does not exist"):
        audit_paths([tmp_path / "missing"])
    with pytest.raises(DotError, match="invalid path"):
        audit_paths([Path("~nonexistent_user_for_dot_audit/repo")])


def test_unreadable_workflows_fail_closed_even_when_smells_off(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    groot = tmp_path / "global_agents"
    repo = _init_repo(tmp_path / "edge")
    wf = repo / ".github" / "workflows"
    wf.mkdir(parents=True)
    orig_iterdir = Path.iterdir

    def fail_workflows(self: Path):
        if self == wf:
            raise PermissionError("denied")
        return orig_iterdir(self)

    monkeypatch.setattr(Path, "iterdir", fail_workflows)
    result = audit_repository(repo, global_root=groot, audit_config=AuditConfig(profile="generic"))
    assert result.status == "fail"
    assert [(f.severity, f.code) for f in result.findings] == [("fail", "workflows-unreadable")]


def _init_git_repo(path: Path) -> Path:
    path.mkdir(parents=True, exist_ok=True)
    subprocess.run(["git", "init", "-q", str(path)], check=True)
    return path


def test_skips_gitignored_files_dirs_and_local_agent_docs_while_scanning_tracked_and_untracked(
    tmp_path: Path,
) -> None:
    groot = tmp_path / "global_agents"
    repo = _init_git_repo(tmp_path / "gitrepo")
    (repo / ".gitignore").write_text(
        "\n".join(
            [
                "/actions/",
                "findings/",
                "campaigns/*/inputs/",
                "generated_dump.py",
                "/skills/local-*",
                "skills/*/references/local-*.md",
                ".agents/supagents/local-*.md",
                "",
            ]
        ),
        encoding="utf-8",
    )

    # Tracked and non-ignored untracked large files must still be scanned and flagged.
    (repo / "src").mkdir()
    (repo / "src" / "tracked_big.py").write_text("x = 1\n" * 620, encoding="utf-8")
    (repo / "src" / "untracked_big.py").write_text("y = 2\n" * 610, encoding="utf-8")
    (repo / "src" / "small.py").write_text("z = 3\n", encoding="utf-8")

    # Tracked tests/ and vendor/ must remain excluded by source-dir/test-file filters.
    (repo / "tests").mkdir()
    (repo / "tests" / "test_tracked.py").write_text("assert True\n" * 650, encoding="utf-8")
    (repo / "vendor").mkdir()
    (repo / "vendor" / "lib.py").write_text("v = 1\n" * 650, encoding="utf-8")

    # Gitignored directories and files must be excluded from metrics and file-size warnings.
    for rel in (
        "actions/2026-11-30/outputs/build_doc.py",
        "findings/reports/build_dossiers.py",
        "campaigns/2026-11-18/inputs/publish_guide.py",
        "generated_dump.py",
    ):
        target = repo / rel
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text("ignored = 1\n" * 700, encoding="utf-8")

    # Tracked skill and supagent stay counted; gitignored local skill, reference, and supagent are skipped.
    long_bullet = "- " + " ".join(["word"] * 100) + "\n"
    shared_skill = _skill(repo / "skills", "shared", body="Short body.\n")
    (shared_skill.parent / "references").mkdir()
    (shared_skill.parent / "references" / "local-notes.md").write_text("word " * 1_600, encoding="utf-8")
    _skill(repo / "skills", "local-news", body=("word " * 1_600) + "\n" + long_bullet)

    sup = repo / ".agents" / "supagents"
    sup.mkdir(parents=True)
    (sup / "team-review.md").write_text("---\nname: team-review\ndescription: Review.\n---\nShort.\n", encoding="utf-8")
    (sup / "local-draft.md").write_text(
        "---\nname: local-draft\ndescription: Local.\n---\n" + ("word " * 1_600), encoding="utf-8"
    )

    # Tracked symlink and symlinked parent directory must never be dereferenced.
    outside_dir = tmp_path / "outside"
    outside_dir.mkdir()
    (outside_dir / "secret.py").write_text("s = 1\n" * 700, encoding="utf-8")
    (repo / "src" / "linked.py").symlink_to(outside_dir / "secret.py")
    (repo / "src" / "swapped").mkdir()
    (repo / "src" / "swapped" / "secret.py").write_text("s = 1\n", encoding="utf-8")

    subprocess.run(
        [
            "git",
            "-C",
            str(repo),
            "add",
            ".gitignore",
            "src/tracked_big.py",
            "src/small.py",
            "src/linked.py",
            "src/swapped/secret.py",
            "tests/test_tracked.py",
            "vendor/lib.py",
            "skills/shared/SKILL.md",
            ".agents/supagents/team-review.md",
        ],
        check=True,
    )
    shutil.rmtree(repo / "src" / "swapped")
    (repo / "src" / "swapped").symlink_to(outside_dir)

    result = audit_repository(repo, global_root=groot)
    assert result.metrics.skills == 1
    assert result.metrics.supagents == 1
    assert result.metrics.source_files == 3
    assert result.metrics.source_loc == 1_231
    assert [(item.path, item.loc) for item in result.metrics.large_files] == [
        ("src/tracked_big.py", 620),
        ("src/untracked_big.py", 610),
    ]
    assert [(f.code, f.path) for f in result.findings] == [
        ("file-size", "src/tracked_big.py"),
        ("file-size", "src/untracked_big.py"),
    ]


def test_non_git_dir_and_git_failure_fallback_still_scan_via_walk(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    groot = tmp_path / "global_agents"

    # Plain directory without .git scans normally via os.walk.
    plain = tmp_path / "plain"
    (plain / "src").mkdir(parents=True)
    (plain / "src" / "monolith.py").write_text("x = 1\n" * 615, encoding="utf-8")
    plain_res = audit_repository(plain, global_root=groot)
    assert plain_res.metrics.source_files == 1
    assert plain_res.metrics.source_loc == 615
    assert [(f.code, f.path) for f in plain_res.findings] == [("file-size", "src/monolith.py")]

    # Real git repo falls back cleanly when git times out.
    git_repo = _init_git_repo(tmp_path / "timeout_repo")
    (git_repo / "app.py").write_text("x = 1\n" * 605, encoding="utf-8")

    def _boom(_self: object, *_args: object, **_kwargs: object) -> object:
        raise CommandTimeoutError("timed out")

    monkeypatch.setattr(audit_metrics.Runner, "run", _boom)
    fallback_res = audit_repository(git_repo, global_root=groot)
    assert fallback_res.metrics.source_files == 1
    assert fallback_res.metrics.source_loc == 605
    assert [(f.code, f.path) for f in fallback_res.findings] == [("file-size", "app.py")]


def test_git_config_symlink_is_not_dereferenced(tmp_path: Path) -> None:
    from fmind_dot.audit import _is_dot_github_repo

    outside = tmp_path / "outside.conf"
    outside.write_text('[remote "origin"]\n\turl = https://github.com/org/.github.git\n', encoding="utf-8")
    repo = tmp_path / "symlinked-config"
    (repo / ".git").mkdir(parents=True)
    (repo / ".git" / "config").symlink_to(outside)
    assert _is_dot_github_repo(repo, "symlinked-config") is False

    linked_git = tmp_path / "symlinked-dot-git"
    linked_git.mkdir()
    (linked_git / ".git").symlink_to(outside)
    assert _is_dot_github_repo(linked_git, "symlinked-dot-git") is False


def test_audit_scans_extensionless_shebang_scripts_and_skips_plain_docs(tmp_path: Path) -> None:
    groot = tmp_path / "global_agents"
    repo = _init_repo(tmp_path / "shebang_repo")
    bin_dir = repo / "bin"
    bin_dir.mkdir()
    (bin_dir / "big_tool").write_text("#!/usr/bin/env python3\n" + "x = 1\n" * 605, encoding="utf-8")
    (repo / "LICENSE").write_text("MIT License\n" * 700, encoding="utf-8")
    if hasattr(os, "mkfifo"):
        os.mkfifo(bin_dir / "named_pipe")

    result = audit_repository(repo, global_root=groot)
    assert result.metrics.source_files == 1
    assert [(item.path, item.loc) for item in result.metrics.large_files] == [("bin/big_tool", 606)]
    assert [(f.code, f.path) for f in result.findings] == [("file-size", "bin/big_tool")]
