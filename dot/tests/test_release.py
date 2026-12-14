from __future__ import annotations

import io
from collections.abc import Mapping, Sequence
from pathlib import Path
from typing import IO, override

import pytest

from dot_tasks import release
from dot_tasks.release import (
    Commit,
    next_release_version,
    parse_commits,
    read_release_version,
    run_release,
    validate_release_status,
)
from fmind_dot.errors import DotError
from fmind_dot.process import CommandResult, Runner
from fmind_dot.state import State
from tests.fakes import TerminalIO, make_state

TAG = "v1.27.0"
GIT_LOG_COMMITS = ("git", "log", "--no-merges", "--format=%s%x1f%b%x1e", "v1.26.2..HEAD")
SAMPLE_LOG = "feat(dot): add native release notes\x1f\x1e\nfix(ci): handle signed tags\x1f\x1e\n"
RESTORE = ("git", "restore", "--staged", "--worktree", "--", "dot/pyproject.toml", "dot/uv.lock")
PUSH = ("git", "push", "--no-verify", "--atomic", "origin", "HEAD:refs/heads/main", f"refs/tags/{TAG}")
COMMIT = ("git", "commit", "-m", f"chore(release): {TAG}")
DEPLOY = ("mise", "run", "deploy")


class ReleaseRunner(Runner):
    """Record git and mise while running uv's real version and lock writer offline."""

    def __init__(self, root: Path) -> None:
        super().__init__()
        self.calls: list[tuple[str, ...]] = []
        self.interactive_calls: list[tuple[str, ...]] = []
        self.installed = {"git", "mise", "uv"}
        self.responses: dict[tuple[str, ...], CommandResult | BaseException] = {
            ("git", "rev-parse", "--show-toplevel"): CommandResult(str(root), "", 0),
            ("git", "branch", "--show-current"): CommandResult("main", "", 0),
            ("git", "rev-parse", "HEAD"): CommandResult("b" * 40, "", 0),
            ("git", "rev-parse", "origin/main"): CommandResult("b" * 40, "", 0),
            GIT_LOG_COMMITS: CommandResult(SAMPLE_LOG, "", 0),
            ("git", "status", "--porcelain=v1", "-z", "--untracked-files=all"): CommandResult(
                " M dot/pyproject.toml\0 M dot/uv.lock\0", "", 0
            ),
        }
        self.interactive_codes: dict[tuple[str, ...], int | BaseException] = {}

    @override
    def which(self, command: str) -> Path | None:
        return Path("/usr/bin") / command if command in self.installed else None

    @override
    def run(
        self,
        args: Sequence[str],
        *,
        cwd: Path | None = None,
        input_text: str | None = None,
        env: Mapping[str, str] | None = None,
        timeout: float | None = None,
        check: bool = True,
    ) -> CommandResult:
        del input_text
        call = tuple(args)
        self.calls.append(call)
        if args[0] == "uv":
            return Runner().run(
                args, cwd=cwd, env={**(env or {}), "UV_OFFLINE": "1", "UV_LOCKED": "0"}, timeout=timeout
            )
        response = self.responses.get(call, CommandResult("", "", 0))
        if isinstance(response, BaseException):
            raise response
        if check and response.returncode != 0:
            raise DotError(f"command failed ({response.returncode}): {args[0]}")
        return response

    @override
    def interactive(
        self,
        args: Sequence[str],
        *,
        cwd: Path | None = None,
        stdin: IO[str] | None = None,
        stdout: IO[str] | None = None,
        stderr: IO[str] | None = None,
        env: Mapping[str, str] | None = None,
    ) -> int:
        del cwd, stdin, stdout, stderr, env
        call = tuple(args)
        self.interactive_calls.append(call)
        code = self.interactive_codes.get(call, 0)
        if isinstance(code, BaseException):
            raise code
        return code


