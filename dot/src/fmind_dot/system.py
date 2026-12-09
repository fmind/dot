"""Workstation diagnostics and installation freshness."""

import argparse
import errno
import hashlib
import json
import os
import re
import shutil
import stat
import subprocess
import sys
import tempfile
import tomllib
from collections.abc import Callable, Sequence
from contextlib import nullcontext, suppress
from dataclasses import dataclass, replace
from pathlib import Path

from fmind_dot import __version__
from fmind_dot.agy_isolation import inspect_agy_isolation, same_file
from fmind_dot.auth import provider_ready
from fmind_dot.auth_probes import (
    GCLOUD_CLI_TOKEN,
    PROBE_TIMEOUT_SECONDS,
    adc_ready,
    gcloud_ready,
    github_plaintext_headless_ok,
    github_ready,
    github_status,
    github_token_plaintext,
)
from fmind_dot.config import env_path, expand_path, policy
from fmind_dot.errors import CommandTimeoutError, DotError, UsageError
from fmind_dot.pi_packages import format_pi_package_drift, inspect_pi_packages
from fmind_dot.private_files import OwnershipError, open_owned_dir, repair_file_in_dir
from fmind_dot.process import CommandResult, diagnostic_line, run_parallel
from fmind_dot.reporting import diagnostic_report, status_line, style, use_color, write_json, write_table
from fmind_dot.state import State

_GIB = 1024**3
_DISK_FAIL_GIB, _DISK_WARN_GIB, _MEMORY_FAIL_GIB = 10, 20, 1
_PROBE_CONCURRENCY = 4
_SIGNING_PRIVATE_KEY, _SIGNING_PUBLIC_KEY = "~/.ssh/id_ed25519_signing", "~/.ssh/id_ed25519_signing.pub"
DOCTOR_SECRETS = (_SIGNING_PRIVATE_KEY,)
_OPTIONAL_SECRETS = (
    "~/.private.fish",
    "~/.pi/agent/auth.json",
    "~/.pi/agent/mcp-auth.json",
)
_DEFAULT_SONAR_KEYCHAIN = "~/.sonar/sonarqube-cli/tokens.json"
_SHARED_PERSONA, _SHARED_SKILLS = "~/.agents/AGENTS.md", "~/.agents/skills"
_AGENT_HOSTS: dict[str, tuple[str, str]] = {
    "agy": ("~/.gemini/GEMINI.md", "~/.gemini/config/skills"),
    "copilot": ("~/.copilot/copilot-instructions.md", ""),
    "pi": ("~/.pi/agent/AGENTS.md", ""),
}
_AGENT_REVIEWERS: dict[str, tuple[str, str]] = {
    "agy": ("~/.gemini/config/agents", "fmind-review-*.md"),
    "copilot": ("~/.copilot/agents", "fmind-review-*.agent.md"),
    "pi": ("~/.pi/agent/agents", "fmind-review-*.md"),
}

PACKAGE_DIRECTORY = Path(__file__).resolve().parent
DOCTOR_TOOLS: tuple[str, ...] = tuple(policy()["doctor_tools"])


@dataclass(frozen=True)
class CheckResult:
    name: str
    status: str
    details: str
    path: str = ""
    condition: str = ""
    group: str = ""

    def payload(self) -> dict[str, str]:
        fields = {"condition": self.condition, "path": self.path, "details": self.details, "group": self.group}
        return {"name": self.name, "status": self.status} | {k: v for k, v in fields.items() if v}


def _inspect_secret(label: str, *, fix: bool) -> CheckResult:
    try:
        info = (path := expand_path(label)).lstat()
    except FileNotFoundError:
        return CheckResult(label, "warn", "MISSING")
    except OSError:
        return CheckResult(label, "fail", "unable to inspect file")
    if not stat.S_ISREG(info.st_mode):
        return CheckResult(label, "fail", "not a regular file")
    if info.st_uid != os.getuid():
        return CheckResult(label, "fail", "not owned by current user")
    if (current := stat.S_IMODE(info.st_mode)) & ~0o600 == 0:
        return CheckResult(label, "pass", f"secure (permissions: {current:04o})")
    if not fix:
        return CheckResult(label, "fail", f"INSECURE permissions: {current:04o} (expected 0600)")
    open_mode = os.O_WRONLY if (current & 0o400 == 0 and current & 0o200) else os.O_RDONLY
    try:
        fd = os.open(path, open_mode | os.O_NOFOLLOW | os.O_NONBLOCK)
        try:
            fd_info = os.fstat(fd)
            if not stat.S_ISREG(fd_info.st_mode):
                return CheckResult(label, "fail", "not a regular file")
            if fd_info.st_uid != os.getuid():
                return CheckResult(label, "fail", "not owned by current user")
            os.fchmod(fd, 0o600)
        finally:
            os.close(fd)
        return CheckResult(label, "pass", "repaired (permissions: 0600)")
    except OSError:
        return CheckResult(label, "fail", f"INSECURE permissions: {current:04o} (repair failed; expected 0600)")


