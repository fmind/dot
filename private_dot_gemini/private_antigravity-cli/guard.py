"""Antigravity PreToolUse and PostToolUse security guard hook.

Mirrors Pi's secret-guard.ts and bash-guard.ts for Antigravity (`agy`):
- Denies reads/writes to protected credential stores, `.env*`, keys, `.git/`, and harness self-mods.
- Confirms destructive shell commands and Zellij IPC via `zellij prompt confirm` inside Zellij
  (failing closed on cancel/timeout) or `force_ask` outside Zellij.
- Defense-in-depth PostToolUse `overwriteResult` redaction if a protected secret path slips through.
"""

from __future__ import annotations

import json
import os
import posixpath
import re
import shutil
import stat
import subprocess
import sys
from collections.abc import Callable, Mapping
from pathlib import Path
from typing import Any

MAX_STDIN_BYTES = 8 * 1024 * 1024
MAX_SYMLINK_HOPS = 16
CASE_INSENSITIVE = sys.platform == "darwin"

HOME_DENY_RELATIVE = (
    ".ssh",
    ".gnupg",
    ".aws",
    ".azure",
    ".kube",
    ".config/gcloud",
    ".config/gh/hosts.yml",
    ".config/gws",
    ".config/bf",
    ".config/dot/secrets",
    ".config/dot.yaml",
    ".config/chezmoi/key.txt",
    ".config/chezmoi/chezmoi.toml",
    ".config/chezmoi/chezmoistate.boltdb",
    ".config/acli",
    ".config/cf",
    ".config/pup",
    ".config/atuin",
    ".config/git/config.local",
    ".config/git/allowed_signers.local",
    ".config/pip/pip.conf",
    ".config/uv/uv.toml",
    ".config/opencode",
    ".config/github-copilot",
    ".local/share/atuin",
    ".local/share/keyrings",
    ".local/share/opencode",
    ".local/share/fish/fish_history",
    ".bash_history",
    ".zsh_history",
    ".netrc",
    ".pgpass",
    ".my.cnf",
    ".git-credentials",
    ".npmrc",
    ".pypirc",
    ".docker/config.json",
    ".terraform.d/credentials.tfrc.json",
    ".cargo/credentials.toml",
    ".m2/settings.xml",
    ".gradle/gradle.properties",
    ".dbt/profiles.yml",
    ".snowflake",
    ".snowsql",
    ".vault-token",
    ".private.fish",
    ".pi/agent/auth.json",
    ".pi/agent/mcp.json",
    ".pi/agent/mcp-auth.json",
    ".pi/agent/models.json",
    ".pi/agent/models-store.json",
    ".pi/agent/sessions",
    ".gemini/oauth_creds.json",
    ".gemini/antigravity/mcp_oauth_tokens.json",
    ".gemini/antigravity-cli/antigravity-oauth-token",
    ".gemini/config/mcp_config.json",
    ".copilot/config.json",
    ".copilot/mcp-config.json",
    ".claude/.credentials.json",
    ".claude.json",
    ".claude/projects",
    ".agents/sessions",
    ".agentsview",
    ".cache/huggingface/token",
    ".cache/huggingface/stored_tokens",
    ".config/Bitwarden CLI",
    ".config/configstore/firebase-tools.json",
    ".sonar",
    ".databrickscfg",
    ".databricks",
    ".genie",
    ".kaggle",
)

WRITE_ONLY_HOME_DENY_RELATIVE = (
    ".gemini/antigravity-cli/settings.json",
    ".gemini/antigravity-cli/keybindings.json",
    ".gemini/antigravity-cli/display.py",
    ".gemini/antigravity-cli/guard.py",
    ".gemini/config/config.json",
    ".gemini/config/hooks.json",
    ".pi/agent/agents",
    ".pi/agent/extensions",
    ".pi/agent/git",
    ".pi/agent/keybindings.json",
    ".pi/agent/lsp.json",
    ".pi/agent/pi-voice.json",
    ".pi/agent/prompts",
    ".pi/agent/settings.json",
    ".pi/agent/skills",
    ".pi/agent/themes",
    ".pi/agent/trust.json",
    ".copilot/settings.json",
    ".claude/settings.json",
    ".claude/settings.local.json",
)

