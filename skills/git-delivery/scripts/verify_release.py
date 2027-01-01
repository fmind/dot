#!/usr/bin/env -S uv run --quiet --no-project --script
# /// script
# requires-python = ">=3.15"
# dependencies = []
# ///
"""Verify a published GitHub release, checksums, attestations, package taps, and Go proxy."""

import argparse
import base64
import concurrent.futures
import contextlib
import hashlib
import json
import os
import re
import subprocess
import sys
import tempfile
import time
from collections.abc import Mapping, Sequence
from dataclasses import asdict, dataclass
from pathlib import Path
from typing import Any

TAG_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9._+-]*$")
REPO_RE = re.compile(r"^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$")
TOOL_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9._-]*$")
WORKFLOW_RE = re.compile(r"^[A-Za-z0-9._-]+\.(?:yml|yaml)$")
SHA256_RE = re.compile(r"^[0-9a-f]{64}$")
SHA1_RE = re.compile(r"^[0-9a-f]{40}$")
REMOTE_RE = re.compile(r"(?:github\.com[:/])([A-Za-z0-9._-]+/[A-Za-z0-9._-]+?)(?:\.git)?$")
GO_MODULE_RE = re.compile(r"^\s*module\s+(\S+)\s*$")
CASK_VERSION_RE = re.compile(r'^\s*version\s+"([^"]+)"\s*$', re.MULTILINE)
CASK_SHA_RE = re.compile(r'^\s*sha256\s+"([0-9a-f]{64})"\s*$', re.MULTILINE)
CASK_URL_RE = re.compile(r'^\s*url\s+"([^"]+)"\s*$', re.MULTILINE)
DISPATCH_LINE_RE = re.compile(r"/actions/workflows/\$\{?WORKFLOW\}?/dispatches")
ENV_KV_RE = re.compile(r"^\s*(REPO|WORKFLOW|TOOL)\s*:\s*['\"]?([^'\"\s#]+)['\"]?\s*(?:#.*)?$")
MAX_WAIT_SECONDS = 600
POLL_INTERVAL_SECONDS = 5
MAX_ATTEST_WORKERS = 4


class VerifyError(ValueError):
    """Structured release verification failure."""


class UsageError(ValueError):
    """CLI argument or input validation error."""


@dataclass(frozen=True)
class TapTarget:
    """Downstream package tap or bucket target."""

    repo: str
    tool: str
    workflow: str = "update.yml"


@dataclass(frozen=True)
class VerifyOptions:
    """Validated verification options."""

    tag: str
    repo: str
    repo_dir: Path
    commit: str | None
    signer_workflow: str
    taps: tuple[TapTarget, ...]
    explicit_taps: bool
    go_module: str | None
    explicit_go_module: bool
    wait_seconds: int
    require_immutable: bool
    skip_assets: bool
    skip_attestations: bool
    skip_taps: bool
    skip_go_proxy: bool
    as_json: bool


@dataclass(frozen=True)
class CheckOutcome:
    """Result of one verification check."""

    name: str
    status: str
    detail: str
    data: dict[str, Any]


def _run_cmd(
    args: Sequence[str],
    *,
    cwd: Path | None = None,
    env: Mapping[str, str] | None = None,
    check: bool = True,
) -> subprocess.CompletedProcess[str]:
    merged_env = dict(os.environ)
    if env:
        merged_env.update(env)
    try:
        proc = subprocess.run(
            list(args),
            cwd=cwd,
            env=merged_env,
            capture_output=True,
            text=True,
            check=False,
        )
    except OSError as err:
        msg = f"failed to execute {args[0]}: {err}"
        raise VerifyError(msg) from err
    if check and proc.returncode != 0:
        detail = proc.stderr.strip() or proc.stdout.strip() or f"exit status {proc.returncode}"
        msg = f"{' '.join(args)}: {detail}"
        raise VerifyError(msg)
    return proc


def _gh_api_json(endpoint: str) -> Any:
    proc = _run_cmd(["gh", "api", endpoint])
    try:
        return json.loads(proc.stdout)
    except json.JSONDecodeError as err:
        msg = f"gh api {endpoint}: invalid JSON: {err}"
        raise VerifyError(msg) from err


