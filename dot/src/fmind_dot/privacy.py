"""Workstation privacy scanner for emails, SSH comments, and local identifiers."""

from __future__ import annotations

import argparse
import json
import os
import re
import socket
import stat
import subprocess
import urllib.parse
from collections.abc import Callable
from pathlib import Path
from typing import TYPE_CHECKING, Any

lazy import yaml

from fmind_dot.config import env_path, yaml_error_location
from fmind_dot.errors import DotError
from fmind_dot.process import CommandResult, Runner, diagnostic_line, run_parallel
from fmind_dot.reporting import display_path, style, use_color, write_json, write_table

if TYPE_CHECKING:
    from fmind_dot.state import State

__all__ = [
    "EMAIL_PATTERN",
    "PRIVACY_SCHEMA",
    "is_allowed_email_domain",
    "privacy_findings",
    "scan_staged_blobs",
    "scan_text",
    "workstation_tokens",
]

PRIVACY_SCHEMA = "dot.privacy/v1"
_GIT_TIMEOUT_SECONDS = 30.0
_PRIVACY_CONCURRENCY = 8
_MAX_TEXT_BLOB_BYTES = 32 * 1024 * 1024
_NOT_A_GIT_REPO = "not a git repository (or any"

ALLOWED_EMAIL_DOMAINS = {
    "example.com",
    "example.edu",
    "example.iam.gserviceaccount.com",
    "example.net",
    "example.org",
    "fmind.ai",
    "fmind.dev",
    "github.com",
    "users.noreply.github.com",
}
ALLOWED_EMAIL_SUFFIXES = (
    ".fmind.dev",
    ".fmind.ai",
    ".example.com",
    ".example.org",
    ".example.net",
    ".example.edu",
    ".example",
    ".test",
    ".invalid",
    ".localhost",
)
EMAIL_PATTERN = re.compile(
    r"(?:(?<=\\n)|(?<=\\r)|(?<=\\t)|(?<![A-Za-z0-9._%+\\-]))"
    r"([A-Za-z0-9._%+-]+@([A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}))\b"
)
# SSH key comments default to user@hostname, which EMAIL_PATTERN misses without a dotted domain.
SSH_KEY_COMMENT_PATTERN = re.compile(
    r"(?:ssh-(?:ed25519|rsa|dss)|ecdsa-sha2-nistp\d+|sk-(?:ssh-ed25519|ecdsa-sha2-nistp256)@openssh\.com)"
    r"[ \t]+AAAA[A-Za-z0-9+/]*=*[ \t]+([^\s\"'\\]+)"
)
PRIVACY_SKIP_PATHS = {
    "dot/uv.lock",
    "dot_config/mise/mise.lock",
    "dot_config/nvim/lazy-lock.json",
    "mise.lock",
    "package-lock.json",
    "pnpm-lock.yaml",
    "uv.lock",
}
PRIVACY_SKIP_PREFIXES = (".mise/locks/", "dot_config/mise/exact_locks/")
SAFE_HOST_TOKENS = frozenset(
    {
        "accounts", "admin", "apps", "aws", "azure", "azuredatabricks", "blog", "chezmoi", "client", "clients",
        "cloud", "code", "codespace", "core", "courses", "customers", "darwin", "data", "databricks", "debian",
        "default", "demo", "desktop", "developer", "docs", "documents", "downloads", "droid", "example", "fmind",
        "gcp", "github", "gmail", "google", "googleapis", "gserviceaccount", "home", "hurier", "infra", "internal",
        "invalid", "linux", "local", "localdomain", "localhost", "macbook", "macos", "main", "mederic", "personal",
        "private", "prod", "production", "projects", "public", "repos", "root", "runner", "services", "share",
        "site", "staging", "test", "tests", "tools", "ubuntu", "user", "users", "vscode", "work", "workspace",
        "workspaces", "workstation",
    }
)  # fmt: skip
_DOMAIN_LABEL_RE = re.compile(r"^[a-z0-9-]+(?:\.[a-z0-9-]+)*$")
_EMAIL_HINT = "use fmind.dev, fmind.ai, or RFC 2606 domains (@example.com, @example.test)"
_SSH_HINT = "may name a machine or account; use an approved email such as git-signing@fmind.dev"
_HOST_HINT = (
    "from untracked host config; remove it, or list an already-public name"
    " under privacy.allowed_tokens in ~/.config/dot.yaml"
)