_GWS_SECRET_SUFFIXES = frozenset({".enc", ".json", ".key", ".pem"})
_GWS_SECRET_KEYWORDS = ("cred", "key", "secret", "token")


def _is_gws_secret_file(name: str) -> bool:
    lower = name.lower()
    return Path(lower).suffix in _GWS_SECRET_SUFFIXES or any(kw in lower for kw in _GWS_SECRET_KEYWORDS)


def _inspect_secret_entry(dir_fd: int, name: str, info: os.stat_result, *, fix: bool) -> tuple[str | None, bool]:
    if not stat.S_ISREG(info.st_mode):
        return f"{name}: not a regular file", False
    if info.st_uid != os.getuid():
        return f"{name}: not owned by current user", False
    current = stat.S_IMODE(info.st_mode)
    if current & ~0o600 == 0:
        return None, False
    if not fix:
        return f"{name}: INSECURE permissions: {current:04o} (expected 0600)", False
    if (err := repair_file_in_dir(dir_fd, name, current, expected_mode=0o600)) is not None:
        return f"{name}: INSECURE permissions: {current:04o} ({err}; expected 0600)", False
    return None, True


def _inspect_secret_dir_entries(
    dir_fd: int, *, fix: bool, match_name: Callable[[str], bool], skip_dirs: bool = True
) -> tuple[list[str], bool]:
    try:
        # Pin listing to the open dir_fd (Path.iterdir cannot accept a file descriptor).
        entries = sorted(os.listdir(dir_fd))
    except OSError:
        return ["unable to list directory"], False
    failures: list[str] = []
    repaired = False
    for name in entries:
        if not match_name(name):
            continue
        try:
            entry_info = os.lstat(name, dir_fd=dir_fd)
        except OSError:
            failures.append(f"unable to inspect {name}")
            continue
        if skip_dirs and stat.S_ISDIR(entry_info.st_mode):
            continue
        err, file_repaired = _inspect_secret_entry(dir_fd, name, entry_info, fix=fix)
        if err is not None:
            failures.append(err)
        repaired |= file_repaired
    return failures, repaired


def _inspect_secret_dir(
    label: str,
    *,
    fix: bool,
    path: Path | None = None,
    match_name: Callable[[str], bool] = _is_gws_secret_file,
    skip_dirs: bool = True,
) -> CheckResult:
    target = expand_path(label) if path is None else path
    try:
        dir_fd, info = open_owned_dir(target)
    except NotADirectoryError:
        return CheckResult(label, "fail", "not a directory")
    except OwnershipError:
        return CheckResult(label, "fail", "not owned by current user")
    except OSError as error:
        if error.errno in {errno.ELOOP, errno.ENOTDIR}:
            return CheckResult(label, "fail", "not a directory")
        return CheckResult(label, "fail", "unable to inspect directory")

    repaired = False
    failures: list[str] = []
    try:
        dir_mode = stat.S_IMODE(info.st_mode)
        if dir_mode & ~0o700 != 0:
            if not fix:
                failures.append(f"INSECURE permissions: {dir_mode:04o} (expected 0700)")
            else:
                try:
                    os.fchmod(dir_fd, 0o700)
                    repaired = True
                except OSError:
                    failures.append(f"INSECURE permissions: {dir_mode:04o} (repair failed; expected 0700)")
        entry_failures, entries_repaired = _inspect_secret_dir_entries(
            dir_fd, fix=fix, match_name=match_name, skip_dirs=skip_dirs
        )
        failures.extend(entry_failures)
        repaired |= entries_repaired
    finally:
        os.close(dir_fd)

    if failures:
        return CheckResult(label, "fail", "; ".join(failures))
    if repaired:
        return CheckResult(label, "pass", "repaired (permissions: 0700/0600)")
    return CheckResult(label, "pass", f"secure (permissions: {dir_mode:04o})")


