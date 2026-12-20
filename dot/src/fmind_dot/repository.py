"""Bounded multi-repository synchronization and status."""

import argparse
import stat
from collections.abc import Sequence
from contextlib import nullcontext
from dataclasses import asdict, dataclass
from pathlib import Path
from time import monotonic

from fmind_dot.config import expand_path
from fmind_dot.errors import DotError, NotGitWorkTreeError
from fmind_dot.process import CommandResult, diagnostic_line, run_parallel
from fmind_dot.reporting import status_line, write_json, write_table
from fmind_dot.state import State, require_tools

_STATUS_BRANCH = ("--no-optional-locks", "status", "--porcelain=v2", "--branch")
_PULL_TIMEOUT_SECONDS = 120.0
_STATUS_TIMEOUT_SECONDS = 30.0
_PULL_CONCURRENCY = 16
_GIT_ENV = {"GIT_TERMINAL_PROMPT": "0", "GIT_ASKPASS": "", "SSH_ASKPASS_REQUIRE": "never"}
_OPS = (
    ("rebase-merge", "rebase"),
    ("rebase-apply", "rebase"),
    ("MERGE_HEAD", "merge"),
    ("CHERRY_PICK_HEAD", "cherry-pick"),
    ("REVERT_HEAD", "revert"),
)


@dataclass(frozen=True)
class RepoResult:
    """Outcome of fast-forward pulling one Git repository."""

    path: Path
    branch: str = ""
    commits: int = 0
    ahead: int = 0
    dirty: bool = False
    no_upstream: bool = False
    error: str = ""
    skipped: str = ""


@dataclass(frozen=True)
class RepositoryStatus:
    """Snapshot of branch, upstream, cleanliness, and in-progress operations for one repository."""

    name: str
    parent: str
    branch: str = ""
    dirty: bool = False
    error: str = ""
    path: str = ""
    upstream: str = ""
    ahead: int = 0
    behind: int = 0
    operation: str = ""

    @property
    def needs_attention(self) -> bool:
        """Return True when the repository has errors, local changes, or upstream drift."""
        return bool(self.error or self.dirty or not self.upstream or self.ahead or self.behind or self.operation)


def git_failure(arguments: Sequence[str], result: CommandResult) -> str:
    """Describe a failed git command using its sanitized first error line."""
    subcommand = next((a for a in arguments if not a.startswith("-")), "command")
    first = next(
        (ln.strip() for ln in result.stderr.splitlines() if ln.strip().startswith(("error:", "fatal:", "!"))), ""
    )
    cause = diagnostic_line(first or result.stderr or result.stdout)
    return f"git {subcommand} failed ({result.returncode})" + (f": {cause}" if cause else "")


def _git(state: State, path: Path, arguments: Sequence[str], deadline: float) -> str:
    if (remaining := deadline - monotonic()) <= 0:
        raise DotError("repository operation timed out")
    result = state.runner.run(["git", *arguments], cwd=path, env=_GIT_ENV, timeout=remaining, check=False)
    if result.returncode:
        raise DotError(git_failure(arguments, result))
    return result.stdout


def _fetch(state: State, path: Path, deadline: float) -> None:
    try:
        _git(state, path, ["fetch", "--prune"], deadline)
    except DotError as error:
        raise DotError(f"failed to fetch repository: {error}") from error


def git_root(state: State, cwd: Path | None = None) -> Path:
    """Resolve the top-level Git work tree root for `cwd`, raising if outside a repository."""
    require_tools(state, [["git"]])
    location = str(cwd) if cwd is not None else "current directory"
    try:
        result = state.runner.run(["git", "rev-parse", "--show-toplevel"], cwd=cwd, timeout=30, check=False)
    except (DotError, OSError) as error:
        raise DotError(f"failed to inspect {location} with git: {getattr(error, 'strerror', None) or error}") from error
    if result.returncode:
        raise NotGitWorkTreeError(f"{location} is not inside a git work tree")
    if not (output := result.stdout.strip()):
        raise DotError("git returned an empty repository root")
    return Path(output)


