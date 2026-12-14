"""Prepare, tag, and push this repository's next release; CD publishes it."""

import argparse
import os
import re
import sys
import tomllib
from collections.abc import Sequence
from dataclasses import dataclass
from pathlib import Path

from dot_tasks import ROOT
from fmind_dot.errors import DotError
from fmind_dot.process import sigterm_as_keyboard_interrupt
from fmind_dot.repository import git_failure
from fmind_dot.state import State, require_tools

_RELEASE_VERSION_FILE = Path("dot/pyproject.toml")
_RELEASE_GENERATED_FILES = (_RELEASE_VERSION_FILE, Path("dot/uv.lock"))
_CD_URL = "https://github.com/fmind/dot/actions/workflows/cd.yml"
_RELEASE_GATES = ("all", "test:starters", "check:completions")
_GIT_TIMEOUT_SECONDS = 300
_TOOL_TIMEOUT_SECONDS = 600
# Pre-releases/build suffixes normalize differently in PEP 440 distribution names.
_SEMVER_TAG = re.compile(r"^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$")
_CONVENTIONAL = re.compile(r"^(?P<kind>[a-z]+)(?:\((?P<scope>[^()\r\n]+)\))?(?P<breaking>!)?:\s+.+$")
_BREAKING_FOOTER = re.compile(r"(?m)^BREAKING[ -]CHANGE:\s+")
_KEEP_HINT = (
    "Release preparation stopped; changes were kept in dot/pyproject.toml and dot/uv.lock. "
    "Review git diff and git diff --cached before retrying; to drop only the generated release edits, "
    "run git restore --staged --worktree -- dot/pyproject.toml dot/uv.lock\n"
)


@dataclass(frozen=True, slots=True)
class Commit:
    """Parsed commit metadata used to compute the next SemVer bump."""

    kind: str | None
    scope: str | None
    breaking: bool


def parse_commits(log_output: str) -> list[Commit]:
    """Parse `%s%x1f%b%x1e` git log records into non-release commit entries."""
    commits: list[Commit] = []
    for raw_record in log_output.split("\x1e"):
        record = raw_record.strip()
        if not record:
            continue
        subject, _, body = record.partition("\x1f")
        subject = subject.strip()
        if not subject:
            continue
        match = _CONVENTIONAL.fullmatch(subject)
        if match:
            kind, scope = match.group("kind"), match.group("scope")
            if kind == "chore" and scope == "release":
                continue
            breaking = bool(match.group("breaking") or _BREAKING_FOOTER.search(body))
            commits.append(Commit(kind=kind, scope=scope, breaking=breaking))
        else:
            commits.append(Commit(kind=None, scope=None, breaking=bool(_BREAKING_FOOTER.search(body))))
    return commits


def next_release_version(current_tag: str, commits: Sequence[Commit]) -> str | None:
    """Compute the next `vX.Y.Z` tag from Conventional Commits, or None when empty."""
    match = _SEMVER_TAG.fullmatch(current_tag)
    if not match:
        raise DotError(f"invalid semantic version tag {current_tag!r}")
    if not commits:
        return None
    major, minor, patch = map(int, match.groups())
    if any(commit.breaking for commit in commits):
        return f"v{major + 1}.0.0"
    if any(commit.kind == "feat" for commit in commits):
        return f"v{major}.{minor + 1}.0"
    return f"v{major}.{minor}.{patch + 1}"


def read_release_version(root: Path) -> str:
    """Read the sole PEP 621 project version used by release preparation."""
    try:
        parsed = tomllib.loads((root / _RELEASE_VERSION_FILE).read_text())
    except (OSError, tomllib.TOMLDecodeError) as error:
        raise DotError(f"failed to read {_RELEASE_VERSION_FILE}: {error}") from error
    proj = parsed.get("project")
    value = proj.get("version") if isinstance(proj, dict) else None
    if not isinstance(value, str):
        raise DotError(f"{_RELEASE_VERSION_FILE} must define a static string [project] version")
    return value


def validate_release_status(status_output: str) -> None:
    """Reject validation changes outside the generated release files."""
    allowed, changed, records = {str(p) for p in _RELEASE_GENERATED_FILES}, set(), iter(status_output.split("\0"))
    for record in records:
        if record:
            changed.add(record[3:])
            if "R" in record[:2] or "C" in record[:2]:  # Rename/copy adds a separate trailing path record.
                changed.add(next(records, ""))
    if unexpected := sorted(changed - allowed):
        raise DotError(f"release validation changed unrelated paths: {', '.join(unexpected)}")


def _git(state: State, *args: str, cwd: Path | None = None) -> str:
    result = state.runner.run(["git", *args], cwd=cwd, timeout=_GIT_TIMEOUT_SECONDS, check=False)
    if result.returncode:
        if "would clobber existing tag" in result.stderr:
            clobber = "local tags differ from the remote; back them up, then run: git fetch --tags --force"
            raise DotError(f"git fetch failed (1): {clobber}")
        raise DotError(git_failure(args, result))
    return result.stdout.strip()


def _interactive(state: State, args: list[str], root: Path) -> int:
    return state.runner.interactive(args, cwd=root, stdin=state.stdin, stdout=state.stdout, stderr=state.stderr)