def _gws_secret_dirs() -> list[tuple[str, Path]]:
    found: list[tuple[str, Path]] = []
    seen: set[Path] = set()
    cfg_dir = expand_path("~/.config")
    if cfg_dir.is_dir():
        try:
            entries = sorted(cfg_dir.iterdir())
        except OSError:
            entries = []
        for entry in entries:
            if entry.name == "gws" or entry.name.startswith("gws-"):
                found.append((f"~/.config/{entry.name}", entry))
                seen.add(entry)
    if os.environ.get("GOOGLE_WORKSPACE_CLI_CONFIG_DIR"):
        custom = env_path("GOOGLE_WORKSPACE_CLI_CONFIG_DIR", cfg_dir / "gws")
        if custom not in seen and os.path.lexists(custom):
            home = Path.home()
            label = f"~/{custom.relative_to(home)}" if custom.is_relative_to(home) else str(custom)
            found.append((label, custom))
    return found


def _is_shared_parent(parent: Path, home: Path) -> bool:
    temp_dir = Path(tempfile.gettempdir())
    shared = {home, home / ".config", Path("/"), Path("/tmp"), Path("/private/tmp"), Path("/var/tmp"), temp_dir}  # noqa: S108
    candidates = set(shared)
    for base in shared:
        with suppress(OSError):
            candidates.add(base.resolve())
    norm_parent = Path(os.path.normpath(parent))
    if norm_parent in candidates:
        return True
    try:
        return norm_parent.resolve() in candidates
    except OSError:
        return True


def _inspect_sonar_target(target: Path, label: str, *, fix: bool, home: Path) -> CheckResult:
    if not target.is_absolute():
        return _inspect_secret(label, fix=fix)
    norm_target = Path(os.path.normpath(target))
    if _is_shared_parent(norm_target.parent, home):
        return _inspect_secret(label, fix=fix)
    return _inspect_secret_dir(
        label,
        fix=fix,
        path=norm_target.parent,
        match_name=lambda name: name == norm_target.name,
        skip_dirs=False,
    )


def _sonar_secret_results(*, fix: bool) -> list[CheckResult]:
    home = Path.home()
    default_path = expand_path(_DEFAULT_SONAR_KEYCHAIN)
    targets: list[tuple[str, Path]] = []
    seen: set[Path] = set()
    if os.path.lexists(default_path):
        targets.append((_DEFAULT_SONAR_KEYCHAIN, default_path))
        seen.add(Path(os.path.normpath(default_path)))
    if os.environ.get("SONARQUBE_CLI_KEYCHAIN_FILE"):
        custom = env_path("SONARQUBE_CLI_KEYCHAIN_FILE", default_path)
        norm_custom = Path(os.path.normpath(custom))
        if norm_custom not in seen and os.path.lexists(custom):
            label = f"~/{custom.relative_to(home)}" if custom.is_relative_to(home) else str(custom)
            targets.append((label, custom))
    return [_inspect_sonar_target(path, label, fix=fix, home=home) for label, path in targets]


def _secret_results(*, fix: bool) -> list[CheckResult]:
    results = [_inspect_secret(secret, fix=fix) for secret in DOCTOR_SECRETS]
    if expand_path(_SIGNING_PRIVATE_KEY).is_file() and not expand_path(_SIGNING_PUBLIC_KEY).is_file():
        results.append(CheckResult(_SIGNING_PUBLIC_KEY, "warn", "MISSING"))
    results.extend(
        _inspect_secret(secret, fix=fix) for secret in _OPTIONAL_SECRETS if os.path.lexists(expand_path(secret))
    )
    results.extend(_sonar_secret_results(fix=fix))
    results.extend(_inspect_secret_dir(label, fix=fix, path=path) for label, path in _gws_secret_dirs())
    return results


def _probe(state: State, args: Sequence[str], *, timeout: float = PROBE_TIMEOUT_SECONDS) -> CommandResult | str:
    try:
        return state.runner.run(list(args), timeout=timeout, check=False)
    except CommandTimeoutError:
        return f"timed out ({timeout:g}s)"
    except DotError, OSError:
        return "failed"


def parse_mise_bin_paths(stdout: str) -> str | None:
    dirs = [d for line in stdout.splitlines() if (d := line.strip())]
    if dirs and all(Path(d).is_absolute() for d in dirs):
        return os.pathsep.join(dirs)
    return None