def _gh_api_json_optional(endpoint: str) -> Any | None:
    proc = _run_cmd(["gh", "api", endpoint], check=False)
    if proc.returncode != 0:
        return None
    try:
        return json.loads(proc.stdout)
    except json.JSONDecodeError as err:
        msg = f"gh api {endpoint}: invalid JSON: {err}"
        raise VerifyError(msg) from err


def _parse_tap_spec(spec: str) -> TapTarget:
    parts = spec.split(":")
    if len(parts) not in {2, 3}:
        msg = f"invalid --tap {spec!r}; expected OWNER/REPO:TOOL[:WORKFLOW]"
        raise UsageError(msg)
    repo, tool = parts[0], parts[1]
    workflow = parts[2] if len(parts) == 3 else "update.yml"
    if not REPO_RE.fullmatch(repo):
        msg = f"invalid tap repository {repo!r}"
        raise UsageError(msg)
    if not TOOL_RE.fullmatch(tool):
        msg = f"invalid tap tool {tool!r}"
        raise UsageError(msg)
    if not WORKFLOW_RE.fullmatch(workflow):
        msg = f"invalid tap workflow {workflow!r}"
        raise UsageError(msg)
    return TapTarget(repo=repo, tool=tool, workflow=workflow)


def _detect_repo_from_git(repo_dir: Path) -> str | None:
    proc = _run_cmd(["git", "remote", "get-url", "origin"], cwd=repo_dir, check=False)
    if proc.returncode != 0:
        return None
    match = REMOTE_RE.search(proc.stdout.strip())
    if not match:
        return None
    slug = str(match.group(1))
    return slug if REPO_RE.fullmatch(slug) else None


def _detect_go_module(repo_dir: Path) -> str | None:
    gomod = repo_dir / "go.mod"
    if gomod.is_symlink() or not gomod.is_file():
        return None
    for line in gomod.read_text(encoding="utf-8").splitlines():
        if match := GO_MODULE_RE.match(line):
            return str(match.group(1))
    return None


def _flush_tap_step(
    env_vars: dict[str, str],
    seen: set[TapTarget],
    taps: list[TapTarget],
    *,
    has_dispatch: bool,
) -> None:
    if not has_dispatch:
        return
    repo = env_vars.get("REPO", "")
    tool = env_vars.get("TOOL", "")
    workflow = env_vars.get("WORKFLOW", "update.yml")
    if not (REPO_RE.fullmatch(repo) and TOOL_RE.fullmatch(tool) and WORKFLOW_RE.fullmatch(workflow)):
        return
    target = TapTarget(repo=repo, tool=tool, workflow=workflow)
    if target not in seen:
        seen.add(target)
        taps.append(target)


def _discover_taps_from_cd(repo_dir: Path) -> tuple[TapTarget, ...]:
    cd_path = repo_dir / ".github" / "workflows" / "cd.yml"
    if cd_path.is_symlink() or not cd_path.is_file():
        return ()
    taps: list[TapTarget] = []
    seen: set[TapTarget] = set()
    env_vars: dict[str, str] = {}
    has_dispatch = False
    for line in cd_path.read_text(encoding="utf-8").splitlines():
        stripped = line.lstrip()
        if stripped.startswith("- name:"):
            _flush_tap_step(env_vars, seen, taps, has_dispatch=has_dispatch)
            env_vars = {}
            has_dispatch = False
            continue
        if match := ENV_KV_RE.match(line):
            env_vars[match.group(1)] = match.group(2)
        if DISPATCH_LINE_RE.search(line):
            has_dispatch = True
    _flush_tap_step(env_vars, seen, taps, has_dispatch=has_dispatch)
    return tuple(taps)


def _resolve_tag_sha(repo: str, tag: str) -> str:
    ref_obj = _gh_api_json(f"repos/{repo}/git/ref/tags/{tag}")
    if not isinstance(ref_obj, Mapping):
        msg = f"unexpected tag ref payload for {tag}"
        raise VerifyError(msg)
    obj = ref_obj.get("object")
    if not isinstance(obj, Mapping):
        msg = f"missing object in tag ref {tag}"
        raise VerifyError(msg)
    obj_type = obj.get("type")
    obj_sha = obj.get("sha")
    if not isinstance(obj_sha, str) or not SHA1_RE.fullmatch(obj_sha):
        msg = f"invalid tag object SHA for {tag}"
        raise VerifyError(msg)
    if obj_type == "commit":
        return obj_sha
    if obj_type == "tag":
        tag_obj = _gh_api_json(f"repos/{repo}/git/tags/{obj_sha}")
        peeled = tag_obj.get("object") if isinstance(tag_obj, Mapping) else None
        peeled_sha = peeled.get("sha") if isinstance(peeled, Mapping) else None
        if isinstance(peeled_sha, str) and SHA1_RE.fullmatch(peeled_sha):
            return peeled_sha
    msg = f"unable to peel tag {tag} to a commit SHA"
    raise VerifyError(msg)


