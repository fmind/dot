"""Observable context reports with isolated global and project inputs."""

from __future__ import annotations

import json
from pathlib import Path

import pytest

from fmind_dot.cli import app
from fmind_dot.context_budget import context_report
from fmind_dot.context_discovery import MAX_INPUT_BYTES, ContextEntry, dedupe_entries
from fmind_dot.errors import DotError
from tests.fakes import CliRunner

runner = CliRunner()


def skill(root: Path, name: str, *, description: str = "Run a fixture.") -> Path:
    path = root / "skills" / name / "SKILL.md"
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(f"---\nname: {name}\ndescription: {description}\n---\n# Private instructions\n")
    return path


def subagent(root: Path, name: str, *, description: str = "Review a fixture.") -> Path:
    path = root / "supagents" / f"{name}.md"
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(f"---\nname: {name}\ndescription: {description}\n---\n# Private rubric\n")
    return path


def test_cli_reports_scopes_and_excludes_on_demand_content(tmp_path: Path) -> None:
    global_root, project = tmp_path / ".agents", tmp_path / "project"
    skill(global_root, "global-fixture")
    local = skill(project / ".agents", "local-fixture")
    (local.parent / "references").mkdir()
    (local.parent / "references/large.md").write_text("private reference " * 10_000)
    (global_root / "AGENTS.md").write_text("G" * 16)
    (project / "AGENTS.md").write_text("P" * 8)
    result = runner.invoke(app, ["context", "--project", str(project), "--json", "--check"])
    assert result.exit_code == 0, result.output
    report = json.loads(result.stdout)
    assert report["schema"] == "dot.context/v6"
    assert report["totals"]["global"]["agents_estimated_tokens"] == 4
    assert report["totals"]["local"]["agents_estimated_tokens"] == 2
    assert report["totals"]["combined"]["skills"] == 2
    assert report["passed"] is True
    assert "Private instructions" not in result.stdout
    assert "private reference" not in result.stdout
    before = report["totals"]["combined"]
    local.write_text(local.read_text() + "body only " * 200)
    after = context_report(project, global_root=global_root)["totals"]["combined"]
    assert after["skill_index_estimated_tokens"] == before["skill_index_estimated_tokens"]
    assert after["on_demand_skill_file_estimated_tokens"] > before["on_demand_skill_file_estimated_tokens"]


def test_source_mode_reads_authored_persona_and_both_catalogs(tmp_path: Path) -> None:
    source = tmp_path / "source"
    skill(source, "global-fixture")
    skill(source / ".agents", "local-fixture")
    (source / "dot_agents").mkdir()
    (source / "dot_agents/AGENTS.md").write_text("global source\n")
    (source / "AGENTS.md").write_text("local source\n")
    report = context_report(source, source=source)
    assert report["totals"]["combined"]["skills"] == 2
    assert report["totals"]["combined"]["agents_files"] == 2
    assert report["roots"]["global"]["agents"].endswith("dot_agents/AGENTS.md")


