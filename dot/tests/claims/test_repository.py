"""Repository Operations & Harness Trust

Black-box verification of `dot status`, `dot pull`, and `dot trust` against real local Git repositories and harness configs.
"""

from __future__ import annotations

import json
import os
import subprocess
from pathlib import Path
from typing import TYPE_CHECKING

from pytest_claims import claim, record, step

if TYPE_CHECKING:
    from tests.claims.conftest import InitGitRepo, RunCli


def _git(cwd: Path, home: Path, *args: str) -> str:
    env = {
        **os.environ,
        "GIT_CONFIG_GLOBAL": os.devnull,
        "GIT_CONFIG_NOSYSTEM": "1",
        "HOME": str(home),
    }
    res = subprocess.run(["git", *args], cwd=cwd, env=env, capture_output=True, text=True, check=True, timeout=15)
    return res.stdout.strip()


@claim(id="REPO-SYNC", tags=("repository", "cli"))
def test_status_and_pull_fast_forward_clean_repos_and_protect_dirty_or_diverged(
    run_dot: RunCli,
    clean_home: Path,
    init_git_repo: InitGitRepo,
) -> None:
    """`dot status` reports drift (`dot.status/v1`), and `dot pull` fast-forwards clean behind repos while leaving dirty and diverged repos untouched."""
    workspace = clean_home / "ws"
    workspace.mkdir()
    remote = init_git_repo(clean_home / "remote.git", bare=True)

    # Seed upstream remote via a temporary publisher checkout.
    seed = init_git_repo(clean_home / "seed", files={"README.md": "v1\n"})
    _git(seed, clean_home, "remote", "add", "origin", str(remote))
    _git(seed, clean_home, "push", "-q", "-u", "origin", "main")

    # Clone three working repositories from the local bare remote.
    clean_repo = workspace / "alpha-clean"
    dirty_repo = workspace / "beta-dirty"
    diverged_repo = workspace / "gamma-diverged"
    for dst in (clean_repo, dirty_repo, diverged_repo):
        _git(workspace, clean_home, "clone", "-q", str(remote), str(dst))
        _git(dst, clean_home, "config", "user.name", "Claim Runner")
        _git(dst, clean_home, "config", "user.email", "ci@fmind.dev")

    # Advance upstream by one commit.
    (seed / "README.md").write_text("v2\n", encoding="utf-8")
    _git(seed, clean_home, "commit", "-qam", "upstream v2")
    _git(seed, clean_home, "push", "-q", "origin", "main")

    # Make dirty_repo dirty and diverged_repo ahead on a conflicting local commit.
    (dirty_repo / "README.md").write_text("local dirty edit\n", encoding="utf-8")
    (diverged_repo / "LOCAL.md").write_text("local commit\n", encoding="utf-8")
    _git(diverged_repo, clean_home, "add", "LOCAL.md")
    _git(diverged_repo, clean_home, "commit", "-q", "-m", "local divergence")

    with step("Inspect fetched status across all three repos"):
        status_res = run_dot("status", "--fetch", "--json", str(clean_repo), str(dirty_repo), str(diverged_repo))
        assert status_res.returncode == 0, status_res.stderr
        status_data = json.loads(status_res.stdout)
        assert status_data["schema"] == "dot.status/v1"
        assert status_data["remote_state"] == "fetched"
        assert status_data["needs_attention"] is True
        by_name = {entry["name"]: entry for entry in status_data["repositories"]}
        assert by_name["alpha-clean"]["behind"] == 1
        assert by_name["beta-dirty"]["dirty"] is True
        assert (by_name["gamma-diverged"]["ahead"], by_name["gamma-diverged"]["behind"]) == (1, 1)

    with step("Run dot pull and confirm clean repo fast-forwards while dirty skips and diverged reports error"):
        pull_res = run_dot("pull", "--json", str(clean_repo), str(dirty_repo), str(diverged_repo))
        assert pull_res.returncode == 1
        pull_data = json.loads(pull_res.stdout)
        assert pull_data["schema"] == "dot.pull/v1"
        assert pull_data["complete"] is False
        by_path = {Path(entry["path"]).name: entry for entry in pull_data["repositories"]}
        assert by_path["alpha-clean"]["commits"] == 1
        assert (clean_repo / "README.md").read_text(encoding="utf-8") == "v2\n"
        assert by_path["beta-dirty"]["skipped"] == "dirty worktree"
        assert (dirty_repo / "README.md").read_text(encoding="utf-8") == "local dirty edit\n"
        assert "diverged" in by_path["gamma-diverged"]["error"]

    record(
        "Verified status inspection, fast-forward pull, dirty skip, and divergence guard",
        status_schema="dot.status/v1",
        pull_schema="dot.pull/v1",
    )


@claim(id="TRUST-BOUNDARY", tags=("trust", "security", "cli"))
def test_trust_registers_harnesses_filters_origins_and_refuses_home(
    run_dot: RunCli,
    clean_home: Path,
    init_git_repo: InitGitRepo,
) -> None:
    """`dot trust` updates installed harnesses idempotently, filters `trust all` by allowlisted GitHub owners, and refuses `$HOME`."""
    (clean_home / ".gemini/antigravity-cli").mkdir(parents=True)
    (clean_home / ".gemini/config/projects").mkdir(parents=True)
    (clean_home / ".copilot").mkdir(parents=True)
    (clean_home / ".pi/agent").mkdir(parents=True)

    ws = clean_home / "fmind"
    allowed_repo = init_git_repo(ws / "demo", files={"README.md": "# Demo\n"})
    _git(allowed_repo, clean_home, "remote", "add", "origin", "https://github.com/fmind/demo.git")

    foreign_repo = init_git_repo(ws / "other", files={"README.md": "# Other\n"})
    _git(foreign_repo, clean_home, "remote", "add", "origin", "https://github.com/someone-else/other.git")

    cfg = clean_home / ".config/dot.yaml"
    cfg.parent.mkdir(parents=True, exist_ok=True)
    cfg.write_text(
        "schema_version: 3\n"
        "pull:\n"
        "  directories:\n"
        f"    - {ws}\n"
        "trust:\n"
        "  github_owners:\n"
        "    - fmind\n"
        "  agy_projects:\n"
        f"    - {ws}/*\n",
        encoding="utf-8",
    )

    with step("Run dot trust all and confirm only allowlisted owner repo is trusted across all three harnesses"):
        first = run_dot("trust", "all")
        assert first.returncode == 0, first.stderr
        agy = json.loads((clean_home / ".gemini/antigravity-cli/settings.json").read_text(encoding="utf-8"))
        copilot = json.loads((clean_home / ".copilot/config.json").read_text(encoding="utf-8"))
        pi = json.loads((clean_home / ".pi/agent/trust.json").read_text(encoding="utf-8"))
        assert agy["trustedWorkspaces"] == [str(allowed_repo)]
        assert copilot["trustedFolders"] == [str(allowed_repo)]
        assert pi == {str(allowed_repo): True}
        assert len(list((clean_home / ".gemini/config/projects").glob("*.json"))) == 1
        assert "skipped" in first.stdout

    with step("Verify repeated trust is idempotent and trusting HOME is refused"):
        second = run_dot("trust", "all")
        assert second.returncode == 0, second.stderr
        assert "already trusted" in second.stdout

        home_refusal = run_dot("trust", str(clean_home))
        assert home_refusal.returncode == 1
        assert "contains the home directory" in home_refusal.stderr

    record(
        "Verified multi-harness trust, origin allowlist, idempotency, and HOME refusal",
        harnesses=["agy", "copilot", "pi"],
    )