def _verify_tag(opts: VerifyOptions) -> tuple[CheckOutcome, str]:
    tag_sha = _resolve_tag_sha(opts.repo, opts.tag)
    if opts.commit and tag_sha != opts.commit:
        msg = f"remote tag {opts.tag} points to {tag_sha}, expected {opts.commit}"
        raise VerifyError(msg)
    return (
        CheckOutcome(
            name="tag",
            status="pass",
            detail=f"{opts.tag} -> {tag_sha[:12]}",
            data={"tag": opts.tag, "sha": tag_sha},
        ),
        tag_sha,
    )


def _verify_release_meta(opts: VerifyOptions) -> tuple[CheckOutcome, dict[str, Any]]:
    proc = _run_cmd(
        [
            "gh",
            "release",
            "view",
            opts.tag,
            "-R",
            opts.repo,
            "--json",
            "tagName,isDraft,isImmutable,isPrerelease,publishedAt,url,assets",
        ],
    )
    meta = json.loads(proc.stdout)
    if not isinstance(meta, dict):
        msg = "unexpected gh release view payload"
        raise VerifyError(msg)
    if meta.get("tagName") != opts.tag:
        msg = f"release tag mismatch: got {meta.get('tagName')!r}, want {opts.tag!r}"
        raise VerifyError(msg)
    if meta.get("isDraft") is not False:
        msg = f"release {opts.tag} is still a draft"
        raise VerifyError(msg)
    immutable = bool(meta.get("isImmutable"))
    if opts.require_immutable and not immutable:
        msg = f"release {opts.tag} is not immutable"
        raise VerifyError(msg)
    asset_names = [
        str(a["name"]) for a in (meta.get("assets") or []) if isinstance(a, Mapping) and isinstance(a.get("name"), str)
    ]
    if immutable:
        _run_cmd(["gh", "release", "verify", opts.tag, "-R", opts.repo])
    detail = f"published immutable={immutable} assets={len(asset_names)}"
    return (
        CheckOutcome(
            name="release",
            status="pass",
            detail=detail,
            data={
                "url": meta.get("url"),
                "published_at": meta.get("publishedAt"),
                "is_immutable": immutable,
                "is_prerelease": bool(meta.get("isPrerelease")),
                "asset_count": len(asset_names),
            },
        ),
        meta,
    )


def _parse_checksums_file(path: Path) -> dict[str, str]:
    entries: dict[str, str] = {}
    for raw_line in path.read_text(encoding="utf-8").splitlines():
        line = raw_line.strip()
        if not line:
            continue
        parts = line.split(maxsplit=1)
        if len(parts) != 2:
            msg = f"malformed checksums.txt line: {raw_line!r}"
            raise VerifyError(msg)
        digest, name = parts[0].lower(), parts[1].lstrip("*").strip()
        if not SHA256_RE.fullmatch(digest):
            msg = f"invalid SHA-256 digest in checksums.txt for {name!r}"
            raise VerifyError(msg)
        if "/" in name or "\\" in name or name in {"", ".", ".."}:
            msg = f"unsafe filename in checksums.txt: {name!r}"
            raise VerifyError(msg)
        entries[name] = digest
    if not entries:
        msg = "checksums.txt contains no entries"
        raise VerifyError(msg)
    return entries


def _sha256_file(path: Path) -> str:
    if path.is_symlink() or not path.is_file():
        msg = f"expected regular asset file: {path.name}"
        raise VerifyError(msg)
    hasher = hashlib.sha256()
    with path.open("rb") as fh:
        while chunk := fh.read(65536):
            hasher.update(chunk)
    return hasher.hexdigest()