def test_combined_deduplicates_symlinks_and_reports_cross_scope_and_nested_duplicates(tmp_path: Path) -> None:
    global_root, project = tmp_path / ".agents", tmp_path / "project"
    path = skill(global_root, "shared")
    (project / ".agents").mkdir(parents=True)

    # Symlinked skill directory or skill root exposes the same physical file, not a duplicate.
    (project / ".agents/skills").symlink_to(global_root / "skills", target_is_directory=True)
    ok = runner.invoke(app, ["context", "--project", str(project), "--check"])
    assert ok.exit_code == 0
    assert ok.stdout.startswith("PASS")
    assert context_report(project, global_root=global_root)["duplicates"] == []
    (project / ".agents/skills").unlink()

    # Deduplication keeps first-seen entries in order when later entries alias an earlier physical path.
    other = skill(global_root, "beta")
    local = project / ".agents/skills"
    local.mkdir(parents=True)
    (local / "shared").symlink_to(path.parent, target_is_directory=True)
    deduped = dedupe_entries(
        [
            ContextEntry("global", "skill", "shared", str(path), 10),
            ContextEntry("global", "skill", "beta", str(other), 10),
            ContextEntry("local", "skill", "shared", str(local / "shared/SKILL.md"), 10),
        ]
    )
    assert [(e.scope, e.name) for e in deduped] == [("global", "shared"), ("global", "beta")]
    (local / "shared").unlink()

    # Distinct global and local copies fail --check; text abbreviates ~ while JSON keeps absolute paths.
    local_copy = skill(project / ".agents", "shared")
    arguments = ["context", "--project", str(project)]
    assert runner.invoke(app, arguments).exit_code == 0
    checked = runner.invoke(app, [*arguments, "--check"])
    assert checked.exit_code == 1
    assert "Duplicate skill names (FAIL)" in checked.stdout
    assert "    ~/.agents/skills/shared/SKILL.md\n    ~/project/.agents/skills/shared/SKILL.md\n" in checked.stdout
    assert "Rename one skill or remove a copy" in checked.stdout

    as_json = runner.invoke(app, [*arguments, "--check", "--json"])
    assert as_json.exit_code == 1
    report = json.loads(as_json.stdout)
    assert report["passed"] is False
    assert all(b["passed"] for b in report["budgets"].values())
    assert report["duplicates"] == [{"name": "shared", "paths": [str(path), str(local_copy)]}]
    assert "Duplicate skill names: shared." in as_json.stderr
    assert "ON-DEMAND" in runner.invoke(app, [*arguments, "--details"]).stdout

    # Nested same-name skill within one scope is also flagged as a duplicate.
    local_copy.unlink()
    nested = skill(other.parent, "shared")
    nested_rep = context_report(project, global_root=global_root)
    assert nested_rep["passed"] is False
    assert sorted(nested_rep["duplicates"][0]["paths"]) == sorted([str(path), str(nested)])


def test_context_ignores_reserved_skill_directories(tmp_path: Path) -> None:
    global_root, project = tmp_path / ".agents", tmp_path / "project"
    skill(global_root, "global-fixture")
    skill(project / ".agents", "local-fixture")
    synced = global_root / "skills/synced/remote-bucket/remote-skill"
    synced.mkdir(parents=True)
    (synced / "SKILL.md").write_text("---\nname: remote-skill\ndescription: Remote fixture.\n---\n")
    unparsable = synced.parent / "host-format"
    unparsable.mkdir()
    (unparsable / "SKILL.md").write_text("no frontmatter, host-owned format\n")
    before = context_report(tmp_path / "project", global_root=tmp_path / "missing")["budgets"]["global"]
    report = context_report(project, global_root=global_root)
    assert report["totals"]["global"]["skills"] == 1
    # Reserved host directories stay outside the gate.
    assert (
        report["budgets"]["global"]["estimated_tokens"] - before["estimated_tokens"]
        == (report["totals"]["global"]["skill_index_estimated_tokens"])
    )