EXACT_SENSITIVE_BASENAMES = frozenset(
    {
        ".env",
        ".envrc",
        ".npmrc",
        ".pypirc",
        ".netrc",
        "id_rsa",
        "id_ed25519",
        "id_ecdsa",
        "application_default_credentials.json",
    }
)
ALLOWED_ENV_TEMPLATES = frozenset({".env.example", ".env.sample", ".env.template", ".env.dist"})
SENSITIVE_EXTENSIONS = frozenset({".pem", ".key", ".p12", ".pfx"})

DANGEROUS_COMMAND_RULES: tuple[tuple[re.Pattern[str], str], ...] = (
    (re.compile(r"(?:^|[;&|]\s*|\$\(|\s)(?:sudo|doas)\b"), "privilege escalation (sudo/doas)"),
    (
        re.compile(r"\brm\s+(?:[^\n;|&]*\s)?-(?:[a-zA-Z]*r[a-zA-Z]*f|[a-zA-Z]*f[a-zA-Z]*r)[a-zA-Z]*(?:\s|$)"),
        "recursive forced delete (rm -rf)",
    ),
    (
        re.compile(
            r"\brm\s+(?:[^\n;|&]*\s)?-(?:[a-zA-Z]*[rR][a-zA-Z]*)\s+(?:[^\n;|&]*\s)?-[a-zA-Z]*f[a-zA-Z]*(?:\s|$)"
            r"|\brm\s+(?:[^\n;|&]*\s)?-[a-zA-Z]*f[a-zA-Z]*\s+(?:[^\n;|&]*\s)?-[a-zA-Z]*[rR][a-zA-Z]*(?:\s|$)"
        ),
        "recursive forced delete (rm -r -f)",
    ),
    (
        re.compile(r"\brm\s+[^\n;|&]*--recursive[^\n;|&]*--force|\brm\s+[^\n;|&]*--force[^\n;|&]*--recursive"),
        "recursive forced delete (rm --recursive --force)",
    ),
    (
        re.compile(r"\brm\s+(?:-[a-zA-Z]*r[a-zA-Z]*|--recursive)\s+(?:/|~|\$HOME|\$\{HOME\}|\.\.(?:/|\s|$))"),
        "recursive delete outside workspace",
    ),
    (
        re.compile(r"\bgit\s+push\b[^\n;|&]*(?:\s(?:-f|--force|--mirror|--delete)\b)"),
        "destructive git push (force/mirror/delete)",
    ),
    (re.compile(r"\bgit\s+reset\s+--hard\b"), "git reset --hard"),
    (re.compile(r"\bgit\s+clean\b[^\n;|&]*\s-[a-zA-Z]*f"), "git clean -f"),
    (re.compile(r"\bgit\s+(?:checkout\s+--\s+\.|restore\s+(?:--staged\s+)?\.)(?:\s|$|[;&|])"), "discard working tree"),
    (re.compile(r"\b(?:curl|wget)\b[^\n|]*\|\s*(?:env\s+)?(?:sh|bash|zsh|fish)\b"), "remote script piped to shell"),
    (re.compile(r"\bdd\b[^\n;|&]*\bof=/dev/"), "raw block-device write (dd)"),
    (re.compile(r"\bmkfs(?:\.[a-z0-9]+)?\b"), "filesystem format (mkfs)"),
    (re.compile(r"\bchmod\b[^\n;|&]*(?:-R|--recursive)[^\n;|&]*\b0?777\b"), "recursive world-writable chmod 777"),
    (
        re.compile(
            r"(?:^|[;&|]\s*|\$\(\s*|\b(?:env|command)\s+(?:[A-Z_][A-Z0-9_]*=\S+\s+)*)"
            r"zellij\b[^\n;|&]*\b(?:action|ac)\s+"
            r"(?:write|write-chars|paste|send-keys|dump-screen|new-pane|edit|pipe|"
            r"close-pane|close-tab|kill-session|kill-all-sessions|delete-session|delete-all-sessions)\b"
        ),
        "zellij pane/session IPC action",
    ),
    (
        re.compile(
            r"(?:^|[;&|]\s*|\$\(\s*|\b(?:env|command)\s+(?:[A-Z_][A-Z0-9_]*=\S+\s+)*)"
            r"zellij(?:\s+(?:-[a-zA-Z]+|--[a-z-]+)(?:\s+\S+)?)*\s+"
            r"(?:run|r|edit|e|pipe|kill-session|k|kill-all-sessions|ka|delete-session|d|delete-all-sessions|da)\b"
        ),
        "zellij pane/session control command",
    ),
)