def _mise_bin_path(state: State) -> tuple[Path | None, str | None]:
    if (mise := state.runner.which("mise")) is None:
        return None, None
    res = _probe(state, [str(mise), "bin-paths"], timeout=15.0)
    if isinstance(res, str) or res.returncode != 0:
        return mise, None
    return mise, parse_mise_bin_paths(res.stdout)


def _resolve_tool_path(state: State, tool: str, mise: Path | None, mise_bin_path: str | None) -> Path | None:
    if (path := state.runner.which(tool)) is None:
        return None
    if tool != "mise" and mise is not None and mise_bin_path is not None:
        try:
            if path.resolve() == mise.resolve() and (direct := shutil.which(tool, path=mise_bin_path)):
                return Path(direct)
        except OSError:
            pass
    return path


def _tool_results(state: State) -> list[CheckResult]:
    mise, mise_bin_path = _mise_bin_path(state)

    def check(tool: str) -> CheckResult:
        if (path := _resolve_tool_path(state, tool, mise, mise_bin_path)) is None:
            return CheckResult(tool, "fail", "command not found", condition="missing")
        res = _probe(state, [str(path), "--version"])
        if isinstance(res, str):
            return CheckResult(tool, "fail", f"capability probe {res}", str(path), "broken")
        if res.returncode == 0:
            return CheckResult(tool, "pass", "capability probe passed", str(path), "healthy")
        detail = diagnostic_line(res.stderr or res.stdout)
        suffix = f" (exit {res.returncode}: {detail})" if detail else f" (exit {res.returncode})"
        return CheckResult(tool, "fail", f"capability probe failed{suffix}", str(path), "broken")

    results = run_parallel(state.runner, check, DOCTOR_TOOLS, _PROBE_CONCURRENCY)
    # Retry timed-out capability probes once serially to absorb transient CPU contention.
    for idx, item in enumerate(results):
        if item.status == "fail" and item.details.startswith("capability probe timed out"):
            results[idx] = check(item.name)
    return results


def _auth_results(state: State) -> list[CheckResult]:
    def github() -> CheckResult | bool:
        entry = github_status(state)
        if not github_ready(entry, reconcile=False):
            return False
        if not github_token_plaintext(entry):
            return True
        if github_plaintext_headless_ok(entry):
            return CheckResult("gh", "pass", "authenticated (headless 0600 hosts.yml)", condition="healthy")
        msg = "authenticated; token in plaintext hosts.yml: unlock the system keyring, then run gh auth logout and dot login github"
        return CheckResult("gh", "warn", msg, condition="insecure")

    configured = set(state.config.auth.login)
    checks: dict[str, tuple[str, bool, Callable[[], CheckResult | bool]]] = {
        "gh": ("gh", "github" in configured, github),
        "gcloud": ("gcloud", "gcp" in configured, lambda: gcloud_ready(state, GCLOUD_CLI_TOKEN)),
        "gcloud-adc": ("gcloud", "gcp" in configured, lambda: adc_ready(state)),
        "gws": ("gws", "workspace" in configured, lambda: provider_ready(state, "workspace")),
    }

    def run(item: tuple[str, tuple[str, bool, Callable[[], CheckResult | bool]]]) -> CheckResult:
        label, (tool, enabled, check) = item
        if not enabled:
            return CheckResult(label, "skip", "not configured in auth.login", condition="skipped")
        if (path := state.runner.which(tool)) is None:
            return CheckResult(label, "skip", f"{tool} not installed", condition="skipped")
        try:
            ready = check()
        except CommandTimeoutError:
            return CheckResult(label, "fail", "auth check timed out; state unknown", str(path), "broken")
        except (DotError, UsageError) as error:
            return CheckResult(label, "fail", f"auth check failed ({error})", str(path), "broken")
        except OSError:
            return CheckResult(label, "fail", "auth check failed; state unknown", str(path), "broken")
        if isinstance(ready, CheckResult):
            return replace(ready, path=str(path))
        st, msg, cond = (
            ("pass", "authenticated", "healthy") if ready else ("fail", "NOT authenticated", "unauthenticated")
        )
        return CheckResult(label, st, msg, str(path), cond)

    return run_parallel(state.runner, run, list(checks.items()), _PROBE_CONCURRENCY)