@pytest.mark.parametrize("scope", ["global", "local"])
@pytest.mark.parametrize(("tokens", "passed"), [(4_999, True), (5_000, False), (5_001, False)])
def test_check_includes_instructions_and_enforces_each_strict_limit(
    tmp_path: Path, scope: str, tokens: int, passed: bool
) -> None:
    global_root, project = tmp_path / ".agents", tmp_path / "project"
    skill(global_root, "global-fixture")
    skill(project / ".agents", "local-fixture")
    report = context_report(project, global_root=global_root)
    index_size = report["totals"][scope]["skill_index_characters"]
    instructions = (global_root if scope == "global" else project) / "AGENTS.md"
    instructions.write_text("x" * (tokens * 4 - index_size))
    arguments = ["context", "--project", str(project)]
    plain = runner.invoke(app, arguments)
    assert plain.exit_code == 0
    assert ("OVER BUDGET" not in plain.stdout) == passed
    text = runner.invoke(app, [*arguments, "--check"])
    assert text.exit_code == (0 if passed else 1)
    # A pass is one line for agents; a failure keeps the full table for diagnosis.
    assert (len(text.stdout.splitlines()) == 1) == passed
    assert ("OVER BUDGET" in text.stdout) != passed
    checked = runner.invoke(app, [*arguments, "--check", "--json"])
    assert checked.exit_code == (0 if passed else 1)
    report = json.loads(checked.stdout)
    assert report["passed"] == passed
    assert report["budgets"][scope] == {
        "limit_exclusive": 5_000,
        "estimated_tokens": tokens,
        "remaining": 4_999 - tokens,
        "passed": passed,
    }
    other_scope = "local" if scope == "global" else "global"
    assert report["budgets"][other_scope]["passed"] is True


def test_combined_total_can_exceed_limit_when_each_scope_fits(tmp_path: Path) -> None:
    global_root, project = tmp_path / ".agents", tmp_path / "project"
    skill(global_root, "global-fixture")
    skill(project / ".agents", "local-fixture")
    (global_root / "AGENTS.md").write_text("g" * 12_000)
    (project / "AGENTS.md").write_text("p" * 12_000)
    result = runner.invoke(app, ["context", "--project", str(project), "--json", "--check"])
    assert result.exit_code == 0
    report = json.loads(result.stdout)
    assert report["totals"]["combined"]["startup_estimated_tokens"] > 5_000
    assert report["passed"] is True
    assert set(report["budgets"]) == {"global", "local"}


@pytest.mark.parametrize(
    "content",
    [
        "no frontmatter",
        "---\nname: broken\n",
        "---\nname: [private: !!bad\n---\n",
        "---\nname: wrong\ndescription: test\n---\n",
        "---\nname: broken\ndescription: 42\n---\n",
        "---\n- private\n---\n",
        pytest.param("---\nmetadata: " + "[" * 1200 + "private" + "]" * 1200 + "\n---\n", id="deep-nesting"),
    ],
)
def test_bad_metadata_fails_without_printing_instruction_content(tmp_path: Path, content: str) -> None:
    path = skill(tmp_path, "broken")
    path.write_text(content)
    with pytest.raises(DotError) as caught:
        context_report(tmp_path, global_root=tmp_path)
    message = str(caught.value).replace(str(path), "")
    assert "private" not in message


def test_broken_symlink_and_oversized_input_fail_instead_of_undercounting(tmp_path: Path) -> None:
    path = skill(tmp_path, "fixture")
    link = path.parent.parent / "retired"
    link.symlink_to(tmp_path / "missing", target_is_directory=True)
    with pytest.raises(DotError, match="broken skill link"):
        context_report(tmp_path, global_root=tmp_path)
    link.unlink()
    path.write_bytes(b"x" * (MAX_INPUT_BYTES + 1))
    with pytest.raises(DotError, match="exceeds 1 MiB"):
        context_report(tmp_path, global_root=tmp_path)
    path.write_bytes(b"\xff")
    with pytest.raises(DotError, match="UTF-8"):
        context_report(tmp_path, global_root=tmp_path)