def _verify_one_attestation(
    asset_path: Path,
    opts: VerifyOptions,
    tag_sha: str,
) -> str:
    _run_cmd(
        [
            "gh",
            "attestation",
            "verify",
            str(asset_path),
            "--repo",
            opts.repo,
            "--deny-self-hosted-runners",
            "--signer-workflow",
            opts.signer_workflow,
            "--source-ref",
            f"refs/tags/{opts.tag}",
            "--source-digest",
            tag_sha,
        ],
    )
    return asset_path.name


def _verify_assets(
    opts: VerifyOptions,
    meta: Mapping[str, Any],
    tag_sha: str,
) -> tuple[list[CheckOutcome], dict[str, str]]:
    if opts.skip_assets:
        return [CheckOutcome("assets", "skipped", "skipped by flag", {})], {}
    asset_names = {
        str(a["name"]) for a in (meta.get("assets") or []) if isinstance(a, Mapping) and isinstance(a.get("name"), str)
    }
    if "checksums.txt" not in asset_names:
        return [CheckOutcome("assets", "skipped", "no checksums.txt asset", {})], {}
    outcomes: list[CheckOutcome] = []
    with tempfile.TemporaryDirectory(prefix="verify-release-") as tmp:
        tmp_dir = Path(tmp)
        tmp_dir.chmod(0o700)
        _run_cmd(["gh", "release", "download", opts.tag, "-R", opts.repo, "--dir", str(tmp_dir)])
        checksums_path = tmp_dir / "checksums.txt"
        if bool(meta.get("isImmutable")):
            _run_cmd(["gh", "release", "verify-asset", opts.tag, str(checksums_path), "-R", opts.repo])
        checksums = _parse_checksums_file(checksums_path)
        for name, expected in checksums.items():
            actual = _sha256_file(tmp_dir / name)
            if actual != expected:
                msg = f"SHA-256 mismatch for {name}: got {actual}, want {expected}"
                raise VerifyError(msg)
        outcomes.append(
            CheckOutcome(
                name="checksums",
                status="pass",
                detail=f"verified {len(checksums)} files",
                data={"verified_files": len(checksums)},
            ),
        )
        if opts.skip_attestations:
            outcomes.append(CheckOutcome("attestations", "skipped", "skipped by flag", {}))
            return outcomes, checksums
        targets = [tmp_dir / name for name in sorted(checksums)]
        with concurrent.futures.ThreadPoolExecutor(max_workers=MAX_ATTEST_WORKERS) as pool:
            futures = [pool.submit(_verify_one_attestation, p, opts, tag_sha) for p in targets]
            verified = [fut.result() for fut in futures]
        outcomes.append(
            CheckOutcome(
                name="attestations",
                status="pass",
                detail=f"verified {len(verified)} files via {opts.signer_workflow}",
                data={"verified_files": len(verified), "signer_workflow": opts.signer_workflow},
            ),
        )
        return outcomes, checksums


def _fetch_repo_file_text(repo: str, path: str) -> str | None:
    payload = _gh_api_json_optional(f"repos/{repo}/contents/{path}?ref=main")
    if not isinstance(payload, Mapping):
        return None
    raw_content = payload.get("content")
    if not isinstance(raw_content, str):
        return None
    try:
        return base64.b64decode(raw_content).decode("utf-8")
    except (ValueError, UnicodeDecodeError) as err:
        msg = f"{repo}/{path}: failed to decode content: {err}"
        raise VerifyError(msg) from err


def _parse_homebrew_cask(content: str, expected_version: str) -> tuple[str, dict[str, str]]:
    ver_match = CASK_VERSION_RE.search(content)
    if not ver_match:
        msg = "Homebrew cask missing version field"
        raise VerifyError(msg)
    version = str(ver_match.group(1))
    shas = CASK_SHA_RE.findall(content)
    urls = CASK_URL_RE.findall(content)
    if not shas or len(shas) != len(urls):
        msg = f"Homebrew cask has {len(shas)} sha256 entries and {len(urls)} url entries"
        raise VerifyError(msg)
    digests: dict[str, str] = {}
    for digest, url in zip(shas, urls, strict=True):
        resolved = url.replace("#{version}", expected_version)
        filename = resolved.rsplit("/", maxsplit=1)[-1]
        digests[filename] = digest.lower()
    return version, digests