def _docker_results(state: State) -> list[CheckResult]:
    if (path := state.runner.which("docker")) is None:
        return [CheckResult("docker", "skip", "not installed (optional)", condition="skipped")]
    if isinstance(res := _probe(state, ["docker", "info"]), str):
        return [CheckResult("docker", "fail", f"service probe {res}", str(path), "broken")]
    st, msg, cond = ("pass", "running", "healthy") if res.returncode == 0 else ("warn", "not running", "stopped")
    return [CheckResult("docker", st, msg, str(path), cond)]


_PACKAGE_SOURCE_SUFFIXES = frozenset({".py", ".yaml"})


def _package_tree_digest(pkg_dir: Path) -> str:
    digest = hashlib.sha256()
    files = sorted(
        (p.relative_to(pkg_dir).as_posix(), p)
        for p in pkg_dir.rglob("*")
        if "__pycache__" not in p.parts and not p.is_symlink() and p.is_file() and p.suffix in _PACKAGE_SOURCE_SUFFIXES
    )
    for rel, path in files:
        digest.update(rel.encode("utf-8") + b"\0")
        digest.update(path.read_bytes() + b"\0")
    return digest.hexdigest()


def _dot_install_result(state: State) -> tuple[CheckResult, Path | None]:
    if state.runner.which("chezmoi") is None:
        return CheckResult("dot", "skip", "chezmoi not installed", condition="skipped"), None
    src_res = _probe(state, ["chezmoi", "source-path"])
    source_text = "" if isinstance(src_res, str) or src_res.returncode else src_res.stdout.strip()
    if not source_text or len(source_text.splitlines()) != 1:
        return CheckResult("dot", "warn", "could not resolve chezmoi source", condition="unknown"), None
    source, installed = Path(source_text), str(PACKAGE_DIRECTORY)
    source_pkg = source / "dot/src/fmind_dot"
    if not source_pkg.is_dir() or not (source / "dot/pyproject.toml").is_file():
        return CheckResult("dot", "skip", "chezmoi source is not a Python dot checkout", condition="skipped"), source
    if PACKAGE_DIRECTORY.parent.name == "src" and (PACKAGE_DIRECTORY.parents[1] / "pyproject.toml").is_file():
        msg = "running from a source checkout; check the deployed dot instead"
        return CheckResult("dot", "skip", msg, installed, "skipped"), source
    try:
        data = tomllib.loads((source / "dot/pyproject.toml").read_text(encoding="utf-8"))
        version = data.get("project", {}).get("version")
    except OSError, tomllib.TOMLDecodeError:
        return CheckResult("dot", "fail", "could not verify installed Python package", condition="broken"), source
    if version != __version__:
        return CheckResult("dot", "fail", "STALE: installed version differs from source", installed, "stale"), source
    try:
        if not PACKAGE_DIRECTORY.is_dir():
            return CheckResult("dot", "fail", "could not verify installed Python package", condition="broken"), source
        if _package_tree_digest(source_pkg) != _package_tree_digest(PACKAGE_DIRECTORY):
            msg = "STALE: installed package files differ from source; run mise run deploy"
            return CheckResult("dot", "fail", msg, installed, "stale"), source
    except OSError:
        return CheckResult("dot", "fail", "could not verify installed Python package", condition="broken"), source
    return CheckResult("dot", "pass", "installed Python package matches source", installed, "healthy"), source


def _chezmoi_config_result(state: State, source: Path) -> CheckResult | None:
    if not (source / ".chezmoi.toml.tmpl").is_file():
        return None
    if not (cfg := expand_path("~/.config/chezmoi/chezmoi.toml")).is_file():
        return None
    if state.runner.which("git") is None:
        return None
    res = _probe(state, ["git", "-C", str(source), "log", "-1", "--format=%ct", "--", ".chezmoi.toml.tmpl"])
    if isinstance(res, str) or res.returncode != 0:
        return None
    try:
        tmpl_ts = int(res.stdout.strip())
        cfg_mtime = int(cfg.stat().st_mtime)
    except ValueError, OSError:
        return None
    if tmpl_ts > cfg_mtime:
        return CheckResult(
            "chezmoi-config", "warn", "template updated since last init; run chezmoi init", str(cfg), "stale"
        )
    return CheckResult("chezmoi-config", "pass", "up to date with .chezmoi.toml.tmpl", str(cfg), "healthy")