def is_allowed_email_domain(domain: str) -> bool:
    """Return True when a normalized email domain matches the approved public allowlist."""
    lowered = domain.lower().strip(".")
    if not _DOMAIN_LABEL_RE.fullmatch(lowered):
        return False
    return lowered in ALLOWED_EMAIL_DOMAINS or f".{lowered}".endswith(ALLOWED_EMAIL_SUFFIXES)


def _privacy_error(target: Path, why: str) -> ValueError:
    return ValueError(f"{target}: cannot load local privacy tokens; {why}")


def _listdir(directory: Path) -> list[Path] | None:
    try:
        return sorted(directory.iterdir())
    except FileNotFoundError:
        return None
    except OSError as error:
        raise _privacy_error(directory, f"fix permissions ({error.__class__.__name__})") from error


def _read_regular_text(path: Path) -> str | None:
    try:
        if not stat.S_ISREG(path.stat().st_mode):
            return None
        return path.read_text(encoding="utf-8")
    except FileNotFoundError:
        return None
    except (OSError, UnicodeError) as error:
        raise _privacy_error(path, f"fix or remove the file ({error.__class__.__name__})") from error


def _load_dot_yaml_mapping(dot_yaml: Path, *, required: bool = False) -> dict[str, Any] | None:
    try:
        raw_text = dot_yaml.read_text(encoding="utf-8")
    except FileNotFoundError as error:
        if required:
            raise _privacy_error(dot_yaml, "file not found") from error
        return None
    except (OSError, UnicodeError) as error:
        raise _privacy_error(dot_yaml, f"fix or remove the file ({error.__class__.__name__})") from error
    try:
        config = yaml.safe_load(raw_text)
    except yaml.YAMLError as error:
        loc = yaml_error_location(error) or "invalid YAML"
        raise _privacy_error(dot_yaml, f"fix or remove the file ({loc})") from error
    except RecursionError as error:
        raise _privacy_error(dot_yaml, f"fix or remove the file ({error.__class__.__name__})") from error
    if config is not None and not isinstance(config, dict):
        raise _privacy_error(dot_yaml, "expected a YAML mapping")
    return config


def _collect_dot_configs(home: Path, config_path: Path | None) -> list[dict[str, Any]]:
    cfg_dir = home / ".config"
    dot_paths: list[tuple[Path, bool]] = [
        (cfg_dir / "dot.yaml", False),
        *(
            (p, False)
            for p in _listdir(cfg_dir) or ()
            if p.name.startswith("dot.") and p.suffix == ".yaml" and p.name != "dot.yaml"
        ),
    ]
    explicit = config_path
    if (
        explicit is None
        and (env := os.environ.get("DOT_CONFIG_PATH", "").strip())
        and home.resolve() == Path.home().resolve()
    ):
        explicit = Path(env)
    if explicit is not None:
        try:
            dot_paths.append((explicit.expanduser(), True))
        except RuntimeError as error:
            raise _privacy_error(explicit, "invalid home prefix") from error
    required_by_path: dict[Path, bool] = {}
    for path, req in dot_paths:
        required_by_path[path] = required_by_path.get(path, False) or req
    return [c for p, req in required_by_path.items() if (c := _load_dot_yaml_mapping(p, required=req)) is not None]


def _add_path_tokens(val: str, add: Callable[[str], None]) -> None:
    for part in Path(val.rstrip("/")).parts:
        if part in {"/", "~"} or part.startswith("."):
            continue
        if any(c in part for c in "*?["):
            if prefix := re.split(r"[*?\[]", part, maxsplit=1)[0].strip("-_."):
                add(prefix)
        else:
            add(part)


def _add_email_domain_tokens(text: str, add: Callable[[str], None]) -> None:
    for match in EMAIL_PATTERN.finditer(text):
        if not is_allowed_email_domain(dom := match.group(2)):
            for item in (match.group(1), dom, *dom.split(".")[:-1]):
                add(item)


def _add_host_tokens(raw_url: str, add: Callable[[str], None], *, source: Path | None = None) -> None:
    if not (cleaned := raw_url.strip().strip("\"'")):
        return
    try:
        parsed = urllib.parse.urlsplit(cleaned if "://" in cleaned else f"https://{cleaned}")
    except ValueError as error:
        if source is not None:
            raise _privacy_error(source, "invalid host URL") from error
        return
    if not (host := (parsed.hostname or "").lower().strip(".")) or is_allowed_email_domain(host):
        return
    labels = [label for label in host.split(".") if label]
    for label in labels[:-1] if len(labels) > 1 else labels:
        add(label)


