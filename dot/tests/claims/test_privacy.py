"""Workstation Privacy Guard

Black-box verification of `dot privacy` working-tree, staged-index, commit-history, and fail-closed checks.
"""

from __future__ import annotations

import json
from pathlib import Path
from typing import TYPE_CHECKING

from pytest_claims import claim, record, step

if TYPE_CHECKING:
    from tests.claims.conftest import InitGitRepo, RunCli, RunGit


@claim(id="PRIV-SCAN", tags=("privacy", "security", "cli"))
def test_privacy_passes_clean_repo_and_flags_unapproved_leaks(
    run_dot: RunCli,
    clean_home: Path,
    init_git_repo: InitGitRepo,
    run_git: RunGit,
) -> None:
    """`dot privacy` passes clean repositories and flags unapproved emails, local workstation tokens, staged blobs, and commit-history leaks."""
    dot_cfg = clean_home / ".config/dot.yaml"
    dot_cfg.parent.mkdir(parents=True, exist_ok=True)
    private_token = "acmecorp-workspace"
    dot_cfg.write_text(
        f"schema_version: 3\npull:\n  directories:\n    - ~/{private_token}\n",
        encoding="utf-8",
    )

    repo = init_git_repo(
        clean_home / "demo-repo",
        files={"README.md": "# Demo\n\nContact github@fmind.dev.\n"},
    )

    with step("Confirm a clean repository passes with dot.privacy/v1 JSON"):
        clean_res = run_dot("privacy", "--json", str(repo))
        assert clean_res.returncode == 0, clean_res.stdout + clean_res.stderr
        clean_data = json.loads(clean_res.stdout)
        assert clean_data["schema"] == "dot.privacy/v1"
        assert clean_data["passed"] is True
        assert clean_data["targets"][0]["findings"] == []

    with step("Flag an unapproved email and local workstation token in working-tree files"):
        user, domain = "contractor", "corp-leak.com"
        unapproved_email = f"{user}@{domain}"
        (repo / "notes.txt").write_text(
            f"Owner: {unapproved_email}\nHost: {private_token}\n",
            encoding="utf-8",
        )
        dirty_res = run_dot("privacy", "--json", str(repo))
        assert dirty_res.returncode == 1
        dirty_data = json.loads(dirty_res.stdout)
        assert dirty_data["passed"] is False
        findings = dirty_data["targets"][0]["findings"]
        assert any(unapproved_email in item for item in findings)
        assert any(private_token in item for item in findings)

    with step("Verify --staged catches leaks in staged blobs while ignoring unstaged working-tree edits"):
        (repo / "notes.txt").unlink()
        (repo / "staged.txt").write_text(f"Leaked: {private_token}\n", encoding="utf-8")
        run_git("add", "staged.txt", cwd=repo)
        (repo / "staged.txt").write_text("Clean working tree version\n", encoding="utf-8")

        staged_res = run_dot("privacy", "--staged", "--json", str(repo))
        assert staged_res.returncode == 1
        staged_data = json.loads(staged_res.stdout)
        assert staged_data["passed"] is False
        assert any("staged.txt" in item for item in staged_data["targets"][0]["findings"])

    with step("Verify commit-history scan catches a leaked workstation token in a commit message"):
        run_git("reset", "-q", "HEAD", "--", "staged.txt", cwd=repo)
        run_git("commit", "-q", "--allow-empty", "-m", f"note {private_token}", cwd=repo)
        hist_res = run_dot("privacy", "--json", str(repo))
        assert hist_res.returncode == 1
        hist_data = json.loads(hist_res.stdout)
        assert hist_data["passed"] is False
        assert any(item.startswith("git commit ") for item in hist_data["targets"][0]["findings"])

    record("Verified clean pass, working-tree, staged blob, and commit-history findings", schema="dot.privacy/v1")


@claim(id="PRIV-FAILCLOSED", tags=("privacy", "security", "cli"))
def test_privacy_fails_closed_on_missing_targets_non_git_staged_and_bad_config(
    run_dot: RunCli,
    clean_home: Path,
) -> None:
    """`dot privacy` exits 1 on missing directories, `--staged` outside Git, malformed YAML, and missing explicit `--config`."""
    plain_dir = clean_home / "plain-dir"
    plain_dir.mkdir()

    with step("Report failure for missing target directory and --staged outside Git"):
        missing = run_dot("privacy", "--json", str(clean_home / "no-such-dir"))
        assert missing.returncode == 1
        assert json.loads(missing.stdout)["passed"] is False

        non_git = run_dot("privacy", "--staged", "--json", str(plain_dir))
        assert non_git.returncode == 1
        non_git_data = json.loads(non_git.stdout)
        assert non_git_data["passed"] is False
        assert any("requires a Git repository" in item for item in non_git_data["targets"][0]["findings"])

    with step("Fail closed on malformed config YAML or missing explicit --config path"):
        broken_cfg = clean_home / "broken.yaml"
        broken_cfg.write_text("privacy: [\n", encoding="utf-8")
        bad_yaml = run_dot("-c", str(broken_cfg), "privacy", "--json", str(plain_dir))
        assert bad_yaml.returncode == 1
        assert json.loads(bad_yaml.stdout)["passed"] is False

        missing_cfg = run_dot("-c", str(clean_home / "missing.yaml"), "privacy", "--json", str(plain_dir))
        assert missing_cfg.returncode == 1
        assert json.loads(missing_cfg.stdout)["passed"] is False

    record("Verified fail-closed privacy error paths", exit_code=1)