def _repo_sort_key(path: Path) -> tuple[str, str, str]:
    return (path.parent.name.casefold(), path.name.casefold(), str(path))


def find_git_repositories(state: State, paths: Sequence[Path] = ()) -> list[Path]:
    """Resolve explicit repositories or direct children of configured workspaces."""
    if paths:
        resolved = run_parallel(
            state.runner,
            lambda p: git_root(state, expand_path(p)).resolve(),
            list(paths),
            _PULL_CONCURRENCY,
        )
        return sorted(set(resolved), key=_repo_sort_key)
    repositories: set[Path] = set()
    for configured in state.config.pull.directories:
        root = expand_path(configured).resolve()
        if (root / ".git").exists():
            repositories.add(root)
            continue
        try:
            entries = sorted(root.iterdir(), key=lambda p: p.name)
        except FileNotFoundError:
            continue
        except OSError as error:
            raise DotError(f"failed to inspect repository workspace {root}: {error}") from error
        for path in entries:
            try:
                if stat.S_ISDIR(path.lstat().st_mode):
                    (path / ".git").stat()
                    repositories.add(path)
            except FileNotFoundError:
                continue
            except OSError as error:
                raise DotError(f"failed to inspect repository {path}: {error}") from error
    return sorted(repositories, key=_repo_sort_key)


def _branch_status(state: State, path: Path, deadline: float) -> tuple[str, bool, str, int | None, int | None]:
    branch = upstream = oid = ""
    counts: list[str] | None = None
    dirty = False
    for line in _git(state, path, _STATUS_BRANCH, deadline).splitlines():
        if not line.startswith("# "):
            dirty = dirty or bool(line.strip())
            continue
        key, _, value = line[2:].partition(" ")
        if key == "branch.oid":
            oid = value.strip()
        elif key == "branch.head":
            branch = value.strip()
        elif key == "branch.upstream":
            upstream = value.strip()
        elif key == "branch.ab":
            counts = value.split()
    if not branch:
        raise DotError("failed to parse branch status")
    if branch == "(detached)":
        branch = (
            oid[:7]
            if oid and oid != "(initial)"
            else _git(state, path, ["rev-parse", "--short", "HEAD"], deadline).strip()
        )
    if counts is None:
        return branch, dirty, upstream, None, None
    if len(counts) != 2 or not counts[0].startswith("+") or not counts[1].startswith("-"):
        raise DotError("failed to parse upstream counts")
    try:
        return branch, dirty, upstream, int(counts[0][1:]), int(counts[1][1:])
    except ValueError as error:
        raise DotError("failed to parse upstream count") from error


def _pull_repository(state: State, path: Path) -> RepoResult:
    branch, dirty = "", False
    try:
        branch, dirty, upstream, *_ = _branch_status(state, path, monotonic() + _STATUS_TIMEOUT_SECONDS)
        if dirty:
            return RepoResult(path=path, branch=branch, dirty=True, skipped="dirty worktree")
        if not upstream:
            return RepoResult(path=path, branch=branch, no_upstream=True)
        _fetch(state, path, monotonic() + _PULL_TIMEOUT_SECONDS)
        local_deadline = monotonic() + _STATUS_TIMEOUT_SECONDS
        branch, dirty, upstream, ahead, behind = _branch_status(state, path, local_deadline)
        if dirty:
            return RepoResult(path=path, branch=branch, dirty=True, skipped="dirty worktree")
        if not upstream or ahead is None or behind is None:
            return RepoResult(path=path, branch=branch, no_upstream=True)
        if ahead and behind:
            return RepoResult(
                path=path,
                branch=branch,
                ahead=ahead,
                error=f"diverged from upstream ({ahead} ahead, {behind} behind); merge or rebase it yourself",
            )
        if behind:
            _git(state, path, ["merge", "--ff-only", "@{u}"], local_deadline)
        return RepoResult(path=path, branch=branch, commits=behind, ahead=ahead, dirty=dirty)
    except (DotError, OSError) as error:
        return RepoResult(path=path, branch=branch, dirty=dirty, error=str(error))


