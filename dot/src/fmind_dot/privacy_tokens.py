"""Privacy token extraction, email/SSH rules, and text/blob matching for `dot privacy`."""

from __future__ import annotations

import json
import os
import re
import socket
import stat
import urllib.parse
from collections.abc import Callable
from pathlib import Path
from typing import Any

lazy import yaml

from fmind_dot.config import env_path, yaml_error_location

ALLOWED_EMAIL_DOMAINS = {
    "fmind.dev",
    "fmind.ai",
    "github.com",
    "users.noreply.github.com",
    "example.iam.gserviceaccount.com",
    "example.com",
    "example.org",
    "example.net",
    "example.edu",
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
PRIVACY_SKIP_PREFIXES = (".mise/locks/", "dot_config/mise/locks/")
SAFE_HOST_TOKENS = {
    "accounts",
    "admin",
    "apps",
    "aws",
    "azure",
    "azuredatabricks",
    "blog",
    "chezmoi",
    "client",
    "clients",
    "cloud",
    "code",
    "codespace",
    "core",
    "courses",
    "customers",
    "darwin",
    "data",
    "databricks",
    "debian",
    "default",
    "demo",
    "desktop",
    "developer",
    "docs",
    "documents",
    "downloads",
    "droid",
    "example",
    "fmind",
    "gcp",
    "github",
    "gmail",
    "google",
    "googleapis",
    "gserviceaccount",
    "home",
    "hurier",
    "infra",
    "internal",
    "invalid",
    "linux",
    "local",
    "localdomain",
    "localhost",
    "macbook",
    "macos",
    "main",
    "mederic",
    "personal",
    "private",
    "prod",
    "production",
    "projects",
    "public",
    "repos",
    "root",
    "runner",
    "services",
    "share",
    "site",
    "staging",
    "test",
    "tests",
    "tools",
    "ubuntu",
    "user",
    "users",
    "vscode",
    "work",
    "workspace",
    "workspaces",
    "workstation",
}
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
    # The leading dot also accepts bare reserved names such as `test` or `localhost`.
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
        # Never format yaml.YAMLError directly: PyYAML embeds raw lines from untracked dot.yaml.
        loc = yaml_error_location(error) or "invalid YAML"
        raise _privacy_error(dot_yaml, f"fix or remove the file ({loc})") from error
    except RecursionError as error:
        raise _privacy_error(dot_yaml, f"fix or remove the file ({error.__class__.__name__})") from error
    if config is not None and not isinstance(config, dict):
        raise _privacy_error(dot_yaml, "expected a YAML mapping")
    return config


def _collect_dot_configs(home: Path, config_path: Path | None) -> list[dict[str, Any]]:
    cfg_dir = home / ".config"
    dot_files = [p for p in _listdir(cfg_dir) or () if p.name.startswith("dot.") and p.suffix == ".yaml"]
    dot_paths: list[tuple[Path, bool]] = [
        (cfg_dir / "dot.yaml", False),
        *((p, False) for p in dot_files if p.name != "dot.yaml"),
    ]
    raw_explicit = config_path
    if (
        raw_explicit is None
        and (env := os.environ.get("DOT_CONFIG_PATH", "").strip())
        and home.resolve() == Path.home().resolve()
    ):
        raw_explicit = Path(env)
    if raw_explicit is not None:
        try:
            dot_paths.append((raw_explicit.expanduser(), True))
        except RuntimeError as error:
            raise _privacy_error(raw_explicit, "invalid home prefix") from error
    required_by_path: dict[Path, bool] = {}
    for path, req in dot_paths:
        required_by_path[path] = required_by_path.get(path, False) or req
    return [
        cfg for path, req in required_by_path.items() if (cfg := _load_dot_yaml_mapping(path, required=req)) is not None
    ]


def _add_path_tokens(val: str, add: Callable[[str], None]) -> None:
    for part in Path(val.rstrip("/")).parts:
        if part in {"/", "~"} or part.startswith("."):
            continue
        if any(c in part for c in "*?["):
            if prefix := re.split(r"[*?\[]", part, maxsplit=1)[0].strip("-_."):
                add(prefix)
        else:
            add(part)


def _extract_dot_config_tokens(configs: list[dict[str, Any]], add: Callable[[str], None]) -> None:
    for cfg in configs:
        for section, key in (("pull", "directories"), ("trust", "github_owners"), ("trust", "agy_projects")):
            if not (isinstance(sec := cfg.get(section), dict) and isinstance(vals := sec.get(key), list)):
                continue
            for val in (v for v in vals if isinstance(v, str)):
                if key in {"directories", "agy_projects"}:
                    _add_path_tokens(val, add)
                else:
                    add(val)


def _add_email_domain_tokens(text: str, add: Callable[[str], None]) -> None:
    for match in EMAIL_PATTERN.finditer(text):
        if not is_allowed_email_domain(dom := match.group(2)):
            for item in (match.group(1), dom, *dom.split(".")[:-1]):
                add(item)


def _add_host_tokens(raw_url: str, add: Callable[[str], None], *, source: Path | None = None) -> None:
    cleaned = raw_url.strip().strip("\"'")
    if not cleaned:
        return
    try:
        parsed = urllib.parse.urlsplit(cleaned if "://" in cleaned else f"https://{cleaned}")
    except ValueError as error:
        if source is not None:
            raise _privacy_error(source, "invalid host URL") from error
        return
    host = (parsed.hostname or "").lower().strip(".")
    if not host or is_allowed_email_domain(host):
        return
    labels = [label for label in host.split(".") if label]
    for label in labels[:-1] if len(labels) > 1 else labels:
        add(label)


def _extract_agy_project_token(home: Path, add: Callable[[str], None]) -> None:
    settings_path = home / ".gemini/antigravity-cli/settings.json"
    try:
        if not stat.S_ISREG(settings_path.stat().st_mode):
            return
        data = json.loads(settings_path.read_text(encoding="utf-8"))
    except FileNotFoundError:
        return
    except (OSError, UnicodeError, ValueError, RecursionError) as error:
        raise _privacy_error(settings_path, f"fix or remove the file ({error.__class__.__name__})") from error
    if (
        isinstance(data, dict)
        and isinstance(gcp := data.get("gcp"), dict)
        and isinstance(proj := gcp.get("project"), str)
    ):
        add(proj)


def _extract_gcloud_project_tokens(home: Path, add: Callable[[str], None]) -> None:
    base_dir = (
        env_path("CLOUDSDK_CONFIG", home / ".config/gcloud")
        if home.resolve() == Path.home().resolve()
        else home / ".config/gcloud"
    )
    gcloud_dir = base_dir / "configurations"
    for path in _listdir(gcloud_dir) or ():
        if not path.name.startswith("config_"):
            continue
        add(path.name.removeprefix("config_"))
        try:
            if not stat.S_ISREG(path.stat().st_mode):
                continue
            text = path.read_text(encoding="utf-8")
        except FileNotFoundError:
            continue
        except (OSError, UnicodeError) as error:
            raise _privacy_error(path, f"fix or remove the file ({error.__class__.__name__})") from error
        for match in re.finditer(r"^\s*(?:project|quota_project)\s*=\s*(.+?)\s*$", text, re.MULTILINE):
            add(match.group(1).strip().strip("\"'"))
        for match in re.finditer(r"^\s*(?:account|impersonate_service_account)\s*=\s*(.+?)\s*$", text, re.MULTILINE):
            _add_email_domain_tokens(match.group(1), add)


def _extract_databricks_tokens(home: Path, add: Callable[[str], None]) -> None:
    cfg_path = home / ".databrickscfg"
    try:
        if not stat.S_ISREG(cfg_path.stat().st_mode):
            return
        text = cfg_path.read_text(encoding="utf-8")
    except FileNotFoundError:
        return
    except (OSError, UnicodeError) as error:
        raise _privacy_error(cfg_path, f"fix or remove the file ({error.__class__.__name__})") from error
    for match in re.finditer(r"^\s*\[([^\]]+)\]\s*$", text, re.MULTILINE):
        add(match.group(1).strip())
    for match in re.finditer(r"^\s*host\s*=\s*(.+?)\s*$", text, re.MULTILINE | re.IGNORECASE):
        _add_host_tokens(match.group(1), add, source=cfg_path)


def _extract_cloud_project_tokens(home: Path, add: Callable[[str], None]) -> None:
    if home.resolve() == Path.home().resolve():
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
    _extract_agy_project_token(home, add)
    _extract_gcloud_project_tokens(home, add)
    _extract_databricks_tokens(home, add)


def _extract_git_tokens(home: Path, add: Callable[[str], None]) -> None:
    skip = {"allowed_signers", "colors.gitconfig", "personal.gitconfig", "theme.gitconfig"}
    git_configs = [p for p in _listdir(home / ".config/git") or () if p.name not in skip]
    git_configs.append(home / ".gitconfig")
    for path in git_configs:
        try:
            if not stat.S_ISREG(path.stat().st_mode):
                continue
            text = path.read_text(encoding="utf-8")
        except FileNotFoundError:
            continue
        except (OSError, UnicodeError) as error:
            raise _privacy_error(path, f"fix or remove the file ({error.__class__.__name__})") from error
        if path.name.startswith("config."):
            add(path.name.removeprefix("config."))
        _add_email_domain_tokens(text, add)
        for user_match in re.finditer(r"^\s*user\s*=\s*(.+?)\s*$", text, re.MULTILINE):
            add(user_match.group(1).strip().strip("\"'"))


def workstation_tokens(
    home: Path,
    *,
    include_hostname: bool = False,
    config_path: Path | None = None,
) -> set[str]:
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
    _extract_dot_config_tokens(configs, _add)
    _extract_cloud_project_tokens(home, _add)
    for entry in _listdir(home / ".config") or ():
        if entry.name.startswith("gws-"):
            _add(entry.name.removeprefix("gws-"))
        elif entry.name.startswith("dot.") and entry.name.endswith(".yaml") and entry.name != "dot.yaml":
            _add(entry.name.removeprefix("dot.").removesuffix(".yaml"))
    _extract_git_tokens(home, _add)
    if include_hostname:
        labels = [label for label in socket.gethostname().split(".") if label]
        for label in labels[:-1] if len(labels) > 1 else labels:
            _add(label)
    return tokens


def compile_token_pattern(
    home: Path,
    *,
    include_hostname: bool,
    config_path: Path | None,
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
    findings: list[str] = []
    bad = [m for m in EMAIL_PATTERN.finditer(label) if not is_allowed_email_domain(m.group(2))]
    findings.extend(f"{rel}: unapproved email domain {m.group(2)!r} in {kind} {label!r}; {_EMAIL_HINT}" for m in bad)
    if token_pat is not None:
        findings.extend(
            f"{rel}: {kind} contains local workstation identifier {token!r} {_HOST_HINT}"
            for token in dict.fromkeys(m.group(0) for m in token_pat.finditer(label))
        )
    return findings


def scan_text(rel: str, text: str, token_pat: re.Pattern[str] | None) -> list[str]:
    """Scan text content for unapproved emails, SSH key comments, and local identifiers."""
    findings: list[str] = []
    bad = [m for m in EMAIL_PATTERN.finditer(text) if not is_allowed_email_domain(m.group(2))]
    findings.extend(f"{rel}: unapproved email domain {m.group(2)!r} in {m.group(1)!r}; {_EMAIL_HINT}" for m in bad)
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