def _parse_scoop_manifest(content: str) -> tuple[str, dict[str, str]]:
    try:
        data = json.loads(content)
    except json.JSONDecodeError as err:
        msg = f"invalid Scoop manifest JSON: {err}"
        raise VerifyError(msg) from err
    if not isinstance(data, Mapping):
        msg = "Scoop manifest must be a JSON object"
        raise VerifyError(msg)
    version = data.get("version")
    if not isinstance(version, str):
        msg = "Scoop manifest missing version string"
        raise VerifyError(msg)
    arch_map = data.get("architecture")
    if not isinstance(arch_map, Mapping) or not arch_map:
        msg = "Scoop manifest missing architecture entries"
        raise VerifyError(msg)
    digests: dict[str, str] = {}
    for arch_name, entry in arch_map.items():
        if not isinstance(entry, Mapping):
            msg = f"invalid Scoop architecture entry {arch_name!r}"
            raise VerifyError(msg)
        url = entry.get("url")
        digest = entry.get("hash")
        if not isinstance(url, str) or not isinstance(digest, str) or not SHA256_RE.fullmatch(digest.lower()):
            msg = f"invalid Scoop url/hash for architecture {arch_name!r}"
            raise VerifyError(msg)
        digests[url.rsplit("/", maxsplit=1)[-1]] = digest.lower()
    return version, digests


def _read_tap_manifest(tap: TapTarget, expected_version: str) -> tuple[str, str, dict[str, str]]:
    cask_path = f"Casks/{tap.tool}.rb"
    if (cask_text := _fetch_repo_file_text(tap.repo, cask_path)) is not None:
        version, digests = _parse_homebrew_cask(cask_text, expected_version)
        return cask_path, version, digests
    scoop_path = f"bucket/{tap.tool}.json"
    if (scoop_text := _fetch_repo_file_text(tap.repo, scoop_path)) is not None:
        version, digests = _parse_scoop_manifest(scoop_text)
        return scoop_path, version, digests
    msg = f"{tap.repo}: neither {cask_path} nor {scoop_path} found on main"
    raise VerifyError(msg)


def _latest_tap_run_state(tap: TapTarget) -> dict[str, Any]:
    endpoint = f"repos/{tap.repo}/actions/workflows/{tap.workflow}/runs?branch=main&event=workflow_dispatch&per_page=10"
    payload = _gh_api_json_optional(endpoint)
    runs = payload.get("workflow_runs") if isinstance(payload, Mapping) else None
    if not isinstance(runs, list) or not runs:
        return {"in_progress": False, "latest_conclusion": None, "latest_run_id": None}
    in_progress = any(isinstance(r, Mapping) and r.get("status") != "completed" for r in runs)
    latest = runs[0] if isinstance(runs[0], Mapping) else {}
    return {
        "in_progress": in_progress,
        "latest_status": latest.get("status"),
        "latest_conclusion": latest.get("conclusion"),
        "latest_run_id": latest.get("id"),
    }


def _check_digest_parity(
    tap: TapTarget,
    manifest_path: str,
    digests: Mapping[str, str],
    checksums: Mapping[str, str],
) -> None:
    if not checksums:
        return
    for filename, digest in digests.items():
        want = checksums.get(filename)
        if want is None:
            msg = f"{tap.repo}/{manifest_path}: asset {filename!r} not found in checksums.txt"
            raise VerifyError(msg)
        if digest != want:
            msg = f"{tap.repo}/{manifest_path}: SHA-256 mismatch for {filename!r}"
            raise VerifyError(msg)


def _verify_one_tap(
    tap: TapTarget,
    expected_version: str,
    checksums: Mapping[str, str],
    wait_seconds: int,
) -> CheckOutcome:
    deadline = time.monotonic() + wait_seconds
    while True:
        manifest_path, version, digests = _read_tap_manifest(tap, expected_version)
        run_state = _latest_tap_run_state(tap)
        if version == expected_version:
            _check_digest_parity(tap, manifest_path, digests, checksums)
            parity = f"{len(digests)} digests matched" if checksums else f"{len(digests)} digests parsed"
            return CheckOutcome(
                name=f"tap:{tap.repo}",
                status="pass",
                detail=f"{manifest_path} v{version} ({parity})",
                data={
                    "repo": tap.repo,
                    "tool": tap.tool,
                    "manifest": manifest_path,
                    "version": version,
                    "digests": len(digests),
                    "latest_run": run_state,
                },
            )
        remaining = deadline - time.monotonic()
        if remaining <= 0:
            msg = (
                f"{tap.repo}/{manifest_path} is at {version}, expected {expected_version} "
                f"(latest {tap.workflow} run: status={run_state.get('latest_status')}, "
                f"conclusion={run_state.get('latest_conclusion')})"
            )
            raise VerifyError(msg)
        time.sleep(min(POLL_INTERVAL_SECONDS, remaining))