@pytest.fixture
def project(tmp_path: Path) -> Path:
    package = tmp_path / "dot"
    package.mkdir()
    # A dependency-free package keeps the real uv lock rewrite hermetic.
    (package / "pyproject.toml").write_text(
        '[project]\nname = "fmind-dot"\nversion = "1.26.2"\nrequires-python = ">=3.14"\ndependencies = []\n'
    )
    Runner().run(["uv", "lock", "--project", str(package)], env={"UV_OFFLINE": "1", "UV_LOCKED": "0"})
    return tmp_path


def test_release_bumps_validates_commits_tags_and_pushes_atomically(project: Path) -> None:
    runner = ReleaseRunner(project)
    state = make_state(runner)

    assert run_release(state, yes=True) == TAG

    assert read_release_version(project) == "1.27.0"
    assert 'version = "1.27.0"' in (project / "dot/uv.lock").read_text()
    assert not any(call[0] in {"git-cliff", "dprint"} for call in runner.calls)
    assert runner.interactive_calls == [
        ("mise", "run", "all"),
        ("mise", "run", "test:starters"),
        ("mise", "run", "check:completions"),
        COMMIT,
        PUSH,
        DEPLOY,
    ]
    assert runner.calls[-1] == ("git", "tag", TAG, "-m", TAG)
    assert RESTORE not in runner.calls


@pytest.mark.parametrize("task", ["all", "test:starters", "check:completions"])
def test_gate_failure_keeps_generated_files_without_tagging(project: Path, task: str) -> None:
    runner = ReleaseRunner(project)
    runner.interactive_codes[("mise", "run", task)] = 1
    state = make_state(runner)

    with pytest.raises(DotError, match=f"project {task} failed"):
        run_release(state, yes=True)

    assert RESTORE not in runner.calls
    assert read_release_version(project) == "1.27.0"
    assert isinstance(state.stderr, io.StringIO)
    assert "Review git diff and git diff --cached before retrying" in state.stderr.getvalue()
    assert COMMIT not in runner.interactive_calls
    assert not any(call[:2] == ("git", "tag") and "-m" in call for call in runner.calls)
    assert PUSH not in runner.interactive_calls


def test_failed_commit_hook_keeps_generated_files_without_tagging(project: Path) -> None:
    runner = ReleaseRunner(project)
    runner.interactive_codes[COMMIT] = 1

    with pytest.raises(DotError, match="release commit failed; see the hook output above"):
        run_release(make_state(runner), yes=True)

    assert RESTORE not in runner.calls
    assert read_release_version(project) == "1.27.0"
    assert not any(call[:2] == ("git", "tag") and "-m" in call for call in runner.calls)
    assert PUSH not in runner.interactive_calls


def test_interrupt_keeps_generated_files_and_propagates(project: Path) -> None:
    runner = ReleaseRunner(project)
    runner.interactive_codes[("mise", "run", "all")] = KeyboardInterrupt()

    with pytest.raises(KeyboardInterrupt):
        run_release(make_state(runner), yes=True)

    assert RESTORE not in runner.calls
    assert read_release_version(project) == "1.27.0"