def _git_head_commit(repo: Path) -> str | None:
    git_dir = repo / ".git"
    try:
        head = (git_dir / "HEAD").read_text(encoding="utf-8").strip()
    except OSError, UnicodeError:
        return None
    if not head:
        return None
    if not head.startswith("ref: "):
        return head
    ref = head.removeprefix("ref: ").strip()
    ref_file = git_dir / ref
    try:
        if ref_file.is_file():
            return ref_file.read_text(encoding="utf-8").strip() or None
        packed = git_dir / "packed-refs"
        if packed.is_file():
            for line in packed.read_text(encoding="utf-8").splitlines():
                if not line or line.startswith(("#", "^")):
                    continue
                sha, sep, name = line.partition(" ")
                if sep and name.strip() == ref:
                    return sha.strip() or None
    except OSError, UnicodeError:
        return None
    return None


def _nvim_plugins_result() -> CheckResult | None:
    lock = expand_path("~/.config/nvim/lazy-lock.json")
    lazy_dir = expand_path("~/.local/share/nvim/lazy")
    if not lock.is_file() or not lazy_dir.is_dir():
        return None
    try:
        data = json.loads(lock.read_text(encoding="utf-8"))
    except OSError, UnicodeError, json.JSONDecodeError:
        return CheckResult("nvim-plugins", "warn", "unreadable lazy-lock.json", str(lock), "broken")
    if not isinstance(data, dict):
        return CheckResult("nvim-plugins", "warn", "unreadable lazy-lock.json", str(lock), "broken")
    entries = [
        (name, meta["commit"])
        for name, meta in data.items()
        if isinstance(meta, dict) and isinstance(meta.get("commit"), str)
    ]
    if not entries:
        return None
    # LazyVim keeps disabled plugins in lazy-lock.json; compare installed checkouts only.
    installed = [(name, commit) for name, commit in entries if (lazy_dir / name).is_dir()]
    if not installed:
        return CheckResult("nvim-plugins", "warn", "no locked plugins installed; run mise run vim", str(lock), "stale")
    drifted = sum(1 for name, commit in installed if _git_head_commit(lazy_dir / name) != commit)
    if drifted:
        msg = f"{drifted}/{len(installed)} plugins out of sync with lazy-lock.json; run mise run vim"
        return CheckResult("nvim-plugins", "warn", msg, str(lock), "stale")
    return CheckResult("nvim-plugins", "pass", f"{len(installed)} plugins match lazy-lock.json", str(lock), "healthy")


def _install_results(state: State) -> list[CheckResult]:
    dot_result, source = _dot_install_result(state)
    results = [dot_result]
    if source is not None and (chezmoi_cfg := _chezmoi_config_result(state, source)) is not None:
        results.append(chezmoi_cfg)
    if (nvim := _nvim_plugins_result()) is not None:
        results.append(nvim)
    return results


def _inspect_agent(name: str) -> CheckResult:
    persona_path, skills_path = _AGENT_HOSTS[name]
    shared = expand_path(_SHARED_SKILLS)
    checks: list[tuple[str, bool]] = [
        ("persona", same_file(expand_path(persona_path), expand_path(_SHARED_PERSONA))),
        ("skills", same_file(expand_path(skills_path or _SHARED_SKILLS), shared) and any(shared.glob("*/SKILL.md"))),
    ]
    if reviewer_spec := _AGENT_REVIEWERS.get(name):
        rev_dir = expand_path(reviewer_spec[0])
        checks.append(("reviewers", rev_dir.is_dir() and any(rev_dir.glob(reviewer_spec[1]))))
    if problems := [lbl for lbl, ok in checks if not ok]:
        msg = f"discovery broken ({','.join(problems)}); run chezmoi apply --force"
        return CheckResult(name, "fail", msg, condition="broken")
    if name == "agy" and (isolation_issues := inspect_agy_isolation(shared)):
        return CheckResult(name, "warn", "; ".join(isolation_issues), condition="insecure")
    if name == "pi" and (pi_drift := inspect_pi_packages(expand_path("~"))):
        cond = "stale" if all(item.status in {"stale", "missing"} for item in pi_drift) else "broken"
        msg = f"pinned packages out of sync ({format_pi_package_drift(pi_drift)}); run pi update --extensions"
        return CheckResult(name, "fail", msg, condition=cond)
    return CheckResult(name, "pass", "persona, skills, and reviewers configured", condition="healthy")


_VM_STAT_PAGE_SIZE_RE = re.compile(r"page size of (\d+) bytes")
_VM_STAT_AVAILABLE_KEYS = frozenset({"Pages free", "Pages inactive", "Pages speculative"})