def _verify_taps(
    opts: VerifyOptions,
    meta: Mapping[str, Any],
    checksums: Mapping[str, str],
) -> list[CheckOutcome]:
    if opts.skip_taps or not opts.taps:
        return [CheckOutcome("taps", "skipped", "no taps configured", {})]
    is_prerelease = bool(meta.get("isPrerelease")) or "-" in opts.tag
    if is_prerelease and not opts.explicit_taps:
        return [CheckOutcome("taps", "skipped", "prerelease tag skips auto-discovered taps", {})]
    expected_version = opts.tag.removeprefix("v")
    return [_verify_one_tap(tap, expected_version, checksums, opts.wait_seconds) for tap in opts.taps]


def _is_repo_private(repo: str) -> bool:
    proc = _run_cmd(["gh", "repo", "view", repo, "--json", "isPrivate"], check=False)
    if proc.returncode != 0:
        return False
    try:
        data = json.loads(proc.stdout)
    except json.JSONDecodeError:
        return False
    return bool(data.get("isPrivate")) if isinstance(data, Mapping) else False


def _verify_go_proxy(opts: VerifyOptions) -> CheckOutcome:
    if opts.skip_go_proxy or not opts.go_module:
        return CheckOutcome("go_proxy", "skipped", "no Go module configured", {})
    if not opts.explicit_go_module and _is_repo_private(opts.repo):
        return CheckOutcome("go_proxy", "skipped", "private repository", {})
    target = f"{opts.go_module}@{opts.tag}"
    proc = _run_cmd(
        ["go", "list", "-m", target],
        env={"GOPROXY": "https://proxy.golang.org", "GONOSUMDB": ""},
    )
    want = f"{opts.go_module} {opts.tag}"
    got = proc.stdout.strip()
    if got != want:
        msg = f"proxy.golang.org returned {got!r}, expected {want!r}"
        raise VerifyError(msg)
    return CheckOutcome(
        name="go_proxy",
        status="pass",
        detail=target,
        data={"module": opts.go_module, "tag": opts.tag},
    )


def _build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("tag", help="Release tag to verify (for example v1.2.3)")
    parser.add_argument("--repo", help="GitHub repository OWNER/REPO (defaults to git origin)")
    parser.add_argument("--dir", default=".", help="Local repository checkout path (default: .)")
    parser.add_argument("--commit", help="Expected 40-hex commit SHA for the peeled tag")
    parser.add_argument(
        "--signer-workflow", help="Expected signer workflow path (default: <repo>/.github/workflows/cd.yml)"
    )
    parser.add_argument(
        "--tap",
        action="append",
        default=[],
        metavar="REPO:TOOL[:WORKFLOW]",
        help="Downstream package tap to verify (repeatable; defaults to cd.yml dispatches)",
    )
    parser.add_argument("--go-module", help="Go module path to verify on proxy.golang.org (defaults to go.mod)")
    parser.add_argument(
        "--wait",
        type=int,
        default=0,
        help=f"Seconds to poll pending tap updates (0 to {MAX_WAIT_SECONDS}, default: 0)",
    )
    parser.add_argument("--require-immutable", action="store_true", help="Fail unless the GitHub Release is immutable")
    parser.add_argument("--skip-assets", action="store_true", help="Skip asset download, checksums, and attestations")
    parser.add_argument("--skip-attestations", action="store_true", help="Skip gh attestation verify checks")
    parser.add_argument("--skip-taps", action="store_true", help="Skip downstream Homebrew/Scoop tap verification")
    parser.add_argument("--skip-go-proxy", action="store_true", help="Skip proxy.golang.org verification")
    parser.add_argument("--json", action="store_true", help="Emit deterministic JSON report on stdout")
    return parser


