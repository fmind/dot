"""Inspect and reconcile SHA-pinned Pi git packages against ~/.pi/agent/settings.json."""

from __future__ import annotations

import json
import os
import re
from collections.abc import Mapping
from dataclasses import dataclass
from pathlib import Path
from typing import Literal

from fmind_dot.errors import CommandTimeoutError, DotError
from fmind_dot.process import Runner, diagnostic_line

_PI_SETTINGS_REL = Path(".pi/agent/settings.json")
_PI_GIT_ROOT_REL = Path(".pi/agent/git")
_PINNED_GIT_PACKAGE_RE = re.compile(
    r"^git:(?P<host>[A-Za-z0-9.-]+)/(?P<repo>(?:[A-Za-z0-9._-]+/)+[A-Za-z0-9._-]+)@(?P<sha>[0-9a-fA-F]{40})$"
)
_FULL_SHA_RE = re.compile(r"^[0-9a-fA-F]{40}$")
_RECONCILE_TIMEOUT_SECONDS = 120.0


@dataclass(frozen=True, slots=True)
class PinnedPiPackage:
    source: str
    host: str
    repo: str
    sha: str
    checkout_dir: Path


@dataclass(frozen=True, slots=True)
class PiPackageDrift:
    label: str
    status: Literal["missing", "stale", "broken"]
    pinned_sha: str
    actual_sha: str | None = None
    detail: str = ""

    def summary(self) -> str:
        if self.detail:
            return f"{self.label} ({self.detail})"
        if self.status == "missing":
            return f"{self.label} (missing, pinned {self.pinned_sha[:7]})"
        if self.status == "stale" and self.actual_sha:
            return f"{self.label} (at {self.actual_sha[:7]}, pinned {self.pinned_sha[:7]})"
        return f"{self.label} (unreadable HEAD, pinned {self.pinned_sha[:7]})"


def _package_source(entry: object) -> str | None:
    if isinstance(entry, str):
        return entry.strip()
    if isinstance(entry, dict) and isinstance(entry.get("source"), str):
        return entry["source"].strip()
    return None


def parse_pinned_git_packages(home: Path) -> tuple[list[PinnedPiPackage], str | None]:
    """Return all SHA-pinned git packages in ~/.pi/agent/settings.json, or an error string."""
    settings_path = home / _PI_SETTINGS_REL
    if not settings_path.exists():
        return [], None
    if settings_path.is_symlink() or not settings_path.is_file():
        return [], "settings.json is a symlink or non-regular file"
    try:
        data = json.loads(settings_path.read_text(encoding="utf-8"))
    except (OSError, ValueError, RecursionError) as error:
        return [], f"invalid settings.json: {error}"
    if not isinstance(data, dict):
        return [], "settings.json must be a JSON object"
    raw_packages = data.get("packages")
    if raw_packages is None:
        return [], None
    if not isinstance(raw_packages, list):
        return [], "settings.json packages must be an array"

    git_root = home / _PI_GIT_ROOT_REL
    pinned: list[PinnedPiPackage] = []
    for entry in raw_packages:
        source = _package_source(entry)
        if not source or not (match := _PINNED_GIT_PACKAGE_RE.fullmatch(source)):
            continue
        host = match.group("host")
        raw_repo = match.group("repo")
        repo = raw_repo.removesuffix(".git")
        parts = [host, *repo.split("/")]
        if any(part in {"", ".", ".."} for part in parts):
            continue
        pinned.append(
            PinnedPiPackage(
                source=source,
                host=host,
                repo=repo,
                sha=match.group("sha").lower(),
                checkout_dir=git_root.joinpath(*parts),
            )
        )
    return pinned, None