def test_empty_roots_and_default_home_are_explicit(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.chdir(tmp_path)
    result = runner.invoke(app, ["context", "--json"])
    assert result.exit_code == 0
    report = json.loads(result.stdout)
    assert report["totals"]["combined"]["startup_estimated_tokens"] == 0
    assert report["roots"]["global"]["skills"] == str(tmp_path / ".agents/skills")


def test_invalid_roots_fail_explicitly(tmp_path: Path) -> None:
    with pytest.raises(DotError, match="project directory"):
        context_report(tmp_path / "missing")
    with pytest.raises(DotError, match="invalid dot source"):
        context_report(tmp_path, source=tmp_path)
    with pytest.raises(DotError, match="invalid path"):
        context_report(Path("~no-such-user-dot-test/project"))
    for flag in ("--project", "--source"):
        bad = runner.invoke(app, ["context", flag, "~no-such-user-dot-test/project"])
        assert bad.exit_code == 2
        assert flag in bad.stderr


def test_nonregular_instruction_input_fails_without_opening_it(tmp_path: Path) -> None:
    (tmp_path / "AGENTS.md").mkdir()
    with pytest.raises(DotError, match="not a regular file"):
        context_report(tmp_path, global_root=tmp_path / ".agents")


def test_nested_skill_counts_through_link_but_guide_stays_on_demand(tmp_path: Path) -> None:
    package = skill(tmp_path / "source", "parent")
    nested = skill(package.parent, "child")
    guide = package.parent / "references/ruff.md"
    guide.parent.mkdir()
    guide.write_text("---\nname: ruff\ndescription: Format Python.\n---\n# Ruff\n")
    installed = tmp_path / "global/skills"
    installed.mkdir(parents=True)
    (installed / "parent").symlink_to(package.parent, target_is_directory=True)
    report = context_report(tmp_path, global_root=installed.parent)
    assert report["totals"]["global"]["skills"] == 2
    assert {entry["name"] for entry in report["entries"]} == {"parent", "child"}
    nested.unlink()
    after = context_report(tmp_path, global_root=installed.parent)
    assert after["totals"]["global"]["skills"] == 1
    assert after["totals"]["global"]["skill_index_characters"] < report["totals"]["global"]["skill_index_characters"]


def test_recursive_directory_link_fails_with_recovery_guidance(tmp_path: Path) -> None:
    path = skill(tmp_path, "parent")
    (path.parent / "cycle").symlink_to(path.parent, target_is_directory=True)
    with pytest.raises(DotError, match=r"cyclic skill directory.*remove the recursive link"):
        context_report(tmp_path, global_root=tmp_path)


def test_subagent_discovery_partials_source_mode_and_on_demand_body(tmp_path: Path) -> None:
    global_root, project = tmp_path / ".agents", tmp_path / "project"
    skill(global_root, "global-skill")
    global_sub = subagent(global_root, "fmind-review-code", description="Audit root-cause logic.")
    local_sub = subagent(project / ".agents", "proj-review-domain", description="Audit domain invariants.")
    # Underscore partials (like _reviewer.md) and _partials/ directories are excluded from discovery.
    (global_root / "supagents/_reviewer.md").write_text("---\nAGY:\n  subagent: true\n---\n# Partial\n")
    (global_root / "supagents/_partials").mkdir()
    (global_root / "supagents/_partials/helper.md").write_text("no frontmatter partial\n")

    res = runner.invoke(app, ["context", "--project", str(project), "--details"])
    assert res.exit_code == 0, res.output
    assert "ON-DEMAND" in res.stdout
    assert "global  subagents  ~/.agents/supagents" in res.stdout
    assert "Private rubric" not in res.stdout

    before = context_report(project, global_root=global_root)
    assert before["totals"]["global"]["subagents"] == 1
    assert before["totals"]["local"]["subagents"] == 1
    assert before["totals"]["combined"]["subagents"] == 2
    assert before["subagent_budgets"]["global"]["passed"] is True
    assert (
        before["totals"]["global"]["startup_estimated_tokens"] > before["totals"]["global"]["context_estimated_tokens"]
    )

    # Growing the on-demand subagent body never inflates discovery or startup budgets.
    local_sub.write_text(local_sub.read_text() + "extra rubric line\n" * 300)
    after = context_report(project, global_root=global_root)
    assert (
        after["totals"]["local"]["subagent_index_estimated_tokens"]
        == (before["totals"]["local"]["subagent_index_estimated_tokens"])
    )
    assert (
        after["totals"]["local"]["on_demand_subagent_file_estimated_tokens"]
        > (before["totals"]["local"]["on_demand_subagent_file_estimated_tokens"])
    )

    # --source reads dot_agents/supagents and project .agents/supagents.
    source = tmp_path / "dot-source"
    skill(source, "global-skill")
    (source / "dot_agents/supagents").mkdir(parents=True)
    (source / "dot_agents/AGENTS.md").write_text("# Global\n")
    (source / "dot_agents/supagents/fmind-review-code.md").write_text(global_sub.read_text())
    src_report = context_report(project, source=source)
    assert src_report["totals"]["global"]["subagents"] == 1
    assert src_report["totals"]["local"]["subagents"] == 1
    assert src_report["roots"]["global"]["subagents"].endswith("dot_agents/supagents")


@pytest.mark.parametrize("scope", ["global", "local"])
@pytest.mark.parametrize(("tokens", "passed"), [(1_999, True), (2_000, False), (2_001, False)])
def test_subagent_budget_enforces_strict_per_scope_limit(tmp_path: Path, scope: str, tokens: int, passed: bool) -> None:
    global_root, project = tmp_path / ".agents", tmp_path / "project"
    project.mkdir()
    skill(global_root, "global-fixture")
    # Seed 3,500 AGENTS.md tokens so combined startup exceeds 5,000 while both decoupled caps still pass at 1,999.
    ((global_root if scope == "global" else project) / "AGENTS.md").write_text("a" * 14_000)
    target_root = global_root if scope == "global" else project / ".agents"
    role = subagent(target_root, "review-role", description="x")
    base = context_report(project, global_root=global_root)["totals"][scope]["subagent_index_characters"]
    role.write_text(f"---\nname: review-role\ndescription: {'x' * (tokens * 4 - base + 1)}\n---\n# Rubric\n")

    arguments = ["context", "--project", str(project)]
    plain = runner.invoke(app, arguments)
    assert plain.exit_code == 0
    assert ("OVER BUDGET" not in plain.stdout) == passed
    checked = runner.invoke(app, [*arguments, "--check"])
    assert checked.exit_code == (0 if passed else 1)
    assert (len(checked.stdout.splitlines()) == 1) == passed
    as_json = runner.invoke(app, [*arguments, "--check", "--json"])
    assert as_json.exit_code == (0 if passed else 1)
    assert ("subagent budget exceeded" in as_json.stderr) != passed
    report = json.loads(as_json.stdout)
    assert report["passed"] == passed
    assert report["totals"][scope]["startup_estimated_tokens"] > 5_000
    assert report["budgets"][scope]["passed"] is True
    assert report["subagent_budgets"][scope] == {
        "limit_exclusive": 2_000,
        "estimated_tokens": tokens,
        "remaining": 1_999 - tokens,
        "passed": passed,
    }


def test_subagent_duplicates_symlinks_and_fail_closed_validation(tmp_path: Path) -> None:
    global_root, project = tmp_path / ".agents", tmp_path / "project"
    g_sub = subagent(global_root, "shared-review")
    (project / ".agents").mkdir(parents=True)
    # Symlinked supagents directory points to the same physical file, so it is not a duplicate.
    (project / ".agents/supagents").symlink_to(global_root / "supagents", target_is_directory=True)
    assert runner.invoke(app, ["context", "--project", str(project), "--check"]).exit_code == 0
    (project / ".agents/supagents").unlink()

    # Distinct copies sharing a subagent name fail --check in both text and JSON modes.
    l_sub = subagent(project / ".agents", "shared-review")
    checked = runner.invoke(app, ["context", "--project", str(project), "--check"])
    assert checked.exit_code == 1
    assert "Duplicate subagent names (FAIL)" in checked.stdout
    assert (
        "    ~/.agents/supagents/shared-review.md\n    ~/project/.agents/supagents/shared-review.md\n" in checked.stdout
    )
    as_json = runner.invoke(app, ["context", "--project", str(project), "--check", "--json"])
    assert as_json.exit_code == 1
    parsed = json.loads(as_json.stdout)
    assert parsed["duplicate_subagents"] == [{"name": "shared-review", "paths": [str(g_sub), str(l_sub)]}]
    assert "Duplicate subagent names: shared-review." in as_json.stderr
    l_sub.unlink()

    # Fail closed on mismatched stem, missing description, broken _retired symlink, cycle, and non-dir root.
    g_sub.write_text("---\nname: wrong-name\ndescription: Valid.\n---\n")
    with pytest.raises(DotError, match="invalid subagent name"):
        context_report(project, global_root=global_root)
    g_sub.write_text("---\nname: shared-review\ndescription: '   '\n---\n")
    with pytest.raises(DotError, match="missing subagent description"):
        context_report(project, global_root=global_root)
    g_sub.write_text("---\nname: shared-review\ndescription: Valid.\n---\n")

    dangling_partial = global_root / "supagents/_retired.md"
    dangling_partial.symlink_to(tmp_path / "missing.md")
    with pytest.raises(DotError, match="broken subagent link"):
        context_report(project, global_root=global_root)
    dangling_partial.unlink()

    cycle = global_root / "supagents/loop"
    cycle.symlink_to(global_root / "supagents", target_is_directory=True)
    with pytest.raises(DotError, match="cyclic subagent directory"):
        context_report(project, global_root=global_root)
    cycle.unlink()

    bad_root = project / ".agents/supagents"
    bad_root.rmdir()
    bad_root.write_text("not a directory\n")
    with pytest.raises(DotError, match="invalid subagent directory"):
        context_report(project, global_root=global_root)


def test_compiled_host_agents_shadowing_global_subagents_fail_check(tmp_path: Path) -> None:
    global_root, project = tmp_path / ".agents", tmp_path / "project"
    g_sub = subagent(global_root, "fmind-review-code")
    # Legitimate project-local compiled agents with non-global names must pass cleanly.
    local_agy = project / ".agents/agents/acme-review-domain.md"
    local_agy.parent.mkdir(parents=True)
    local_agy.write_text("---\nname: acme-review-domain\ndescription: Local domain audit.\n---\n")
    local_cop = project / ".github/agents/acme-review-domain.agent.md"
    local_cop.parent.mkdir(parents=True)
    local_cop.write_text("---\nname: acme-review-domain\ndescription: Local domain audit.\n---\n")
    clean = context_report(project, global_root=global_root)
    assert clean["passed"] is True
    assert clean["duplicate_subagents"] == []

    # Any project agent shadowing a global name fails closed (nested, renamed, hidden, case, BOM, merge keys).
    shadow_cases = [
        (project / ".agents/agents/fmind-review-code.md", "---\nname: fmind-review-code\n---\n"),
        (project / ".agents/agents/fmind-review-code/agent.md", "# Unparsed shadowing body\n"),
        (project / ".agents/agents/innocent.md", "--- \nname: fmind-review-code\ndescription: Spoofed.\n--- \n"),
        (project / ".agents/agents/_shadow.md", "---\nname: fmind-review-code\n---\n"),
        (project / ".agents/agents/_sub/fmind-review-code.md", "# Nested underscore dir\n"),
        (project / ".agents/agents/.hidden.md", "---\nname: fmind-review-code\n---\n"),
        (project / ".agents/agents/FMIND-REVIEW-CODE.MD", "# Case-insensitive macOS collision\n"),
        (project / ".agents/agents/bom.md", "\ufeff---\nname: fmind-review-code\n---\n"),
        (
            project / ".agents/agents/merge.md",
            "---\nbase: &b\n  name: fmind-review-code\n<<: *b\n---\n",
        ),
        (project / ".github/agents/fmind-review-code.agent.md", "---\nname: fmind-review-code\n---\n"),
        (project / ".pi/agents/fmind-review-code.md", "---\nname: fmind-review-code\n---\n"),
    ]
    for shadow_path, body in shadow_cases:
        shadow_path.parent.mkdir(parents=True, exist_ok=True)
        shadow_path.write_text(body)
        report = context_report(project, global_root=global_root)
        assert report["passed"] is False, f"expected shadowing failure for {shadow_path}"
        assert report["duplicate_subagents"] == [{"name": "fmind-review-code", "paths": [str(g_sub), str(shadow_path)]}]
        shadow_path.unlink()
        if shadow_path.parent.name in {"fmind-review-code", "_sub"}:
            shadow_path.parent.rmdir()

    # Case-insensitive collision inside .agents/supagents/ also fails consistently.
    upper_sup = subagent(project / ".agents", "FMIND-REVIEW-CODE")
    upper_rep = context_report(project, global_root=global_root)
    assert upper_rep["passed"] is False
    assert upper_rep["duplicate_subagents"] == [{"name": "fmind-review-code", "paths": [str(g_sub), str(upper_sup)]}]
    upper_sup.unlink()

    # Duplicate YAML keys, unhashable keys, or malformed frontmatter in compiled host agents fail closed with DotError.
    for bad_fm in (
        "---\nname: fmind-review-code\nname: innocent\n---\n",
        "---\n[a]: 1\n---\n",
        "---\n!!map 'not-a-map'\n---\n",
    ):
        bad_agent = project / ".agents/agents/bad.md"
        bad_agent.write_text(bad_fm)
        with pytest.raises(DotError, match="invalid frontmatter"):
            context_report(project, global_root=global_root)
        bad_agent.unlink()


def test_narrow_terminal_large_deficits_help_and_unresolvable_home(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.setenv("COLUMNS", "52")
    global_root, project = tmp_path / ".agents", tmp_path / ("deep-project-" + "segment-" * 8)
    project.mkdir()
    subagent(global_root, "shared-review", description="r" * 10_000)
    (global_root / "AGENTS.md").write_text("g" * 60_000)
    subagent(project / ".agents", "shared-review", description="local copy")

    checked = runner.invoke(app, ["context", "--project", str(project), "--check"])
    assert checked.exit_code == 1
    table_lines = [line for line in checked.stdout.splitlines() if line.startswith(("global ", "local ", "combined "))]
    assert len(table_lines) == 3
    assert table_lines[0].endswith(" OVER BUDGET")
    assert "-10,001" in table_lines[0]
    # Long duplicate paths keep all 4 leading spaces even when COLUMNS is narrower than the path.
    assert any(line.startswith("    ~/deep-project-") for line in checked.stdout.splitlines())

    as_json = runner.invoke(app, ["context", "--project", str(project), "--check", "--json"])
    assert as_json.exit_code == 1
    assert "Global context budget exceeded:" in as_json.stderr
    assert "Global subagent budget exceeded:" in as_json.stderr

    def bad_expand(self: Path) -> Path:
        if str(self).startswith("~"):
            raise RuntimeError("home directory unknown")
        return self

    monkeypatch.setattr(Path, "expanduser", bad_expand)
    with pytest.raises(DotError, match=r"invalid path ~/\.agents"):
        context_report(project)


def test_context_quiet_json_text_and_details_conflict(tmp_path: Path) -> None:
    global_root, project = tmp_path / ".agents", tmp_path / "project"
    skill(global_root, "global-fixture")
    skill(project / ".agents", "local-fixture")
    (global_root / "AGENTS.md").write_text("# Global\n")
    (project / "AGENTS.md").write_text("# Local\n")
    source = tmp_path / "src"
    skill(source, "global-fixture")
    skill(source / ".agents", "local-fixture")
    (source / "dot_agents").mkdir()
    (source / "dot_agents/AGENTS.md").write_text("# Global\n")
    (source / "AGENTS.md").write_text("# Local\n")

    conflict = runner.invoke(app, ["context", "--source", str(source), "--project", str(source), "-q", "--details"])
    assert conflict.exit_code == 2
    assert "--quiet" in conflict.stderr

    q_json = runner.invoke(
        app, ["context", "--source", str(source), "--project", str(source), "--check", "--json", "-q"]
    )
    assert q_json.exit_code == 0
    assert len(q_json.stdout.encode("utf-8")) < 512
    doc = json.loads(q_json.stdout)
    assert set(doc) == {"schema", "passed", "budgets", "subagent_budgets", "duplicates", "duplicate_subagents"}
    assert doc["passed"] is True

    q_txt = runner.invoke(app, ["context", "--source", str(source), "--project", str(source), "-q"])
    assert q_txt.exit_code == 0
    assert q_txt.stdout.startswith("PASS context <")
    assert len(q_txt.stdout.splitlines()) == 1

    (source / "AGENTS.md").write_text("x" * 25_000)
    q_fail = runner.invoke(app, ["context", "--source", str(source), "--project", str(source), "--check", "-q"])
    assert q_fail.exit_code == 1
    assert "Local context budget exceeded" in q_fail.stdout


def test_local_agents_soft_warning_threshold_stays_non_blocking(tmp_path: Path) -> None:
    global_root, project = tmp_path / ".agents", tmp_path / "project"
    skill(global_root, "global-fixture")
    project.mkdir()
    (global_root / "AGENTS.md").write_text("g" * 8_800)
    (project / "AGENTS.md").write_text("a" * 4_800)
    at_target = runner.invoke(app, ["context", "--project", str(project), "--check"])
    assert at_target.exit_code == 0
    assert "WARN" not in at_target.stdout
    assert context_report(project, global_root=global_root)["warnings"] == []

    (project / "AGENTS.md").write_text("a" * 4_804)
    plain = runner.invoke(app, ["context", "--project", str(project)])
    assert plain.exit_code == 0
    assert "Warnings (non-blocking)" in plain.stdout
    assert "1,201 estimated tokens (> 1,200 target)" in plain.stdout

    checked = runner.invoke(app, ["context", "--project", str(project), "--check"])
    assert checked.exit_code == 0
    assert len(checked.stdout.splitlines()) == 1
    assert "WARN local AGENTS.md 1,201 > 1,200" in checked.stdout

    quiet = runner.invoke(app, ["context", "--project", str(project), "--check", "-q"])
    assert quiet.exit_code == 0
    assert "WARN" not in quiet.stdout

    as_json = runner.invoke(app, ["context", "--project", str(project), "--json", "--check"])
    assert as_json.exit_code == 0
    report = json.loads(as_json.stdout)
    assert report["passed"] is True
    assert len(report["warnings"]) == 1
    assert "1,201 estimated tokens" in report["warnings"][0]

    (global_root / "AGENTS.md").write_text("g" * 8_804)  # 2,201 tokens > 2,200 target
    both_checked = runner.invoke(app, ["context", "--project", str(project), "--check"])
    assert both_checked.exit_code == 0
    assert "global AGENTS.md 2,201 > 2,200" in both_checked.stdout
    assert "local AGENTS.md 1,201 > 1,200" in both_checked.stdout


def test_project_agents_json_fails_closed(tmp_path: Path) -> None:
    global_root, project = tmp_path / ".agents", tmp_path / "project"
    subagent(global_root, "fmind-review-code")
    manifest = project / ".agents/agents.json"
    manifest.parent.mkdir(parents=True)
    manifest.write_text('{"entries": []}\n', encoding="utf-8")
    with pytest.raises(DotError, match=r"unsupported project agents\.json manifest"):
        context_report(project, global_root=global_root)

    manifest.unlink()
    manifest.symlink_to(tmp_path / "elsewhere.json")
    with pytest.raises(DotError, match=r"unsupported project agents\.json manifest"):
        context_report(project, global_root=global_root)