def _extract_dot_tokens(configs: list[dict[str, Any]], add: Callable[[str], None]) -> None:
    for cfg in configs:
        for section, key in (("pull", "directories"), ("trust", "github_owners"), ("trust", "agy_projects")):
            if not (isinstance(sec := cfg.get(section), dict) and isinstance(vals := sec.get(key), list)):
                continue
            for val in (v for v in vals if isinstance(v, str)):
                if key == "github_owners":
                    add(val)
                else:
                    _add_path_tokens(val, add)


def _extract_env_tokens(add: Callable[[str], None]) -> None:
    for env_key in (
        "ANTIGRAVITY_CLOUD_PROJECT",
        "GOOGLE_CLOUD_PROJECT",
        "CLOUDSDK_CORE_PROJECT",
        "GWS_PROJECT",
        "GOOGLE_CLOUD_QUOTA_PROJECT",
        "CLOUDSDK_BILLING_QUOTA_PROJECT",
    ):
        if val := os.environ.get(env_key, "").strip():
            add(val)
    if db_host := os.environ.get("DATABRICKS_HOST", "").strip():
        _add_host_tokens(db_host, add)


def _extract_agy_tokens(home: Path, add: Callable[[str], None]) -> None:
    agy_path = home / ".gemini/antigravity-cli/settings.json"
    if (agy_text := _read_regular_text(agy_path)) is None:
        return
    try:
        data = json.loads(agy_text)
    except (ValueError, RecursionError) as error:
        raise _privacy_error(agy_path, f"fix or remove the file ({error.__class__.__name__})") from error
    if (
        isinstance(data, dict)
        and isinstance(gcp := data.get("gcp"), dict)
        and isinstance(proj := gcp.get("project"), str)
    ):
        add(proj)


def _extract_cloud_tokens(home: Path, *, same_home: bool, add: Callable[[str], None]) -> None:
    gcloud_base = env_path("CLOUDSDK_CONFIG", home / ".config/gcloud") if same_home else home / ".config/gcloud"
    for path in _listdir(gcloud_base / "configurations") or ():
        if not path.name.startswith("config_"):
            continue
        add(path.name.removeprefix("config_"))
        if (text := _read_regular_text(path)) is None:
            continue
        for m in re.finditer(r"^\s*(?:project|quota_project)\s*=\s*(.+?)\s*$", text, re.MULTILINE):
            add(m.group(1).strip().strip("\"'"))
        for m in re.finditer(r"^\s*(?:account|impersonate_service_account)\s*=\s*(.+?)\s*$", text, re.MULTILINE):
            _add_email_domain_tokens(m.group(1), add)
    db_path = home / ".databrickscfg"
    if (db_text := _read_regular_text(db_path)) is not None:
        for m in re.finditer(r"^\s*\[([^\]]+)\]\s*$", db_text, re.MULTILINE):
            add(m.group(1).strip())
        for m in re.finditer(r"^\s*host\s*=\s*(.+?)\s*$", db_text, re.MULTILINE | re.IGNORECASE):
            _add_host_tokens(m.group(1), add, source=db_path)


def _extract_git_and_config_tokens(home: Path, add: Callable[[str], None]) -> None:
    for entry in _listdir(home / ".config") or ():
        if entry.name.startswith("gws-"):
            add(entry.name.removeprefix("gws-"))
        elif entry.name.startswith("dot.") and entry.name.endswith(".yaml") and entry.name != "dot.yaml":
            add(entry.name.removeprefix("dot.").removesuffix(".yaml"))
    skip_git = {"allowed_signers", "colors.gitconfig", "personal.gitconfig", "theme.gitconfig"}
    for path in [*(p for p in _listdir(home / ".config/git") or () if p.name not in skip_git), home / ".gitconfig"]:
        if (text := _read_regular_text(path)) is None:
            continue
        if path.name.startswith("config."):
            add(path.name.removeprefix("config."))
        _add_email_domain_tokens(text, add)
        for m in re.finditer(r"^\s*user\s*=\s*(.+?)\s*$", text, re.MULTILINE):
            add(m.group(1).strip().strip("\"'"))


def _extract_local_tokens(home: Path, configs: list[dict[str, Any]], add: Callable[[str], None]) -> None:
    _extract_dot_tokens(configs, add)
    same_home = home.resolve() == Path.home().resolve()
    if same_home:
        _extract_env_tokens(add)
    _extract_agy_tokens(home, add)
    _extract_cloud_tokens(home, same_home=same_home, add=add)
    _extract_git_and_config_tokens(home, add)