def _read_packed_ref(git_dir: Path, ref: str) -> str | None:
    packed_refs = git_dir / "packed-refs"
    if packed_refs.is_symlink() or not packed_refs.is_file():
        return None
    try:
        lines = packed_refs.read_text(encoding="utf-8").splitlines()
    except OSError:
        return None
    for line in lines:
        stripped = line.strip()
        if not stripped or stripped.startswith(("#", "^")):
            continue
        parts = stripped.split(" ", 1)
        if len(parts) == 2 and parts[1].strip() == ref and _FULL_SHA_RE.fullmatch(parts[0]):
            return parts[0].lower()
    return None


def _read_git_head_sha(checkout_dir: Path) -> str | None:
    git_dir = checkout_dir / ".git"
    head_file = git_dir / "HEAD"
    if checkout_dir.is_symlink() or git_dir.is_symlink() or head_file.is_symlink() or not head_file.is_file():
        return None
    try:
        head_text = head_file.read_text(encoding="utf-8").strip()
    except OSError:
        return None
    if _FULL_SHA_RE.fullmatch(head_text):
        return head_text.lower()
    if not head_text.startswith("ref: "):
        return None
    ref = head_text[5:].strip()
    if not ref or ref.startswith("/") or "\\" in ref or ".." in ref.split("/"):
        return None
    ref_file = git_dir / ref
    if not ref_file.is_symlink() and ref_file.is_file():
        try:
            ref_sha = ref_file.read_text(encoding="utf-8").strip()
        except OSError:
            return None
        return ref_sha.lower() if _FULL_SHA_RE.fullmatch(ref_sha) else None
    return _read_packed_ref(git_dir, ref)


def inspect_pi_packages(home: Path) -> list[PiPackageDrift]:
    """Compare SHA-pinned Pi git packages against their live checkouts under ~/.pi/agent/git."""
    pinned, err = parse_pinned_git_packages(home)
    if err is not None:
        return [PiPackageDrift(label="~/.pi/agent/settings.json", status="broken", pinned_sha="", detail=err)]
    drift: list[PiPackageDrift] = []
    for pkg in pinned:
        if not pkg.checkout_dir.exists():
            drift.append(PiPackageDrift(label=pkg.repo, status="missing", pinned_sha=pkg.sha))
            continue
        actual = _read_git_head_sha(pkg.checkout_dir)
        if actual is None:
            drift.append(PiPackageDrift(label=pkg.repo, status="broken", pinned_sha=pkg.sha))
        elif actual != pkg.sha:
            drift.append(PiPackageDrift(label=pkg.repo, status="stale", pinned_sha=pkg.sha, actual_sha=actual))
    return drift


def format_pi_package_drift(drift: list[PiPackageDrift]) -> str:
    return ", ".join(item.summary() for item in drift)


def reconcile_pi_packages(
    home: Path,
    runner: Runner,
    *,
    env: Mapping[str, str] | None = None,
) -> tuple[Literal["ok", "changed", "skipped", "warn"], str]:
    """Run `pi update --extensions` when any pinned Pi git package is stale or missing."""
    drift = inspect_pi_packages(home)
    if not drift:
        return "ok", ""
    active_env = os.environ if env is None else env
    if active_env.get("PI_OFFLINE", "").strip().lower() in {"1", "true", "yes"}:
        return "skipped", f"PI_OFFLINE set; {format_pi_package_drift(drift)}"
    if (pi_bin := runner.which("pi")) is None:
        return "skipped", f"pi not installed; {format_pi_package_drift(drift)}"
    try:
        res = runner.run([str(pi_bin), "update", "--extensions"], timeout=_RECONCILE_TIMEOUT_SECONDS, check=False)
    except CommandTimeoutError:
        return "warn", f"pi update --extensions timed out ({format_pi_package_drift(drift)})"
    except (DotError, OSError) as error:
        return "warn", f"pi update --extensions failed ({error})"
    remaining = inspect_pi_packages(home)
    if res.returncode == 0 and not remaining:
        return "changed", f"reconciled {len(drift)} pinned Pi package(s)"
    detail = diagnostic_line(res.stderr or res.stdout) or format_pi_package_drift(remaining)
    return "warn", f"pi update --extensions left drift ({detail})"