def test_failed_preparation_preserves_concurrent_work_and_index(project: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    git = Runner()
    git.run(["git", "init", "--initial-branch=main", str(project)])
    git.run(["git", "add", "."], cwd=project)
    git.run(
        ["git", "-c", "user.name=Fixture", "-c", "user.email=fixture@example.com", "commit", "-m", "baseline"],
        cwd=project,
    )
    runner = ReleaseRunner(project)
    original_run = runner.run

    def run_with_real_restore(
        args: Sequence[str],
        *,
        cwd: Path | None = None,
        input_text: str | None = None,
        env: Mapping[str, str] | None = None,
        timeout: float | None = None,
        check: bool = True,
    ) -> CommandResult:
        if tuple(args[:2]) == ("git", "restore"):
            return git.run(args, cwd=project)
        return original_run(args, cwd=cwd, input_text=input_text, env=env, timeout=timeout, check=check)

    def failing_prepare(_state: State, root: Path, _tag: str) -> None:
        pyproject = root / "dot/pyproject.toml"
        original = pyproject.read_text()
        pyproject.write_text(original + "# Concurrent staged work\n")
        git.run(["git", "add", "dot/pyproject.toml"], cwd=root)
        pyproject.write_text(pyproject.read_text() + "# Concurrent unstaged work\n")
        raise DotError("gate failed")

    monkeypatch.setattr(runner, "run", run_with_real_restore)
    monkeypatch.setattr(release, "_prepare", failing_prepare)
    with pytest.raises(DotError, match="gate failed"):
        run_release(make_state(runner), yes=True)
    assert (
        (project / "dot/pyproject.toml").read_text().endswith("# Concurrent staged work\n# Concurrent unstaged work\n")
    )
    assert git.run(["git", "show", ":dot/pyproject.toml"], cwd=project).stdout.endswith("# Concurrent staged work\n")


def test_failed_tag_reports_the_local_release_commit_and_its_recovery(project: Path) -> None:
    runner = ReleaseRunner(project)
    runner.responses[("git", "tag", TAG, "-m", TAG)] = CommandResult("", "", 128)

    with pytest.raises(DotError, match=r"tagging failed after the local release commit.*git tag v1\.27\.0"):
        run_release(make_state(runner), yes=True)

    assert PUSH not in runner.interactive_calls
    assert RESTORE not in runner.calls


def test_failed_push_reports_the_local_release_and_skips_deploy(project: Path) -> None:
    runner = ReleaseRunner(project)
    runner.interactive_codes[PUSH] = 1

    with pytest.raises(DotError, match=r"release commit and tag v1\.27\.0 are local.*then: mise run deploy"):
        run_release(make_state(runner), yes=True)

    assert DEPLOY not in runner.interactive_calls


def test_failed_deploy_after_push_reports_the_published_release(project: Path) -> None:
    runner = ReleaseRunner(project)
    runner.interactive_codes[DEPLOY] = 1

    with pytest.raises(DotError, match=r"pushed v1\.27\.0, but refreshing the installed CLI failed"):
        run_release(make_state(runner), yes=True)

    assert RESTORE not in runner.calls


def test_release_preflight_rejects_unsafe_repository_states(project: Path) -> None:
    runner = ReleaseRunner(project)
    runner.installed.discard("uv")
    with pytest.raises(DotError, match="required tools are missing: uv"):
        run_release(make_state(runner), yes=True)

    runner = ReleaseRunner(project)
    runner.responses[("git", "status", "--porcelain")] = CommandResult(" M README.md", "", 0)
    with pytest.raises(DotError, match="uncommitted"):
        run_release(make_state(runner), yes=True)

    runner = ReleaseRunner(project)
    runner.responses[("git", "branch", "--show-current")] = CommandResult("feature", "", 0)
    with pytest.raises(DotError, match="requires branch 'main'"):
        run_release(make_state(runner), yes=True)

    runner = ReleaseRunner(project)
    runner.responses[("git", "rev-parse", "origin/main")] = CommandResult("a" * 40, "", 0)
    with pytest.raises(DotError, match="HEAD must equal origin/main"):
        run_release(make_state(runner), yes=True)

    runner = ReleaseRunner(project)
    runner.responses[("git", "fetch", "--prune", "--tags", "origin")] = CommandResult(
        "", "From github.com:o/r\n ! [rejected]  v1.0.0 -> v1.0.0  (would clobber existing tag)\n", 1
    )
    with pytest.raises(DotError, match=r"git fetch failed \(1\): local tags differ.*git fetch --tags --force"):
        run_release(make_state(runner), yes=True)

    runner = ReleaseRunner(project)
    runner.responses[("git", "tag", "--list", TAG)] = CommandResult(TAG, "", 0)
    with pytest.raises(DotError, match=r"tag v1\.27\.0 already exists locally"):
        run_release(make_state(runner), yes=True)
    assert not runner.interactive_calls
    assert read_release_version(project) == "1.26.2"


def test_no_change_and_cancellation_have_no_side_effects(project: Path) -> None:
    runner = ReleaseRunner(project)
    runner.responses[GIT_LOG_COMMITS] = CommandResult("", "", 0)
    assert run_release(make_state(runner), yes=True) is None

    runner = ReleaseRunner(project)
    runner.responses[GIT_LOG_COMMITS] = CommandResult("chore(release): v1.26.2\x1f\x1e\n", "", 0)
    assert run_release(make_state(runner), yes=True) is None

    runner = ReleaseRunner(project)
    stdout, stderr = io.StringIO(), io.StringIO()
    state = State(runner=runner, stdin=TerminalIO("n\n"), stdout=stdout, stderr=stderr)
    assert run_release(state) is None
    assert "Prepare and tag v1.27.0 for publication? [y/N]: " in stderr.getvalue()
    assert "Prepare and tag" not in stdout.getvalue()
    assert "Release canceled." in stdout.getvalue()

    runner = ReleaseRunner(project)
    with pytest.raises(DotError, match="pass --yes"):
        run_release(State(runner=runner, stdin=io.StringIO("y\n"), stdout=io.StringIO(), stderr=io.StringIO()))

    assert read_release_version(project) == "1.26.2"
    assert not runner.interactive_calls


def test_release_status_is_confined_to_generated_files() -> None:
    validate_release_status(" M dot/pyproject.toml\0 M dot/uv.lock\0")
    with pytest.raises(DotError, match=r"unrelated paths: README\.md"):
        validate_release_status(" M dot/pyproject.toml\0?? README.md\0")
    with pytest.raises(DotError, match=r"unrelated paths: docs/new\.md, docs/old\.md$"):
        validate_release_status("R  docs/new.md\0docs/old.md\0 M dot/pyproject.toml\0")


def test_release_version_rejects_missing_and_dynamic_versions(tmp_path: Path) -> None:
    (tmp_path / "dot").mkdir()
    with pytest.raises(DotError, match="failed to read"):
        read_release_version(tmp_path)
    (tmp_path / "dot/pyproject.toml").write_text('[project]\ndynamic = ["version"]\n')
    with pytest.raises(DotError, match="static string"):
        read_release_version(tmp_path)


def test_parse_commits_handles_conventional_breaking_and_unscoped() -> None:
    raw = (
        "feat(dot)!: drop legacy command\x1f\x1e\n"
        "fix: tighten check\x1fDetails\n\nBREAKING CHANGE: flag removed\x1e\n"
        "chore(release): v1.26.2\x1f\x1e\n"
        "non conventional note\x1f\x1e\n"
    )
    assert parse_commits(raw) == [
        Commit(kind="feat", scope="dot", breaking=True),
        Commit(kind="fix", scope=None, breaking=True),
        Commit(kind=None, scope=None, breaking=False),
    ]


@pytest.mark.parametrize(
    ("current", "commits", "expected"),
    [
        ("v1.2.3", [Commit("fix", None, False)], "v1.2.4"),
        ("v1.2.3", [Commit("docs", "skills", False)], "v1.2.4"),
        ("v1.2.3", [Commit("feat", "dot", False), Commit("fix", None, False)], "v1.3.0"),
        ("v1.2.3", [Commit("refactor", None, True), Commit("feat", None, False)], "v2.0.0"),
        ("v1.2.3", [], None),
    ],
)
def test_next_release_version_follows_conventional_semver(
    current: str, commits: list[Commit], expected: str | None
) -> None:
    assert next_release_version(current, commits) == expected


def test_next_release_version_rejects_invalid_current_tag() -> None:
    with pytest.raises(DotError, match="invalid semantic version"):
        next_release_version("v1.2.3-rc.1", [Commit("fix", None, False)])
