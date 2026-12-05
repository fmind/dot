"""Workstation privacy scanner for emails, SSH comments, local identifiers, and .age integrity."""

from __future__ import annotations

import argparse
import os
import re
import signal
import stat
from pathlib import Path
from typing import IO, TYPE_CHECKING, Any

from fmind_dot.errors import DotError
from fmind_dot.privacy_tokens import (
    AGE_HEADERS_BYTES,
    EMAIL_PATTERN,
    PRIVACY_SKIP_PATHS,
    PRIVACY_SKIP_PREFIXES,
    compile_token_pattern,
    is_allowed_email_domain,
    scan_batch_payload,
    scan_blob_bytes,
    scan_path_label,
)
from fmind_dot.process import CommandResult, Runner, diagnostic_line, run_parallel
from fmind_dot.reporting import display_path, style, use_color, write_json, write_table

if TYPE_CHECKING:
    from fmind_dot.state import State

__all__ = [
    "PRIVACY_SCHEMA",
    "privacy_findings",
]

PRIVACY_SCHEMA = "dot.privacy/v1"
_GIT_TIMEOUT_SECONDS = 30.0
_PRIVACY_CONCURRENCY = 8
_MAX_TEXT_BLOB_BYTES = 32 * 1024 * 1024
_NOT_A_GIT_REPO = "not a git repository (or any"


def _run_git(runner: Runner, root: Path, *args: str, env_extra: dict[str, str] | None = None) -> CommandResult:
    env = {"LC_ALL": "C"} | (env_extra or {})
    return runner.run(["git", "-C", str(root), *args], env=env, timeout=_GIT_TIMEOUT_SECONDS, check=False)


def _git_error(action: str, detail: str) -> str:
    return f"git {action} failed ({detail}); fix repository state before publishing"


def _git_detail(res: CommandResult) -> str:
    return diagnostic_line(res.stderr) or f"exit {res.returncode}"


def _detect_git_worktree(runner: Runner, root: Path) -> tuple[bool, str | None]:
    """Return ``(in_worktree, error)``; fail closed if any ancestor ``.git`` exists or git fails."""
    try:
        res = _run_git(runner, root, "rev-parse", "--is-inside-work-tree")
    except (DotError, OSError) as error:
        return False, _git_error("rev-parse", error.__class__.__name__)
    if res.returncode == 0:
        return res.stdout.strip() == "true", None
    resolved = root.resolve()
    if (
        res.returncode == 128
        and _NOT_A_GIT_REPO in res.stderr.lower()
        and not any(os.path.lexists(parent / ".git") for parent in (resolved, *resolved.parents))
    ):
        return False, None
    return False, _git_error("rev-parse", _git_detail(res))