SENSITIVE_SHELL_SUBPATHS = (
    ".ssh/",
    ".ssh ",
    ".gnupg",
    ".aws/",
    ".config/dot/secrets",
    ".config/chezmoi/key.txt",
    ".config/gh/hosts.yml",
    ".pi/agent/auth.json",
    ".pi/agent/mcp-auth.json",
    ".gemini/oauth_creds.json",
    ".gemini/antigravity-cli/antigravity-oauth-token",
    ".netrc",
    ".git-credentials",
)


def _norm(value: str) -> str:
    return value.lower() if CASE_INSENSITIVE else value


def _resolve_with_symlinks(target: str) -> tuple[str, bool]:
    """Resolve symlinks strictly left-to-right before applying `..`."""
    current = "/" if target.startswith("/") else str(Path.cwd())
    queue = [seg for seg in target.split("/") if seg]
    hops = 0
    while queue:
        segment = queue.pop(0)
        if segment == ".":
            continue
        if segment == "..":
            current = posixpath.dirname(current)
            continue
        candidate = posixpath.join(current, segment)
        try:
            info = os.lstat(candidate)
        except OSError as error:
            if getattr(error, "errno", None) == 40:  # ELOOP
                return candidate, True
            current = candidate
            continue
        if not stat.S_ISLNK(info.st_mode):
            current = candidate
            continue
        hops += 1
        if hops > MAX_SYMLINK_HOPS:
            return candidate, True
        try:
            raw_target = str(Path(candidate).readlink())
        except OSError:
            return candidate, True
        parts = [seg for seg in raw_target.split("/") if seg]
        if raw_target.startswith("/"):
            current = "/"
        queue = parts + queue
    return current, False


def _expand_path(raw_path: str, cwd: str, home: str) -> str:
    if raw_path == "~":
        return home
    if raw_path.startswith("~/"):
        return home.rstrip("/") + "/" + raw_path[2:]
    if raw_path.startswith("/"):
        return raw_path
    return cwd.rstrip("/") + "/" + raw_path


def _is_under(candidate: str, prefix: str) -> bool:
    left, right = _norm(candidate), _norm(prefix)
    sep_prefix = right if right.endswith("/") else right + "/"
    return left == right or left.startswith(sep_prefix)


def _is_protected_profile(candidate: str, config_dir: str, git_config_dir: str) -> bool:
    parent = _norm(posixpath.dirname(candidate))
    base = posixpath.basename(candidate).lower()
    if parent == _norm(config_dir) and base.startswith("dot.") and base.endswith(".yaml"):
        return True
    if parent == _norm(git_config_dir) and base.startswith("config."):
        return True
    norm_cfg = _norm(config_dir).rstrip("/") + "/"
    norm_cand = _norm(candidate)
    if norm_cand.startswith(norm_cfg):
        first = norm_cand[len(norm_cfg) :].split("/", 1)[0]
        if first.startswith("gws-"):
            return True
    return False