def _resolve_options(ns: argparse.Namespace) -> VerifyOptions:
    if not TAG_RE.fullmatch(ns.tag):
        msg = f"invalid release tag {ns.tag!r}"
        raise UsageError(msg)
    if ns.wait < 0 or ns.wait > MAX_WAIT_SECONDS:
        msg = f"--wait must be between 0 and {MAX_WAIT_SECONDS}"
        raise UsageError(msg)
    if ns.commit is not None and not SHA1_RE.fullmatch(ns.commit.lower()):
        msg = f"--commit must be a 40-hex commit SHA, got {ns.commit!r}"
        raise UsageError(msg)
    repo_dir = Path(ns.dir).resolve()
    repo = ns.repo or _detect_repo_from_git(repo_dir)
    if not repo or not REPO_RE.fullmatch(repo):
        msg = "could not determine GitHub repository; pass --repo OWNER/REPO"
        raise UsageError(msg)
    taps = tuple(_parse_tap_spec(spec) for spec in ns.tap) if ns.tap else _discover_taps_from_cd(repo_dir)
    go_module = ns.go_module or _detect_go_module(repo_dir)
    return VerifyOptions(
        tag=ns.tag,
        repo=repo,
        repo_dir=repo_dir,
        commit=ns.commit.lower() if ns.commit else None,
        signer_workflow=ns.signer_workflow or f"{repo}/.github/workflows/cd.yml",
        taps=taps,
        explicit_taps=bool(ns.tap),
        go_module=go_module,
        explicit_go_module=bool(ns.go_module),
        wait_seconds=ns.wait,
        require_immutable=ns.require_immutable,
        skip_assets=ns.skip_assets,
        skip_attestations=ns.skip_attestations,
        skip_taps=ns.skip_taps,
        skip_go_proxy=ns.skip_go_proxy,
        as_json=ns.json,
    )


def _format_report(opts: VerifyOptions, outcomes: Sequence[CheckOutcome]) -> str:
    if opts.as_json:
        payload = {
            "ok": True,
            "repo": opts.repo,
            "tag": opts.tag,
            "checks": [asdict(item) for item in outcomes],
        }
        return json.dumps(payload, indent=2, ensure_ascii=False) + "\n"
    lines = [f"Verified {opts.repo} {opts.tag}"]
    lines.extend(f"  [{item.status}] {item.name}: {item.detail}" for item in outcomes)
    return "\n".join(lines) + "\n"


def _emit_error(code: str, message: str, *, as_json: bool) -> None:
    if as_json:
        sys.stderr.write(json.dumps({"error_code": code, "message": message}) + "\n")
    else:
        sys.stderr.write(f"verify_release: {message}\n")


def _run_verification(opts: VerifyOptions) -> list[CheckOutcome]:
    outcomes: list[CheckOutcome] = []
    tag_outcome, tag_sha = _verify_tag(opts)
    outcomes.append(tag_outcome)
    rel_outcome, meta = _verify_release_meta(opts)
    outcomes.append(rel_outcome)
    asset_outcomes, checksums = _verify_assets(opts, meta, tag_sha)
    outcomes.extend(asset_outcomes)
    outcomes.extend(_verify_taps(opts, meta, checksums))
    outcomes.append(_verify_go_proxy(opts))
    return outcomes


def main(argv: Sequence[str] | None = None) -> int:
    """Parse arguments, run read-only release verification checks, and report results."""
    parser = _build_parser()
    as_json = "--json" in (sys.argv[1:] if argv is None else argv)
    try:
        ns = parser.parse_args(argv)
        as_json = bool(ns.json)
        opts = _resolve_options(ns)
        outcomes = _run_verification(opts)
        sys.stdout.write(_format_report(opts, outcomes))
        sys.stdout.flush()
    except BrokenPipeError:
        if sys.stdout is not None and sys.stdout is sys.__stdout__:
            with contextlib.suppress(OSError, ValueError), Path(os.devnull).open("wb") as devnull:
                os.dup2(devnull.fileno(), sys.stdout.fileno())
        return 0
    except KeyboardInterrupt:
        return 130
    except UsageError as err:
        _emit_error("usage_error", str(err), as_json=as_json)
        return 2
    except (VerifyError, OSError, json.JSONDecodeError) as err:
        _emit_error("verify_error", str(err), as_json=as_json)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