def _prepare(state: State, root: Path, tag: str) -> None:
    """Write the version and lock, then run the release-only gates."""
    state.runner.run(
        ["uv", "version", tag.removeprefix("v"), "--project", str(_RELEASE_VERSION_FILE.parent), "--no-sync"],
        cwd=root,
        timeout=_TOOL_TIMEOUT_SECONDS,
    )
    for task in _RELEASE_GATES:
        state.stdout.write(f"Running {task}...\n")
        state.stdout.flush()
        if _interactive(state, ["mise", "run", task], root) != 0:
            raise DotError(f"project {task} failed")
    status = ["git", "status", "--porcelain=v1", "-z", "--untracked-files=all"]
    validate_release_status(state.runner.run(status, cwd=root, timeout=_GIT_TIMEOUT_SECONDS).stdout)


def _confirm_release(state: State, bumped: str, *, yes: bool) -> bool:
    if yes:
        return True
    if not state.stdin.isatty():
        raise DotError("release requires confirmation; rerun in a terminal or pass --yes")
    state.stderr.write(f"Prepare and tag {bumped} for publication? [y/N]: ")
    state.stderr.flush()
    if state.stdin.readline().strip().lower() not in {"y", "yes"}:
        state.stdout.write("Release canceled.\n")
        return False
    return True


def _tag_and_push(state: State, root: Path, remote: str, branch: str, bumped: str) -> None:
    # _prepare already ran the superset gate (`all`, `test:starters`, `check:completions`).
    push = ["git", "push", "--no-verify", "--atomic", remote, f"HEAD:refs/heads/{branch}", f"refs/tags/{bumped}"]
    push_s = " ".join(push)
    try:
        _git(state, "tag", bumped, "-m", bumped, cwd=root)
    except DotError as error:
        tail = f"fix the cause, then run: git tag {bumped} -m {bumped} && {push_s} && mise run deploy"
        raise DotError(f"tagging failed after the local release commit ({error}); {tail}") from error
    if _interactive(state, push, root) != 0:
        hint = f"the release commit and tag {bumped} are local. Retry with: {push_s}, then: mise run deploy"
        raise DotError(f"push failed; {hint}")
    if _interactive(state, ["mise", "run", "deploy"], root) != 0:
        raise DotError(f"pushed {bumped}, but refreshing the installed CLI failed; retry: mise run deploy")


def run_release(state: State, *, yes: bool = False) -> str | None:
    """Prepare, validate, commit, tag, and atomically push one release."""
    remote, branch = "origin", "main"
    require_tools(state, [["git"], ["mise"], ["uv"]])
    if _git(state, "status", "--porcelain"):
        raise DotError("working directory has uncommitted or staged changes; commit or stash them first")
    root = Path(_git(state, "rev-parse", "--show-toplevel")).absolute()
    if (cur := _git(state, "branch", "--show-current", cwd=root)) != branch:
        raise DotError(f"release preparation requires branch {branch!r}, current branch is {cur!r}")
    _git(state, "fetch", "--prune", "--tags", remote, cwd=root)
    if _git(state, "rev-parse", "HEAD", cwd=root) != _git(state, "rev-parse", f"{remote}/{branch}", cwd=root):
        raise DotError(f"HEAD must equal {remote}/{branch}; push or integrate first")
    current = f"v{read_release_version(root)}"
    raw_log = _git(state, "log", "--no-merges", "--format=%s%x1f%b%x1e", f"{current}..HEAD", cwd=root)
    bumped = next_release_version(current, parse_commits(raw_log))
    if bumped is None:
        state.stdout.write(f"No new commits since {current}. Nothing to release.\n")
        return None
    if _git(state, "tag", "--list", bumped, cwd=root):
        raise DotError(f"tag {bumped} already exists locally; delete it with: git tag -d {bumped}")
    state.stdout.write(f"Current version: {current}\nNext version:    {bumped}\n")
    if not _confirm_release(state, bumped, yes=yes):
        return None
    try:
        _prepare(state, root, bumped)
        state.runner.run(["git", "add", *map(str, _RELEASE_GENERATED_FILES)], cwd=root, timeout=_GIT_TIMEOUT_SECONDS)
        if _interactive(state, ["git", "commit", "-m", f"chore(release): {bumped}"], root) != 0:
            raise DotError("release commit failed; see the hook output above")
    except BaseException:
        state.stderr.write(_KEEP_HINT)
        raise
    _tag_and_push(state, root, remote, branch, bumped)
    state.stdout.write(f"✓ Pushed {bumped}; CD gates and publishes it.\n{_CD_URL}\n")
    return bumped


def main() -> int:
    """CLI entry point for preparing, tagging, and pushing a dot release."""
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False, suggest_on_error=True)
    parser.add_argument("--yes", "-y", action="store_true")
    os.chdir(ROOT)
    with sigterm_as_keyboard_interrupt():
        try:
            run_release(State(), yes=parser.parse_args().yes)
        except KeyboardInterrupt:
            return 130
        except (DotError, OSError) as error:
            sys.stderr.write(f"release: {error}\n")
            return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