def workstation_tokens(home: Path, *, include_hostname: bool = False, config_path: Path | None = None) -> set[str]:
    """Extract non-public employer/workstation identifiers from untracked local config."""
    configs = _collect_dot_configs(home, config_path)
    safe = set(SAFE_HOST_TOKENS)
    for cfg in configs:
        if isinstance(priv := cfg.get("privacy"), dict) and isinstance(al := priv.get("allowed_tokens"), list):
            safe |= {e.strip().lower() for e in al if isinstance(e, str)}
    tokens: set[str] = set()

    def _add(candidate: str) -> None:
        if len(cleaned := candidate.strip().lower()) >= 4 and cleaned not in safe:
            tokens.add(cleaned)

    _add(home.name)
    _extract_local_tokens(home, configs, _add)
    if include_hostname:
        labels = [label for label in socket.gethostname().split(".") if label]
        for label in labels[:-1] if len(labels) > 1 else labels:
            _add(label)
    return tokens


def compile_token_pattern(
    home: Path, *, include_hostname: bool, config_path: Path | None
) -> tuple[re.Pattern[str] | None, list[str]]:
    """Compile a case-insensitive boundary regex for local workstation privacy tokens."""
    try:
        tokens = workstation_tokens(home, include_hostname=include_hostname, config_path=config_path)
    except ValueError as error:
        return None, [str(error)]
    if not tokens:
        return None, []
    escaped = "|".join(re.escape(t) for t in sorted(tokens, key=len, reverse=True))
    return re.compile(rf"(?<![A-Za-z0-9])(?:{escaped})(?![A-Za-z0-9])", re.IGNORECASE), []


def scan_path_label(rel: str, label: str, token_pat: re.Pattern[str] | None, *, kind: str = "path") -> list[str]:
    """Scan a file path or symlink target for unapproved email domains and local tokens."""
    findings = [
        f"{rel}: unapproved email domain {m.group(2)!r} in {kind} {label!r}; {_EMAIL_HINT}"
        for m in EMAIL_PATTERN.finditer(label)
        if not is_allowed_email_domain(m.group(2))
    ]
    if token_pat is not None:
        findings.extend(
            f"{rel}: {kind} contains local workstation identifier {token!r} {_HOST_HINT}"
            for token in dict.fromkeys(m.group(0) for m in token_pat.finditer(label))
        )
    return findings


def scan_text(rel: str, text: str, token_pat: re.Pattern[str] | None) -> list[str]:
    """Scan text content for unapproved emails, SSH key comments, and local identifiers."""
    findings = [
        f"{rel}: unapproved email domain {m.group(2)!r} in {m.group(1)!r}; {_EMAIL_HINT}"
        for m in EMAIL_PATTERN.finditer(text)
        if not is_allowed_email_domain(m.group(2))
    ]
    for m in SSH_KEY_COMMENT_PATTERN.finditer(text):
        local, _, dom = (comment := m.group(1)).rpartition("@")
        if not (local and is_allowed_email_domain(dom)):
            findings.append(f"{rel}: SSH key comment {comment!r} {_SSH_HINT}")
    if token_pat is not None:
        findings.extend(
            f"{rel}: contains local workstation identifier {token!r} {_HOST_HINT}"
            for token in dict.fromkeys(m.group(0) for m in token_pat.finditer(text))
        )
    return findings


def scan_blob_bytes(rel: str, raw: bytes, token_pat: re.Pattern[str] | None) -> list[str]:
    """Skip binary blobs and scan UTF-8 decoded bytes for privacy leaks."""
    if b"\x00" in raw[:8192]:
        return []
    try:
        text = raw.decode("utf-8")
    except UnicodeDecodeError:
        return []
    return scan_text(rel, text, token_pat)


def _run_git(runner: Runner, root: Path, *args: str, env_extra: dict[str, str] | None = None) -> CommandResult:
    env = {"LC_ALL": "C"} | (env_extra or {})
    return runner.run(["git", "-C", str(root), *args], env=env, timeout=_GIT_TIMEOUT_SECONDS, check=False)


def _git_error(action: str, detail: str) -> str:
    return f"git {action} failed ({detail}); fix repository state before publishing"