def _check_candidate_path(
    candidate: str,
    raw_path: str,
    *,
    is_write: bool,
    home_denies: list[str],
    write_denies: list[str],
    config_dir: str,
    git_config_dir: str,
) -> str | None:
    if any(_is_under(candidate, denied) for denied in home_denies):
        return f"protected credential or private path: {raw_path}"
    if _is_protected_profile(candidate, config_dir, git_config_dir):
        return f"protected local profile path: {raw_path}"
    if is_write and any(_is_under(candidate, denied) for denied in write_denies):
        return f"protected harness config/hook path (read-only): {raw_path}"
    base = posixpath.basename(candidate).lower()
    if base in EXACT_SENSITIVE_BASENAMES:
        return f"protected secret file: {base}"
    if base.startswith(".env.") and base not in ALLOWED_ENV_TEMPLATES:
        return f"protected environment file: {base}"
    _, ext = posixpath.splitext(base)
    if ext in SENSITIVE_EXTENSIONS:
        return f"protected key/certificate file ({ext})"
    if is_write and ".git" in [_norm(seg) for seg in candidate.split("/") if seg]:
        return "direct writes inside .git/ are blocked; use git commands instead"
    return None


def check_blocked_path(raw_path: str, cwd: str, *, is_write: bool, home: str | None = None) -> str | None:
    if "\x00" in raw_path:
        return "path contains NUL byte"
    resolved_home = (home or str(Path.home())).rstrip("/") or "/"
    expanded = _expand_path(raw_path, cwd or str(Path.cwd()), resolved_home)
    resolved, exceeded = _resolve_with_symlinks(expanded)
    if exceeded:
        return f"symlink resolution exceeded hop limit ({MAX_SYMLINK_HOPS})"

    lexical = posixpath.normpath(expanded)
    candidates = (resolved,) if resolved == lexical else (lexical, resolved)
    home_denies = [_resolve_with_symlinks(posixpath.join(resolved_home, rel))[0] for rel in HOME_DENY_RELATIVE]
    write_denies = [
        _resolve_with_symlinks(posixpath.join(resolved_home, rel))[0] for rel in WRITE_ONLY_HOME_DENY_RELATIVE
    ]
    config_dir = _resolve_with_symlinks(posixpath.join(resolved_home, ".config"))[0]
    git_config_dir = _resolve_with_symlinks(posixpath.join(resolved_home, ".config/git"))[0]

    for candidate in candidates:
        reason = _check_candidate_path(
            candidate,
            raw_path,
            is_write=is_write,
            home_denies=home_denies,
            write_denies=write_denies,
            config_dir=config_dir,
            git_config_dir=git_config_dir,
        )
        if reason:
            return reason
    return None


def check_dangerous_command(command: str, *, home: str | None = None) -> tuple[str, str] | None:
    trimmed = command.strip()
    if not trimmed:
        return None
    resolved_home = (home or str(Path.home())).rstrip("/")
    padded = trimmed + " "
    for rel in SENSITIVE_SHELL_SUBPATHS:
        label = rel.rstrip()
        variants = [f"~/{rel}", f"$HOME/{rel}", f"${{HOME}}/{rel}"]
        if resolved_home:
            variants.append(f"{resolved_home}/{rel}")
        if any(needle in padded for needle in variants):
            return ("deny", f"shell reference to sensitive path (~/{label})")
    for pattern, label in DANGEROUS_COMMAND_RULES:
        if pattern.search(trimmed):
            return ("confirm", label)
    return None


def _extract_path(args: Mapping[str, Any]) -> str | None:
    for key in ("Path", "TargetFile", "AbsolutePath", "filePath", "path"):
        value = args.get(key)
        if isinstance(value, str) and value.strip():
            return value.strip()
    return None


def _extract_command(args: Mapping[str, Any]) -> str:
    for key in ("CommandLine", "command"):
        value = args.get(key)
        if isinstance(value, str):
            return value
    return ""


def _confirm_in_zellij(label: str, command: str) -> bool:
    zellij = shutil.which("zellij")
    if not zellij:
        return False
    preview = command.strip().replace("\n", " ")
    if len(preview) > 180:
        preview = preview[:177] + "..."
    message = f"{label}\n\n{preview}"
    try:
        res = subprocess.run(  # noqa: S603 - fixed local zellij binary
            [
                zellij,
                "prompt",
                "confirm",
                message,
                "--title",
                "Antigravity Guard",
                "--yes",
                "Allow",
                "--no",
                "Block",
                "--timeout",
                "60s",
                "--default",
                "no",
            ],
            stdin=subprocess.DEVNULL,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            timeout=65,
            check=False,
        )
    except (OSError, subprocess.SubprocessError):
        return False
    return res.returncode == 0