def _has_git_head(runner: Runner, root: Path) -> tuple[bool, str | None]:
    try:
        res = _run_git(runner, root, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
    except (DotError, OSError) as error:
        return False, _git_error("rev-parse HEAD", error.__class__.__name__)
    if res.returncode == 0:
        return True, None
    if res.returncode != 1 or res.stderr.strip():
        return False, _git_error("rev-parse HEAD", _git_detail(res))
    try:
        sym = _run_git(runner, root, "symbolic-ref", "--quiet", "HEAD")
        if sym.returncode != 0 or not (ref := sym.stdout.strip()):
            return False, _git_error("rev-parse HEAD", _git_detail(sym))
        show_ref = _run_git(runner, root, "show-ref", "--verify", "--quiet", ref)
        if show_ref.returncode != 1 or show_ref.stderr.strip():
            detail = (
                "corrupt ref" if show_ref.returncode == 0 and not show_ref.stderr.strip() else _git_detail(show_ref)
            )
            return False, _git_error("rev-parse HEAD", detail)
        ref_path = _run_git(runner, root, "rev-parse", "--git-path", ref)
        if ref_path.returncode != 0 or not (rel_ref := ref_path.stdout.strip()):
            return False, _git_error("rev-parse HEAD", _git_detail(ref_path))
    except (DotError, OSError) as error:
        return False, _git_error("rev-parse HEAD", error.__class__.__name__)
    candidate = Path(rel_ref)
    full_ref = candidate if candidate.is_absolute() else root / candidate
    return (False, _git_error("rev-parse HEAD", "corrupt ref")) if os.path.lexists(full_ref) else (False, None)


def _walk_non_git_files(root: Path) -> tuple[list[str], list[str]]:
    relatives: list[str] = []
    errors: list[str] = []

    def _on_error(error: OSError) -> None:
        errors.append(f"{error.filename or root}: unreadable directory ({error.__class__.__name__})")

    for current, dirs, files in os.walk(root, onerror=_on_error):
        dirs[:] = sorted(d for d in dirs if d != ".git")
        current_path = Path(current)
        for name in sorted(files):
            path = current_path / name
            relatives.append(path.relative_to(root).as_posix())
    return relatives, errors


def _check_identity_fields(
    prefix: str,
    identities: tuple[tuple[str, str, str], ...],
    token_pat: re.Pattern[str] | None,
) -> list[str]:
    findings: list[str] = []
    for role, email, name in identities:
        if email:
            local, sep, dom = email.partition("@")
            if not local or not sep or not dom or not is_allowed_email_domain(dom):
                findings.append(f"{prefix}: unapproved {role} email {email!r}; use fmind.dev, fmind.ai, or github.com")
            elif token_pat is not None and (hit := token_pat.search(email)) is not None:
                findings.append(f"{prefix}: {role} email contains local workstation identifier {hit.group(0)!r}")
        if name and token_pat is not None and (hit := token_pat.search(name)) is not None:
            findings.append(f"{prefix}: {role} name contains local workstation identifier {hit.group(0)!r}")
    return findings


_IDENTITY_CONFIG_KEYS = ("user.email", "user.name", "author.email", "author.name", "committer.email", "committer.name")
_IDENTITY_CONFIG_REGEX = r"^(user|author|committer)\.(name|email)$"


def _git_identity_config_values(
    runner: Runner, root: Path, *, home: Path | None = None
) -> tuple[dict[str, str], str | None]:
    env_extra = {"HOME": str(home)} if home is not None else None
    try:
        res = _run_git(runner, root, "config", "--null", "--get-regexp", _IDENTITY_CONFIG_REGEX, env_extra=env_extra)
    except (DotError, OSError) as error:
        return {}, _git_error("config --get-regexp", error.__class__.__name__)
    if res.returncode == 1 and not res.stderr.strip():
        return dict.fromkeys(_IDENTITY_CONFIG_KEYS, ""), None
    if res.returncode != 0:
        return {}, _git_error("config --get-regexp", _git_detail(res))
    values = dict.fromkeys(_IDENTITY_CONFIG_KEYS, "")
    for entry in res.stdout.split("\0"):
        if not entry:
            continue
        key, sep, val = entry.partition("\n")
        if sep and (low := key.lower()) in values:
            values[low] = val.strip()
    return values, None


def _scan_pending_git_identity(
    runner: Runner, root: Path, token_pat: re.Pattern[str] | None, *, home: Path | None = None
) -> list[str]:
    values, err = _git_identity_config_values(runner, root, home=home)
    if err is not None:
        return [err]
    env_email = os.environ.get("EMAIL", "")
    author_email = os.environ.get("GIT_AUTHOR_EMAIL") or values["author.email"] or values["user.email"] or env_email
    author_name = os.environ.get("GIT_AUTHOR_NAME") or values["author.name"] or values["user.name"]
    committer_email = (
        os.environ.get("GIT_COMMITTER_EMAIL") or values["committer.email"] or values["user.email"] or env_email
    )
    committer_name = os.environ.get("GIT_COMMITTER_NAME") or values["committer.name"] or values["user.name"]
    identities = (
        ("author", author_email, author_name),
        ("committer", committer_email, committer_name),
    )
    return _check_identity_fields("git staged identity", identities, token_pat)


def _scan_git_commits(runner: Runner, root: Path, token_pat: re.Pattern[str] | None) -> list[str]:
    has_head, head_err = _has_git_head(runner, root)
    if head_err is not None:
        return [head_err]
    if not has_head:
        return []
    try:
        log_res = _run_git(runner, root, "log", "-z", "HEAD", "--format=tformat:%h%x00%ae%x00%ce%x00%an%x00%cn%x00%B")
    except (DotError, OSError) as error:
        return [_git_error("log", error.__class__.__name__)]
    if log_res.returncode != 0:
        return [_git_error("log", _git_detail(log_res))]
    if not log_res.stdout:
        return []
    if not log_res.stdout.endswith("\0"):
        return [_git_error("log", "unexpected git log output")]
    fields = log_res.stdout[:-1].split("\0")
    if len(fields) % 6 != 0:
        return [_git_error("log", "unexpected git log output")]
    findings: list[str] = []
    for idx in range(0, len(fields), 6):
        sha, ae, ce, an, cn, body = fields[idx : idx + 6]
        pre = f"git commit {sha}"
        findings.extend(_check_identity_fields(pre, (("author", ae, an), ("committer", ce, cn)), token_pat))
        findings.extend(
            f"{pre}: commit message contains unapproved email {match.group(1)!r}; use fmind.dev, fmind.ai, or github.com"
            for match in EMAIL_PATTERN.finditer(body)
            if not is_allowed_email_domain(match.group(2))
        )
        if token_pat is not None and (hit := token_pat.search(body)) is not None:
            findings.append(f"{pre}: commit message contains local workstation identifier {hit.group(0)!r}")
    return findings


def _list_target_files(runner: Runner, root: Path) -> tuple[bool, list[str], list[str]]:
    has_git, git_err = _detect_git_worktree(runner, root)
    if git_err is not None:
        return False, [], [git_err]
    if not has_git:
        return False, *_walk_non_git_files(root)
    try:
        listed = _run_git(runner, root, "ls-files", "-coz", "--exclude-standard")
    except (DotError, OSError) as error:
        return True, [], [_git_error("ls-files", error.__class__.__name__)]
    if listed.returncode != 0:
        return True, [], [_git_error("ls-files", _git_detail(listed))]
    return True, [item for item in listed.stdout.split("\0") if item], []


def _scan_batch_stream(
    stream: IO[bytes], ordered_shas: list[tuple[str, list[str]]], token_pat: re.Pattern[str] | None
) -> list[str]:
    findings: list[str] = []
    for _, rels in ordered_shas:
        header_line = stream.readline()
        if not header_line.endswith(b"\n"):
            return [*findings, f"{rels[0]}: unreadable staged blob (truncated git cat-file stream)"]
        header = header_line[:-1].decode("utf-8", errors="replace")
        if header.endswith(" missing"):
            findings.extend(f"{rel}: unreadable staged blob (missing)" for rel in rels)
            continue
        parts = header.split()
        if len(parts) != 3 or parts[1] != "blob" or not (parts[2].isascii() and parts[2].isdigit()):
            return [*findings, f"{rels[0]}: unreadable staged blob (unexpected git cat-file header)"]
        blob_findings, ok = scan_batch_payload(
            stream, int(parts[2]), rels, token_pat, max_blob_bytes=_MAX_TEXT_BLOB_BYTES
        )
        findings.extend(blob_findings)
        if not ok:
            return findings
    if stream.read(1):
        return [
            *findings,
            f"{ordered_shas[-1][1][0]}: unreadable staged blob (unexpected trailing git cat-file output)",
        ]
    return findings


def _scan_staged_blobs(
    runner: Runner, root: Path, blobs: list[tuple[str, str]], token_pat: re.Pattern[str] | None
) -> list[str]:
    if not blobs:
        return []
    grouped: dict[str, list[str]] = {}
    for rel, sha in sorted(blobs):
        grouped.setdefault(sha, []).append(rel)
    ordered_shas = list(grouped.items())
    stdin = "".join(f"{sha}\n" for sha, _ in ordered_shas).encode("ascii")
    try:
        findings, stderr_bytes, returncode = runner.stream_bytes(
            ["git", "-C", str(root), "cat-file", "--batch"],
            lambda stream: _scan_batch_stream(stream, ordered_shas, token_pat),
            input_bytes=stdin,
            env={"LC_ALL": "C"},
            timeout=_GIT_TIMEOUT_SECONDS,
        )
    except (DotError, OSError) as error:
        return [_git_error("cat-file --batch", error.__class__.__name__)]
    if returncode != 0 and not (returncode in (-signal.SIGPIPE, 141) and findings):
        detail = diagnostic_line(stderr_bytes.decode("utf-8", errors="replace")) or f"exit {returncode}"
        return [*findings, _git_error("cat-file --batch", detail)]
    return findings


def _collect_staged_entry(
    rel: str,
    new_mode: str,
    new_sha: str,
    token_pat: re.Pattern[str] | None,
    findings: list[str],
    blobs: list[tuple[str, str]],
) -> None:
    if rel in PRIVACY_SKIP_PATHS or rel.startswith(PRIVACY_SKIP_PREFIXES):
        return
    findings.extend(scan_path_label(rel, rel, token_pat, kind="path"))
    if new_mode == "120000":
        if rel.endswith(".age"):
            findings.append(f"{rel}: encrypted .age source must not be a symlink")
        else:
            blobs.append((rel, new_sha))
    elif new_mode in {"100644", "100755"}:
        blobs.append((rel, new_sha))
    elif rel.endswith(".age"):
        findings.append(f"{rel}: encrypted .age source must be a regular file")


def _scan_staged_files(runner: Runner, root: Path, token_pat: re.Pattern[str] | None) -> list[str]:
    try:
        diff = _run_git(
            runner,
            root,
            "diff",
            "--cached",
            "--raw",
            "--no-abbrev",
            "--no-renames",
            "--relative",
            "--diff-filter=AMT",
            "-z",
            "--",
            ".",
        )
    except (DotError, OSError) as error:
        return [_git_error("diff --cached", error.__class__.__name__)]
    if diff.returncode != 0:
        return [_git_error("diff --cached", _git_detail(diff))]
    if not diff.stdout:
        return []
    tokens = diff.stdout.split("\0")
    if not diff.stdout.endswith("\0") or len(tokens) % 2 != 1:
        return [_git_error("diff --cached", "unexpected raw diff output")]
    findings: list[str] = []
    blobs: list[tuple[str, str]] = []
    for idx in range(0, len(tokens) - 1, 2):
        meta, rel = tokens[idx], tokens[idx + 1]
        fields = meta[1:].split() if meta.startswith(":") else []
        if not rel or len(fields) != 5 or fields[4] not in {"A", "M", "T"}:
            return [_git_error("diff --cached", "unexpected raw diff output")]
        _collect_staged_entry(rel, fields[1], fields[3], token_pat, findings, blobs)
    findings.extend(_scan_staged_blobs(runner, root, blobs, token_pat))
    return findings


def _scan_age_file(path: Path, rel: str) -> list[str]:
    try:
        info = path.lstat()
    except FileNotFoundError:
        return []
    except OSError as error:
        return [f"{rel}: unreadable .age source ({error.__class__.__name__})"]
    if stat.S_ISLNK(info.st_mode):
        return [f"{rel}: encrypted .age source must not be a symlink"]
    if not stat.S_ISREG(info.st_mode):
        return [f"{rel}: encrypted .age source must be a regular file"]
    try:
        with path.open("rb") as stream:
            header = stream.read(64)
    except OSError as error:
        return [f"{rel}: unreadable .age source ({error.__class__.__name__})"]
    return [] if header.startswith(AGE_HEADERS_BYTES) else [f"{rel}: .age source is not age-encrypted ciphertext"]


def _scan_regular_file(path: Path, rel: str, token_pat: re.Pattern[str] | None) -> list[str]:
    try:
        info = path.lstat()
    except FileNotFoundError:
        return []
    except OSError as error:
        return [f"{rel}: unreadable file ({error.__class__.__name__})"]
    if stat.S_ISLNK(info.st_mode):
        try:
            target = str(path.readlink())
        except OSError as error:
            return [f"{rel}: unreadable symlink ({error.__class__.__name__})"]
        return scan_path_label(rel, target, token_pat, kind="symlink target")
    if not stat.S_ISREG(info.st_mode):
        return []
    try:
        with path.open("rb") as stream:
            head = stream.read(8192)
            if b"\x00" in head:
                return []
            rest = stream.read(_MAX_TEXT_BLOB_BYTES - len(head) + 1)
            if len(head) + len(rest) > _MAX_TEXT_BLOB_BYTES:
                return [f"{rel}: file exceeds size limit"]
            raw = head + rest
    except OSError as error:
        return [f"{rel}: unreadable file ({error.__class__.__name__})"]
    return scan_blob_bytes(rel, raw, token_pat)


def _scan_root(
    root: Path,
    *,
    token_pat: re.Pattern[str] | None,
    token_errors: list[str],
    runner: Runner,
    staged: bool = False,
    home: Path | None = None,
) -> list[str]:
    findings = list(token_errors)
    if staged:
        has_git, git_err = _detect_git_worktree(runner, root)
        if git_err is not None:
            return sorted({*findings, git_err})
        if not has_git:
            return sorted({*findings, f"{display_path(str(root))}: --staged requires a Git repository"})
        findings.extend(_scan_staged_files(runner, root, token_pat))
        findings.extend(_scan_pending_git_identity(runner, root, token_pat, home=home))
        findings.extend(_scan_git_commits(runner, root, token_pat))
        return sorted(set(findings))
    has_git, relatives, list_errors = _list_target_files(runner, root)
    findings.extend(list_errors)
    for rel in sorted(relatives):
        if rel in PRIVACY_SKIP_PATHS or rel.startswith(PRIVACY_SKIP_PREFIXES):
            continue
        findings.extend(scan_path_label(rel, rel, token_pat, kind="path"))
        path = root / rel
        findings.extend(_scan_age_file(path, rel) if rel.endswith(".age") else _scan_regular_file(path, rel, token_pat))
    if has_git:
        findings.extend(_scan_git_commits(runner, root, token_pat))
    return sorted(set(findings))


def privacy_findings(
    root: Path,
    home: Path | None = None,
    *,
    include_hostname: bool | None = None,
    config_path: Path | None = None,
    runner: Runner | None = None,
    staged: bool = False,
) -> list[str]:
    """Scan non-encrypted repo files and local Git commits for emails, SSH comments, and local tokens."""
    resolved_home = (Path.home() if home is None else home).resolve()
    use_hostname = include_hostname if include_hostname is not None else (home is None)
    token_pat, token_errors = compile_token_pattern(
        resolved_home, include_hostname=use_hostname, config_path=config_path
    )
    return _scan_root(
        root,
        token_pat=token_pat,
        token_errors=token_errors,
        runner=runner or Runner(),
        staged=staged,
        home=resolved_home if home is not None else None,
    )


def _scan_target(
    raw: Path,
    *,
    token_pat: re.Pattern[str] | None,
    token_errors: list[str],
    runner: Runner,
    staged: bool = False,
) -> dict[str, Any]:
    try:
        resolved = raw.expanduser().resolve()
    except (OSError, RuntimeError) as error:
        label = str(raw)
        return {"path": label, "passed": False, "findings": [f"{label}: invalid path ({error.__class__.__name__})"]}
    label = str(resolved)
    if not resolved.is_dir():
        return {"path": label, "passed": False, "findings": [f"{display_path(label)}: directory not found"]}
    findings = _scan_root(resolved, token_pat=token_pat, token_errors=token_errors, runner=runner, staged=staged)
    return {"path": label, "passed": not findings, "findings": findings}


def _privacy(state: State, args: argparse.Namespace) -> None:
    targets: list[Path] = args.paths or [Path()]
    raw_cfg = state.config_argument
    config_path = Path(raw_cfg) if raw_cfg is not None and os.fspath(raw_cfg) != "" else None
    token_pat, token_errors = compile_token_pattern(
        Path.home().resolve(), include_hostname=True, config_path=config_path
    )
    results = run_parallel(
        state.runner,
        lambda target: _scan_target(
            target, token_pat=token_pat, token_errors=token_errors, runner=state.runner, staged=args.staged
        ),
        targets,
        _PRIVACY_CONCURRENCY,
    )
    passed = all(entry["passed"] for entry in results)
    shown = [entry for entry in results if not entry["passed"]] if args.quiet else results
    if args.as_json:
        write_json(state.stdout, {"schema": PRIVACY_SCHEMA, "passed": passed, "targets": shown})
    elif shown:
        rows = [(display_path(e["path"]), "PASS" if e["passed"] else "FAIL", str(len(e["findings"]))) for e in shown]

        def _tone(_r: int, c: int, cell: str) -> str:
            if c == 0:
                return "bold"
            if c == 1:
                return "pass" if cell == "PASS" else "fail"
            return "dim" if cell == "0" else "fail"

        write_table(
            state.stdout, ("TARGET", "STATUS", "FINDINGS"), rows, right=(2,), cell_style=_tone, no_color=state.no_color
        )
        color = use_color(state.stdout, no_color=state.no_color)
        for entry in (e for e in shown if not e["passed"]):
            state.stdout.write(f"\n{style(display_path(entry['path']), 'fail', enabled=color)}\n")
            state.stdout.writelines(f"  {finding}\n" for finding in entry["findings"])
    if not passed:
        raise SystemExit(1)