def _git_detail(res: CommandResult) -> str:
    return diagnostic_line(res.stderr) or f"exit {res.returncode}"


def _detect_git_worktree(runner: Runner, root: Path) -> tuple[bool, str | None]:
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
        if res.returncode == 0:
            return True, None
        if res.returncode != 1 or res.stderr.strip():
            return False, _git_error("rev-parse HEAD", _git_detail(res))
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
    for current, dirs, files in os.walk(
        root, onerror=lambda e: errors.append(f"{e.filename or root}: unreadable directory ({e.__class__.__name__})")
    ):
        dirs[:] = sorted(d for d in dirs if d != ".git")
        current_path = Path(current)
        relatives.extend((current_path / name).relative_to(root).as_posix() for name in sorted(files))
    return relatives, errors


def _check_identity_fields(
    prefix: str, identities: tuple[tuple[str, str, str], ...], token_pat: re.Pattern[str] | None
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


def _scan_pending_git_identity(
    runner: Runner, root: Path, token_pat: re.Pattern[str] | None, *, home: Path | None = None
) -> list[str]:
    env_extra = {"HOME": str(home)} if home is not None else None
    findings: list[str] = []
    identities: list[tuple[str, str, str]] = []
    for role, var in (("author", "GIT_AUTHOR_IDENT"), ("committer", "GIT_COMMITTER_IDENT")):
        try:
            res = _run_git(runner, root, "var", var, env_extra=env_extra)
        except (DotError, OSError) as error:
            findings.append(_git_error(f"var {var}", error.__class__.__name__))
            continue
        if res.returncode != 0:
            err_low = res.stderr.lower()
            if res.returncode == 128 and ("identity unknown" in err_low or "unable to auto-detect" in err_low):
                continue
            findings.append(_git_error(f"var {var}", _git_detail(res)))
            continue
        head, sep, _ = res.stdout.strip().rpartition(">")
        name, sep2, email = head.rpartition("<")
        if not (sep and sep2):
            findings.append(_git_error(f"var {var}", "unexpected git var output"))
            continue
        identities.append((role, email.strip(), name.strip()))
    findings.extend(_check_identity_fields("git staged identity", tuple(identities), token_pat))
    return findings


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
    if not log_res.stdout.endswith("\0") or len(fields := log_res.stdout[:-1].split("\0")) % 6 != 0:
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
        if token_pat is not None:
            findings.extend(
                f"{pre}: commit message contains local workstation identifier {token!r}"
                for token in dict.fromkeys(m.group(0) for m in token_pat.finditer(body))
            )
    return findings


def _binary_staged_paths(runner: Runner, root: Path) -> tuple[set[str], str | None]:
    try:
        res = _run_git(runner, root, "diff", "--cached", "--numstat", "-z", "--no-renames", "--relative", "--", ".")
    except (DotError, OSError) as error:
        return set(), _git_error("diff --cached --numstat", error.__class__.__name__)
    if res.returncode != 0:
        return set(), _git_error("diff --cached --numstat", _git_detail(res))
    binary: set[str] = set()
    for record in res.stdout.split("\0"):
        if record.startswith("-\t-\t"):
            binary.add(record[4:])
    return binary, None


def _read_staged_blob_bytes(runner: Runner, root: Path, sha: str) -> tuple[bytes | None, str | None]:
    if type(runner) is Runner:
        try:
            proc = subprocess.run(
                ["git", "-C", str(root), "cat-file", "blob", sha],  # noqa: S607
                env={**os.environ, "LC_ALL": "C"},
                stdin=subprocess.DEVNULL,
                capture_output=True,
                timeout=_GIT_TIMEOUT_SECONDS,
                check=False,
            )
        except (OSError, subprocess.SubprocessError) as error:
            return None, _git_error("cat-file blob", error.__class__.__name__)
        if proc.returncode != 0:
            detail = diagnostic_line(proc.stderr.decode("utf-8", errors="replace")) or f"exit {proc.returncode}"
            return None, _git_error("cat-file blob", detail)
        return proc.stdout, None
    try:
        blob = _run_git(runner, root, "cat-file", "blob", sha)
    except (DotError, OSError) as error:
        return None, _git_error("cat-file blob", error.__class__.__name__)
    if blob.returncode != 0:
        return None, _git_error("cat-file blob", _git_detail(blob))
    return blob.stdout.encode("utf-8"), None


def _scan_one_staged_blob(
    runner: Runner,
    root: Path,
    sha: str,
    rels: list[str],
    *,
    line: str,
    binary_paths: set[str],
    token_pat: re.Pattern[str] | None,
) -> list[str]:
    if line.endswith(" missing"):
        return [f"{rel}: unreadable staged blob (missing)" for rel in rels]
    parts = line.split()
    if len(parts) != 3 or parts[1] != "blob" or not (parts[2].isascii() and parts[2].isdigit()):
        return [f"{rels[0]}: unreadable staged blob (unexpected git cat-file header)"]
    size = int(parts[2])
    if size == 0:
        return []
    non_bin = [rel for rel in rels if rel not in binary_paths]
    if not non_bin:
        return []
    if size > _MAX_TEXT_BLOB_BYTES:
        return [f"{rel}: staged text blob exceeds size limit" for rel in non_bin]
    raw, err = _read_staged_blob_bytes(runner, root, sha)
    if err is not None:
        return [err]
    return [hit for rel in non_bin for hit in scan_blob_bytes(rel, raw or b"", token_pat)]


def scan_staged_blobs(
    runner: Runner, root: Path, blobs: list[tuple[str, str]], token_pat: re.Pattern[str] | None
) -> list[str]:
    """Batch-inspect staged Git blob sizes and scan non-binary UTF-8 blobs for privacy leaks."""
    if not blobs:
        return []
    grouped: dict[str, list[str]] = {}
    for rel, sha in sorted(blobs):
        grouped.setdefault(sha, []).append(rel)
    ordered_shas = list(grouped.items())
    try:
        meta = runner.run(
            ["git", "-C", str(root), "cat-file", "--batch-check"],
            input_text="".join(f"{sha}\n" for sha, _ in ordered_shas),
            env={"LC_ALL": "C"},
            timeout=_GIT_TIMEOUT_SECONDS,
            check=False,
        )
    except (DotError, OSError) as error:
        return [_git_error("cat-file --batch-check", error.__class__.__name__)]
    if meta.returncode != 0:
        return [_git_error("cat-file --batch-check", _git_detail(meta))]
    lines = meta.stdout.splitlines()
    if len(lines) != len(ordered_shas):
        return [_git_error("cat-file --batch-check", "unexpected output line count")]
    oversized = any(
        len(parts := line.split()) == 3
        and parts[1] == "blob"
        and parts[2].isascii()
        and parts[2].isdigit()
        and int(parts[2]) > _MAX_TEXT_BLOB_BYTES
        for line in lines
    )
    binary_paths: set[str] = set()
    if oversized:
        binary_paths, numstat_err = _binary_staged_paths(runner, root)
        if numstat_err is not None:
            return [numstat_err]
    return [
        hit
        for (sha, rels), line in zip(ordered_shas, lines, strict=True)
        for hit in _scan_one_staged_blob(
            runner, root, sha, rels, line=line, binary_paths=binary_paths, token_pat=token_pat
        )
    ]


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
        if rel in PRIVACY_SKIP_PATHS or rel.startswith(PRIVACY_SKIP_PREFIXES):
            continue
        findings.extend(scan_path_label(rel, rel, token_pat, kind="path"))
        if fields[1] in {"100644", "100755", "120000"}:
            blobs.append((rel, fields[3]))
    findings.extend(scan_staged_blobs(runner, root, blobs, token_pat))
    return findings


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
        return sorted(set(findings))
    has_git, relatives, list_errors = _list_target_files(runner, root)
    findings.extend(list_errors)
    for rel in sorted(relatives):
        if rel in PRIVACY_SKIP_PATHS or rel.startswith(PRIVACY_SKIP_PREFIXES):
            continue
        findings.extend(scan_path_label(rel, rel, token_pat, kind="path"))
        findings.extend(_scan_regular_file(root / rel, rel, token_pat))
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
            return (
                "bold"
                if c == 0
                else ("pass" if cell == "PASS" else "fail")
                if c == 1
                else ("dim" if cell == "0" else "fail")
            )

        write_table(
            state.stdout, ("TARGET", "STATUS", "FINDINGS"), rows, right=(2,), cell_style=_tone, no_color=state.no_color
        )
        color = use_color(state.stdout, no_color=state.no_color)
        for entry in (e for e in shown if not e["passed"]):
            state.stdout.write(f"\n{style(display_path(entry['path']), 'fail', enabled=color)}\n")
            state.stdout.writelines(f"  {finding}\n" for finding in entry["findings"])
    if not passed:
        raise SystemExit(1)