def _render_pull_table(state: State, results: Sequence[RepoResult]) -> int:
    rows: list[tuple[str, str, str, str, str, str]] = []
    failures = 0
    for item in results:
        repo = f"{item.path.parent.name}/{item.path.name}"
        if item.error:
            failures += 1
            status, detail = "error", item.error
        elif item.skipped or item.no_upstream:
            status, detail = "skipped", item.skipped or "no upstream"
        else:
            status, detail = "ok", ""
        rows.append((repo, item.branch or "-", status, str(item.commits), str(item.ahead), detail))

    def _pull_tone(row_idx: int, col_idx: int, cell: str) -> str:
        tones = {
            0: "bold",
            1: "dim" if cell == "-" else "accent",
            2: {"ok": "pass", "skipped": "warn", "error": "fail"}.get(cell, ""),
            3: "dim" if cell == "0" else "pass",
            4: "dim" if cell == "0" else "accent",
        }
        return tones.get(col_idx, "fail" if rows[row_idx][2] == "error" else "dim")

    has_detail = any(row[5] for row in rows)
    headers = (
        ("REPO", "BRANCH", "RESULT", "PULLED", "AHEAD", "DETAIL")
        if has_detail
        else ("REPO", "BRANCH", "RESULT", "PULLED", "AHEAD")
    )
    table_rows = rows if has_detail else [row[:5] for row in rows]
    write_table(
        state.stdout, headers, table_rows, right=(3, 4), cell_style=_pull_tone, no_color=state.no_color, clip=True
    )
    return failures


def run_pull(state: State, *, paths: Sequence[Path] = (), as_json: bool = False) -> list[RepoResult]:
    """Fetch and fast-forward configured repositories concurrently."""
    require_tools(state, [["git"]])
    repos = find_git_repositories(state, paths)
    progress = (
        status_line(state.stderr, f"Pulling {len(repos)} repositories...", no_color=state.no_color)
        if not as_json and repos
        else nullcontext()
    )
    with progress:
        results = run_parallel(state.runner, lambda p: _pull_repository(state, p), repos, _PULL_CONCURRENCY)
    if as_json:
        payload = [asdict(r) | {"path": str(r.path)} for r in results]
        write_json(
            state.stdout,
            {"schema": "dot.pull/v1", "complete": not any(r.error for r in results), "repositories": payload},
        )
        if any(item.error for item in results):
            raise DotError("pull completed with repository errors")
        return results
    if not results:
        state.stdout.write("No git repositories found in configured pull directories.\n")
        return []
    if failures := _render_pull_table(state, results):
        raise DotError(f"failed to pull {failures} repositories")
    return results


def _resolve_git_dir(state: State, path: Path, deadline: float) -> Path:
    dot_git = path / ".git"
    try:
        if dot_git.is_dir():
            return dot_git
        if dot_git.is_file():
            first = dot_git.read_text(encoding="utf-8").splitlines()[0].strip()
            if first.startswith("gitdir:") and (raw := first.removeprefix("gitdir:").strip()):
                candidate = Path(raw)
                return candidate if candidate.is_absolute() else (path / candidate).resolve()
    except OSError, UnicodeError, IndexError:
        pass
    if not (git_dir := _git(state, path, ["rev-parse", "--absolute-git-dir"], deadline).strip()):
        raise DotError("Git returned an empty metadata directory")
    return Path(git_dir)


def _repository_status(state: State, path: Path, *, fetch: bool = False) -> RepositoryStatus:
    try:
        if fetch:
            _fetch(state, path, monotonic() + _PULL_TIMEOUT_SECONDS)
        local_deadline = monotonic() + _STATUS_TIMEOUT_SECONDS
        branch, dirty, upstream, ahead, behind = _branch_status(state, path, local_deadline)
        git_dir = _resolve_git_dir(state, path, local_deadline)
        operation = next((label for marker, label in _OPS if (git_dir / marker).exists()), "")
        return RepositoryStatus(
            path.name,
            path.parent.name,
            branch,
            dirty,
            path=str(path),
            upstream=upstream,
            ahead=0 if ahead is None else ahead,
            behind=0 if behind is None else behind,
            operation=operation or ("upstream gone" if upstream and (ahead is None or behind is None) else ""),
        )
    except (DotError, OSError) as error:
        return RepositoryStatus(path.name, path.parent.name, error=str(error), path=str(path))


