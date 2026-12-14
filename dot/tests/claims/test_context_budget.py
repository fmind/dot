"""Agent Context Budget

Black-box verification of `dot context` discovery measurements, `--source` inspection, budget checks, and duplicate guards.
"""

from __future__ import annotations

import json
from pathlib import Path
from typing import TYPE_CHECKING

from pytest_claims import claim, record, step

if TYPE_CHECKING:
    from tests.claims.conftest import RunCli


def _write_skill(root: Path, name: str, description: str) -> None:
    skill_dir = root / name
    skill_dir.mkdir(parents=True, exist_ok=True)
    (skill_dir / "SKILL.md").write_text(
        f"---\nname: {name}\ndescription: {description}\n---\n\n# {name}\n",
        encoding="utf-8",
    )


def _write_subagent(root: Path, name: str, description: str) -> None:
    root.mkdir(parents=True, exist_ok=True)
    (root / f"{name}.md").write_text(
        f"---\nname: {name}\ndescription: {description}\n---\n\n# {name}\n",
        encoding="utf-8",
    )


@claim(id="CTX-BUDGET", tags=("context", "cli"))
def test_context_measures_source_and_project_budgets_with_quiet_json(run_dot: RunCli, clean_home: Path) -> None:
    """`dot context` reports global, local, and combined token budgets (`dot.context/v6`) and honors `--source` and `--quiet`."""
    source = clean_home / "dot-src"
    (source / "dot_agents").mkdir(parents=True)
    (source / "dot_agents/AGENTS.md").write_text("# Global rules\n\nKeep changes scoped.\n", encoding="utf-8")
    _write_skill(source / "skills", "global-skill", "Run global workflow.")
    _write_subagent(source / "dot_agents/supagents", "global-reviewer", "Review global diffs.")

    project = clean_home / "project"
    project.mkdir()
    (project / "AGENTS.md").write_text("# Project rules\n\nRun checks before pushing.\n", encoding="utf-8")
    _write_skill(project / ".agents/skills", "local-skill", "Run local workflow.")
    _write_subagent(project / ".agents/supagents", "local-reviewer", "Review local diffs.")

    with step("Measure source and project catalogs with --check --json"):
        full = run_dot("context", "--source", str(source), "--project", str(project), "--check", "--json")
        assert full.returncode == 0, full.stderr
        data = json.loads(full.stdout)
        assert data["schema"] == "dot.context/v6"
        assert data["passed"] is True
        assert data["totals"]["global"]["skills"] == 1
        assert data["totals"]["local"]["skills"] == 1
        assert data["totals"]["combined"]["skills"] == 2
        assert data["totals"]["combined"]["subagents"] == 2

    with step("Verify --quiet --json emits the compact budget envelope only"):
        quiet = run_dot("context", "--source", str(source), "--project", str(project), "--quiet", "--json")
        assert quiet.returncode == 0, quiet.stderr
        quiet_data = json.loads(quiet.stdout)
        assert set(quiet_data) == {
            "schema",
            "passed",
            "budgets",
            "subagent_budgets",
            "duplicates",
            "duplicate_subagents",
        }

    record(
        "Measured source and project discovery budgets",
        schema="dot.context/v6",
        combined_skills=data["totals"]["combined"]["skills"],
        combined_subagents=data["totals"]["combined"]["subagents"],
    )


@claim(id="CTX-GATES", tags=("context", "cli"))
def test_context_fails_on_budget_overflow_duplicates_and_flag_conflicts(run_dot: RunCli, clean_home: Path) -> None:
    """`dot context --check` exits 1 on over-budget instructions or duplicate names and exits 2 on `--quiet --details`."""
    source = clean_home / "dot-src"
    (source / "dot_agents").mkdir(parents=True)
    (source / "dot_agents/AGENTS.md").write_text("# Global\n", encoding="utf-8")
    _write_skill(source / "skills", "shared-skill", "Global skill.")
    _write_subagent(source / "dot_agents/supagents", "shared-reviewer", "Global reviewer.")

    project = clean_home / "project"
    project.mkdir()
    (project / "AGENTS.md").write_text("# Local\n", encoding="utf-8")

    with step("Reject --quiet combined with --details with exit code 2"):
        conflict = run_dot("context", "--project", str(project), "--quiet", "--details")
        assert conflict.returncode == 2

    with step("Fail --check when local AGENTS.md exceeds the 5,000-token context limit"):
        (project / "AGENTS.md").write_text("x" * 20_500 + "\n", encoding="utf-8")
        overflow = run_dot("context", "--source", str(source), "--project", str(project), "--check", "--json")
        assert overflow.returncode == 1
        overflow_data = json.loads(overflow.stdout)
        assert overflow_data["passed"] is False
        assert overflow_data["budgets"]["local"]["passed"] is False
        (project / "AGENTS.md").write_text("# Local\n", encoding="utf-8")

    with step("Fail --check when duplicate skill or subagent names collide across global and local scopes"):
        _write_skill(project / ".agents/skills", "shared-skill", "Local duplicate skill.")
        _write_subagent(project / ".agents/supagents", "shared-reviewer", "Local duplicate reviewer.")
        dup = run_dot("context", "--source", str(source), "--project", str(project), "--check", "--json")
        assert dup.returncode == 1
        dup_data = json.loads(dup.stdout)
        assert dup_data["passed"] is False
        assert [entry["name"] for entry in dup_data["duplicates"]] == ["shared-skill"]
        assert [entry["name"] for entry in dup_data["duplicate_subagents"]] == ["shared-reviewer"]

    record("Verified budget overflow, duplicate collision, and flag conflict gates", conflict_exit=2, check_fail_exit=1)