def _parse_vm_stat_bytes(text: str) -> int | None:
    if (match := _VM_STAT_PAGE_SIZE_RE.search(text)) is None:
        return None
    page_size = int(match.group(1))
    pages = 0
    matched = 0
    try:
        for line in text.splitlines():
            key, sep, value = line.partition(":")
            if sep and key.strip() in _VM_STAT_AVAILABLE_KEYS:
                pages += int(value.strip().rstrip("."))
                matched += 1
    except ValueError:
        return None
    return pages * page_size if matched else None


def available_memory_bytes(meminfo: Path | None = None) -> int | None:
    if meminfo is None:
        if sys.platform == "darwin":
            try:
                res = subprocess.run(
                    ["/usr/bin/vm_stat"],
                    stdin=subprocess.DEVNULL,
                    capture_output=True,
                    text=True,
                    check=False,
                    timeout=5,
                )
            except OSError, subprocess.SubprocessError:
                return None
            return _parse_vm_stat_bytes(res.stdout) if res.returncode == 0 else None
        if sys.platform != "linux":
            return None
        meminfo = Path("/proc/meminfo")
    try:
        return next(
            (
                int(ln.split()[1]) * 1024
                for ln in meminfo.read_text(encoding="utf-8").splitlines()
                if ln.startswith("MemAvailable:")
            ),
            None,
        )
    except OSError, ValueError, IndexError:
        return None


def _disk_results(paths: list[Path] | None = None) -> list[CheckResult]:
    tmpdir = os.environ.get("TMPDIR")
    # Inspect /var/tmp disk headroom (read-only statvfs; never creates files there).
    candidates = paths or [Path.cwd(), Path.home(), Path("/var/tmp"), *([Path(tmpdir)] if tmpdir else [])]  # noqa: S108
    devices: dict[int, list[str]] = {}
    results: list[CheckResult] = []
    seen: set[Path] = set()
    for candidate in candidates:
        try:
            if (path := candidate.resolve()) not in seen and path.is_dir():
                seen.add(path)
                devices.setdefault(path.stat().st_dev, []).append(str(path))
        except OSError as error:
            results.append(CheckResult("disk", "warn", f"inaccessible path: {error}", str(candidate)))
    for members in devices.values():
        try:
            free = shutil.disk_usage(members[0]).free / _GIB
            status = "fail" if free < _DISK_FAIL_GIB else "warn" if free < _DISK_WARN_GIB else "pass"
            results.append(CheckResult("disk", status, f"{free:.1f} GiB free", ", ".join(members)))
        except OSError as error:
            results.append(CheckResult("disk", "warn", f"disk usage unavailable: {error}", ", ".join(members)))
    return results


def headroom_results(paths: list[Path] | None = None, *, memory: int | None = None) -> list[CheckResult]:
    results = _disk_results(paths)
    avail = available_memory_bytes() if memory is None else memory
    if avail is None:
        return [*results, CheckResult("memory", "warn", "available memory unknown on this platform")]
    gibs = avail / _GIB
    mem = CheckResult("memory", "fail" if gibs < _MEMORY_FAIL_GIB else "pass", f"{gibs:.1f} GiB available")
    return [*results, mem]


def run_doctor(state: State, *, fix: bool, deep: bool = False) -> list[CheckResult]:
    names = list(_AGENT_HOSTS)
    remedy = "free disk space or verify with `dot doctor --headroom`"
    disk = [r if r.status == "pass" else replace(r, details=f"{r.details}; {remedy}") for r in _disk_results()]
    tasks: list[tuple[str, Callable[[], list[CheckResult]]]] = [
        ("docker", lambda: _docker_results(state)),
        ("tools", lambda: _tool_results(state)),
        ("install", lambda: _install_results(state)),
        ("agents", lambda: run_parallel(state.runner, _inspect_agent, names, len(names))),
    ]
    if deep:
        tasks.insert(0, ("auth", lambda: _auth_results(state)))
    probed = dict(run_parallel(state.runner, lambda item: (item[0], item[1]()), tasks, len(tasks)))
    sections = {
        "auth": probed.get("auth") or [CheckResult("authentication", "skip", "use --deep to probe providers")],
        "secrets": _secret_results(fix=fix),
        "docker": probed["docker"],
        "resources": disk,
        "tools": probed["tools"],
        "install": probed["install"],
        "agents": probed["agents"],
    }
    return [replace(item, group=group) for group, items in sections.items() for item in items]