def gather_status(state: State, paths: Sequence[Path] = (), *, fetch: bool = False) -> list[RepositoryStatus]:
    """Inspect status across configured or explicit repositories in parallel."""
    require_tools(state, [["git"]])
    return run_parallel(
        state.runner,
        lambda p: _repository_status(state, p, fetch=fetch),
        find_git_repositories(state, paths),
        _PULL_CONCURRENCY,
    )


def _render_status_table(state: State, visible: Sequence[RepositoryStatus]) -> None:
    rows: list[tuple[str, str, str, str, str, str]] = []
    for item in visible:
        repo = f"{item.parent}/{item.name}"
        state_lbl = "error" if item.error else "dirty" if item.dirty else "clean"
        ahead = "-" if item.error or not item.upstream or item.operation == "upstream gone" else str(item.ahead)
        behind = "-" if item.error or not item.upstream or item.operation == "upstream gone" else str(item.behind)
        notes = (
            [item.error] if item.error else [n for n in ("" if item.upstream else "no upstream", item.operation) if n]
        )
        rows.append((repo, item.branch or "-", state_lbl, ahead, behind, "; ".join(notes)))

    def _status_tone(row_idx: int, col_idx: int, cell: str) -> str:
        tones = {
            0: "bold",
            1: "dim" if cell == "-" else "accent",
            2: {"clean": "pass", "dirty": "warn", "error": "fail"}.get(cell, ""),
            3: "dim" if cell in {"0", "-"} else "accent",
            4: "dim" if cell in {"0", "-"} else "warn",
        }
        return tones.get(col_idx, "fail" if rows[row_idx][2] == "error" else "warn")

    has_notes = any(row[5] for row in rows)
    headers = (
        ("REPO", "BRANCH", "STATE", "AHEAD", "BEHIND", "NOTES")
        if has_notes
        else ("REPO", "BRANCH", "STATE", "AHEAD", "BEHIND")
    )
    table_rows = rows if has_notes else [row[:5] for row in rows]
    write_table(
        state.stdout, headers, table_rows, right=(3, 4), cell_style=_status_tone, no_color=state.no_color, clip=True
    )


def run_status(
    state: State,
    *,
    as_json: bool = False,
    paths: Sequence[Path] = (),
    needs_attention: bool = False,
    fetch: bool = False,
) -> list[RepositoryStatus]:
    """Gather and render repository status as a table or JSON document."""
    progress = (
        status_line(state.stderr, "Fetching repositories...", no_color=state.no_color)
        if fetch and not as_json
        else nullcontext()
    )
    with progress:
        status = gather_status(state, paths, fetch=fetch)
    failed = any(item.error for item in status)
    visible = [item for item in status if not needs_attention or item.needs_attention]
    if as_json:
        repos = [
            {k: v for k, v in asdict(i).items() if k != "error" or v} | {"needs_attention": i.needs_attention}
            for i in visible
        ]
        attn, state_name = any(i.needs_attention for i in status), "fetched" if fetch else "cached"
        write_json(
            state.stdout,
            {
                "schema": "dot.status/v1",
                "repositories": repos,
                "complete": not failed,
                "needs_attention": attn,
                "remote_state": state_name,
            },
        )
    elif not status:
        state.stdout.write("No repositories found in configured pull directories.\n")
    elif needs_attention and not visible:
        state.stdout.write(f"All {len(status)} repositories are clean and in sync.\n")
    else:
        _render_status_table(state, visible)
    if failed:
        raise DotError("repository inspection is incomplete")
    return status


def _pull(state: State, args: argparse.Namespace) -> None:
    run_pull(state, paths=args.paths, as_json=args.as_json)


def _status(state: State, args: argparse.Namespace) -> None:
    run_status(
        state,
        as_json=args.as_json,
        paths=args.paths,
        needs_attention=args.needs_attention,
        fetch=args.fetch,
    )
