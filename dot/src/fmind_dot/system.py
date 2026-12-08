"""Workstation diagnostics and installation freshness."""

import argparse
import hashlib
import os
import re
import shutil
import stat
import subprocess
import sys
import tomllib
from collections.abc import Callable, Sequence
from contextlib import nullcontext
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
from fmind_dot.config import expand_path, policy
from fmind_dot.errors import CommandTimeoutError, DotError, UsageError
from fmind_dot.pi_packages import format_pi_package_drift, inspect_pi_packages
from fmind_dot.process import CommandResult, diagnostic_line, run_parallel
from fmind_dot.reporting import diagnostic_report, status_line, style, use_color, write_json, write_table
from fmind_dot.state import State

_GIB = 1024**3
_DISK_FAIL_GIB, _DISK_WARN_GIB, _MEMORY_FAIL_GIB = 10, 20, 1
_PROBE_CONCURRENCY = 4
_SIGNING_PRIVATE_KEY, _SIGNING_PUBLIC_KEY = "~/.ssh/id_ed25519_signing", "~/.ssh/id_ed25519_signing.pub"
DOCTOR_SECRETS = (_SIGNING_PRIVATE_KEY,)
_OPTIONAL_SECRETS = ("~/.private.fish", "~/.pi/agent/auth.json", "~/.pi/agent/mcp-auth.json")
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


def _secret_results(*, fix: bool) -> list[CheckResult]:
    results = [_inspect_secret(secret, fix=fix) for secret in DOCTOR_SECRETS]
    if expand_path(_SIGNING_PRIVATE_KEY).is_file() and not expand_path(_SIGNING_PUBLIC_KEY).is_file():
        results.append(CheckResult(_SIGNING_PUBLIC_KEY, "warn", "MISSING"))
    results.extend(
        _inspect_secret(secret, fix=fix) for secret in _OPTIONAL_SECRETS if os.path.lexists(expand_path(secret))
    )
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


def _install_results(state: State) -> list[CheckResult]:
    if state.runner.which("chezmoi") is None:
        return [CheckResult("dot", "skip", "chezmoi not installed", condition="skipped")]
    src_res = _probe(state, ["chezmoi", "source-path"])
    source_text = "" if isinstance(src_res, str) or src_res.returncode else src_res.stdout.strip()
    if not source_text or len(source_text.splitlines()) != 1:
        return [CheckResult("dot", "warn", "could not resolve chezmoi source", condition="unknown")]
    source, installed = Path(source_text), str(PACKAGE_DIRECTORY)
    source_pkg = source / "dot/src/fmind_dot"
    if not source_pkg.is_dir() or not (source / "dot/pyproject.toml").is_file():
        return [CheckResult("dot", "skip", "chezmoi source is not a Python dot checkout", condition="skipped")]
    if PACKAGE_DIRECTORY.parent.name == "src" and (PACKAGE_DIRECTORY.parents[1] / "pyproject.toml").is_file():
        msg = "running from a source checkout; check the deployed dot instead"
        return [CheckResult("dot", "skip", msg, installed, "skipped")]
    try:
        data = tomllib.loads((source / "dot/pyproject.toml").read_text(encoding="utf-8"))
        version = data.get("project", {}).get("version")
    except OSError, tomllib.TOMLDecodeError:
        return [CheckResult("dot", "fail", "could not verify installed Python package", condition="broken")]
    if version != __version__:
        return [CheckResult("dot", "fail", "STALE: installed version differs from source", installed, "stale")]
    try:
        if not PACKAGE_DIRECTORY.is_dir():
            return [CheckResult("dot", "fail", "could not verify installed Python package", condition="broken")]
        if _package_tree_digest(source_pkg) != _package_tree_digest(PACKAGE_DIRECTORY):
            msg = "STALE: installed package files differ from source; run mise run deploy"
            return [CheckResult("dot", "fail", msg, installed, "stale")]
    except OSError:
        return [CheckResult("dot", "fail", "could not verify installed Python package", condition="broken")]
    return [CheckResult("dot", "pass", "installed Python package matches source", installed, "healthy")]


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