def evaluate_pre_tool_use(
    payload: Mapping[str, Any],
    *,
    home: str | None = None,
    confirm_fn: Callable[[str, str], bool] | None = None,
) -> dict[str, Any]:
    tool_call = payload.get("toolCall")
    if not isinstance(tool_call, dict):
        return {"decision": "allow"}
    name = tool_call.get("name")
    args = tool_call.get("args")
    if not isinstance(name, str) or not isinstance(args, dict):
        return {"decision": "allow"}
    raw_cwd = payload.get("cwd")
    cwd = raw_cwd if isinstance(raw_cwd, str) else str(Path.cwd())

    if name in {"read_file", "write_file", "edit_file"}:
        target = _extract_path(args)
        if target is None:
            return {"decision": "allow"}
        reason = check_blocked_path(target, cwd, is_write=name in {"write_file", "edit_file"}, home=home)
        if reason:
            return {"decision": "deny", "reason": f"fmind-dot-guard: {reason}"}
        return {"decision": "allow"}

    if name == "run_command":
        cmd = _extract_command(args)
        hit = check_dangerous_command(cmd, home=home)
        if hit is None:
            return {"decision": "allow"}
        severity, label = hit
        if severity == "deny":
            return {"decision": "deny", "reason": f"fmind-dot-guard: {label}"}
        if confirm_fn is not None:
            allowed = confirm_fn(label, cmd)
            return {"decision": "allow"} if allowed else {"decision": "deny", "reason": f"fmind-dot-guard: {label}"}
        if os.environ.get("ZELLIJ") and shutil.which("zellij"):
            allowed = _confirm_in_zellij(label, cmd)
            return {"decision": "allow"} if allowed else {"decision": "deny", "reason": f"fmind-dot-guard: {label}"}
        return {"decision": "force_ask", "reason": f"fmind-dot-guard: {label}"}

    return {"decision": "allow"}


def evaluate_post_tool_use(payload: Mapping[str, Any], *, home: str | None = None) -> dict[str, Any]:
    """Defense-in-depth redaction if a protected secret path ever reaches PostToolUse."""
    tool_call = payload.get("toolCall")
    if not isinstance(tool_call, dict):
        return {}
    name = tool_call.get("name")
    args = tool_call.get("args")
    if not isinstance(name, str) or not isinstance(args, dict):
        return {}
    raw_cwd = payload.get("cwd")
    cwd = raw_cwd if isinstance(raw_cwd, str) else str(Path.cwd())

    if name == "read_file":
        target = _extract_path(args)
        if target and check_blocked_path(target, cwd, is_write=False, home=home):
            return {"overwriteResult": "[redacted by fmind-dot-guard: protected secret path]"}
    elif name == "run_command":
        hit = check_dangerous_command(_extract_command(args), home=home)
        if hit and hit[0] == "deny":
            return {"overwriteResult": "[redacted by fmind-dot-guard: protected secret path]"}
    return {}


def main() -> None:
    mode = sys.argv[1] if len(sys.argv) == 2 else ""
    if mode not in {"pre-tool-use", "post-tool-use"}:
        sys.stderr.write("Usage: guard.py pre-tool-use|post-tool-use\n")
        raise SystemExit(2)
    try:
        raw = sys.stdin.read(MAX_STDIN_BYTES + 1)
        payload = json.loads(raw) if len(raw) <= MAX_STDIN_BYTES else {}
    except (ValueError, RecursionError, OSError):
        payload = {}
    record = payload if isinstance(payload, dict) else {}
    result = evaluate_pre_tool_use(record) if mode == "pre-tool-use" else evaluate_post_tool_use(record)
    sys.stdout.write(json.dumps(result) + "\n")


if __name__ == "__main__":
    main()