def _attention_results(results: Sequence[CheckResult], *, quiet: bool) -> list[CheckResult]:
    return [i for i in results if i.status in {"fail", "warn"}] if quiet else list(results)


def _write_headroom(state: State, results: Sequence[CheckResult], *, as_json: bool, quiet: bool) -> None:
    shown = _attention_results(results, quiet=quiet)
    if as_json:
        payload = [replace(i, group="resources").payload() for i in shown]
        write_json(state.stdout, diagnostic_report("headroom", payload))
        return
    verdict = next((s.upper() for s in ("fail", "warn") if any(i.status == s for i in results)), "PASS")
    parts = [
        f"{r.name} {r.details}" + (f" ({r.path})" if r.path else "") + ("" if r.status == "pass" else f" [{r.status}]")
        for r in shown
    ]
    summary = "; ".join(parts) if parts else f"{len(results)} passed"
    lim = f" (limits: disk {_DISK_FAIL_GIB} GiB, warn {_DISK_WARN_GIB} GiB; memory {_MEMORY_FAIL_GIB} GiB)"
    badge = style(verdict, verdict.lower(), enabled=use_color(state.stdout, no_color=state.no_color))
    print(f"{badge} headroom: {summary}{'' if verdict == 'PASS' else lim}", file=state.stdout)


def _doctor_rows(results: Sequence[CheckResult], *, collapse_tools: bool) -> list[tuple[str, str, str, str]]:
    rows: list[tuple[str, str, str, str]] = []
    passed_tools = 0
    for item in results:
        if collapse_tools and item.group == "tools" and item.status == "pass":
            passed_tools += 1
            continue
        detail = f"{item.details} ({item.path})" if item.name == "disk" else item.details
        rows.append((item.group, item.name, item.status.upper(), detail))
    if passed_tools:
        insert_at = next((i for i, r in enumerate(rows) if r[0] in {"install", "agents"}), len(rows))
        rows.insert(insert_at, ("tools", f"tools ({passed_tools})", "PASS", "capability probes passed"))
    return rows


def _write_workstation_text(state: State, results: Sequence[CheckResult], *, quiet: bool) -> None:
    shown = _attention_results(results, quiet=quiet)
    if shown:
        rows = _doctor_rows(shown, collapse_tools=not quiet)

        def _tone(row_idx: int, col_idx: int, cell: str) -> str:
            if col_idx == 0:
                return "dim"
            if col_idx == 1:
                return "bold"
            if col_idx == 2:
                return cell.lower()
            return "dim" if rows[row_idx][2] == "SKIP" else ""

        write_table(
            state.stdout,
            ("GROUP", "CHECK", "STATUS", "DETAILS"),
            rows,
            cell_style=_tone,
            no_color=state.no_color,
            clip=True,
        )
    if quiet:
        verdict = next((s.upper() for s in ("fail", "warn") if any(i.status == s for i in results)), "PASS")
        labels = (("fail", "failed"), ("warn", "warned"), ("pass", "passed"), ("skip", "skipped"))
        counts = ((sum(1 for i in results if i.status == s), lbl) for s, lbl in labels)
        badge = style(verdict, verdict.lower(), enabled=use_color(state.stdout, no_color=state.no_color))
        print(f"{badge} doctor: {', '.join(f'{n} {lbl}' for n, lbl in counts if n)}", file=state.stdout)


def _doctor(state: State, args: argparse.Namespace) -> None:
    if args.headroom:
        if args.fix or args.deep:
            raise UsageError("--headroom cannot be combined with --fix or --deep")
        results = headroom_results()
        _write_headroom(state, results, as_json=args.as_json, quiet=args.quiet)
    else:
        _ = state.config
        progress = (
            status_line(state.stderr, "Running workstation & auth diagnostics...", no_color=state.no_color)
            if args.deep and not args.as_json
            else nullcontext()
        )
        with progress:
            results = run_doctor(state, fix=args.fix, deep=args.deep)
        if args.as_json:
            shown = _attention_results(results, quiet=args.quiet)
            write_json(state.stdout, diagnostic_report("workstation", [item.payload() for item in shown]))
        else:
            _write_workstation_text(state, results, quiet=args.quiet)
    if any(i.status == "fail" for i in results):
        raise SystemExit(1)
