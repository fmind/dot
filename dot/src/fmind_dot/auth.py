"""Provider-owned authentication with bounded readiness probes."""

import argparse
import os
import shlex
import stat
from collections.abc import Callable, Collection, Sequence
from pathlib import Path
from typing import Any

from fmind_dot.auth_probes import (
    GCLOUD_CLI_TOKEN,
    GITHUB_HOST,
    adc_cmd,
    adc_ready,
    gcloud_ready,
    github_plaintext_headless_ok,
    github_ready,
    github_status,
    github_token_plaintext,
    is_headless_ssh,
    workspace_ready,
)
from fmind_dot.config import (
    GITHUB_FORBIDDEN_SCOPES,
    GITHUB_REMOVE_SCOPES,
    GITHUB_SCOPES,
    SCOPE_RE,
    WORKSPACE_FORBIDDEN_SCOPES,
    WORKSPACE_SCOPE_LIMIT,
    LoginProvider,
    env_path,
    expand_google_scope,
    is_valid_google_scope,
)
from fmind_dot.errors import DotError, UsageError
from fmind_dot.process import run_parallel
from fmind_dot.reporting import is_tty, style, use_color
from fmind_dot.state import State, require_tools

LOGIN_ORDER: tuple[LoginProvider, ...] = ("github", "gcp", "workspace")
_PROVIDER_TOOL: dict[LoginProvider, str] = {"github": "gh", "gcp": "gcloud", "workspace": "gws"}


def _require_tty(state: State, tool: str) -> None:
    """Fail closed before mutating state when interactive authentication lacks a terminal."""
    if state.runner.requires_tty and not (is_tty(state.stdin) and is_tty(state.stdout)):
        raise DotError(
            f"interactive authentication for {tool} requires a terminal (TTY); run in a terminal or use --check / --dry-run"
        )


def execute(state: State, args: Sequence[str]) -> None:
    """Run an interactive auth command and invalidate cached readiness probes."""
    require_tools(state, [list(args)])
    _require_tty(state, args[0])
    try:
        code = state.runner.interactive(args, stdin=state.stdin, stdout=state.stdout, stderr=state.stderr)
        if code != 0:
            raise DotError(f"command failed ({code}): {args[0]}")
    finally:
        state.clear_probes()


def _notice(state: State, message: str, tone: str) -> None:
    print(style(message, tone, enabled=use_color(state.stderr, no_color=state.no_color)), file=state.stderr)


def _dry_run(state: State, *commands: Sequence[str]) -> None:
    """Print shell-quoted dry-run commands to stdout."""
    prompt = style("$", "dim", enabled=use_color(state.stdout, no_color=state.no_color))
    for args in commands:
        state.stdout.write(f"{prompt} {shlex.join(args)}\n")


def _reject_env(names: Sequence[str], message: str) -> None:
    """Fail when an overriding credential environment variable is active."""
    if any(os.environ.get(n) for n in names):
        raise DotError(message)


def one_off_scopes(
    grants: Sequence[str],
    configured: Sequence[str],
    *,
    expand: Callable[[str], str] | None = None,
    validate: Callable[[str], bool] | None = None,
    forbidden: Collection[str] = (),
) -> list[str]:
    """Validate and deduplicate one-off `--grant` scopes against configured defaults."""
    forbidden_lower = {f.lower() for f in forbidden}
    scopes: list[str] = []
    for grant in grants:
        if not SCOPE_RE.fullmatch(grant):
            raise UsageError(f"--grant: invalid scope {grant!r}")
        scope = expand(grant) if expand else grant
        valid = validate(scope) if validate else bool(SCOPE_RE.fullmatch(scope))
        if not valid:
            raise UsageError(f"--grant: invalid scope {grant!r}")
        if scope.lower() in forbidden_lower:
            raise UsageError(f"--grant: scope {grant!r} is forbidden by security policy")
        if scope not in configured and scope not in scopes:
            scopes.append(scope)
    return scopes


def _warn_plaintext(state: State, entry: dict[str, Any] | None) -> None:
    """Warn on stderr if GitHub CLI stores its token in plaintext hosts.yml."""
    if github_token_plaintext(entry) and not github_plaintext_headless_ok(entry):
        msg = "Warning: the GitHub token is stored in plaintext hosts.yml; unlock the system keyring, then run gh auth logout and dot login github to move it to the keyring."
        _notice(state, msg, "warn")


def _tighten_secret_dir(directory: Path) -> None:
    """Enforce 0700 on a credential directory and 0600 on its regular files without following symlinks."""
    dir_flags = os.O_RDONLY | getattr(os, "O_DIRECTORY", 0) | os.O_NOFOLLOW | os.O_NONBLOCK
    try:
        dir_fd = os.open(directory, dir_flags)
    except OSError:
        return
    try:
        dir_info = os.fstat(dir_fd)
        if not stat.S_ISDIR(dir_info.st_mode) or dir_info.st_uid != os.getuid():
            return
        if stat.S_IMODE(dir_info.st_mode) & ~0o700:
            os.fchmod(dir_fd, 0o700)
    except OSError:
        return
    finally:
        os.close(dir_fd)
    try:
        entries = list(directory.iterdir())
    except OSError:
        return
    file_flags = os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK
    for entry in entries:
        try:
            fd = os.open(entry, file_flags)
        except OSError:
            continue
        try:
            info = os.fstat(fd)
            if stat.S_ISREG(info.st_mode) and info.st_uid == os.getuid() and stat.S_IMODE(info.st_mode) & ~0o600:
                os.fchmod(fd, 0o600)
        except OSError:
            pass
        finally:
            os.close(fd)


def login_workspace(
    state: State,
    *,
    force: bool = False,
    dry_run: bool = False,
    grants: Sequence[str] = (),
) -> None:
    configured = state.config.auth.workspace.scopes
    extra = one_off_scopes(
        grants,
        configured,
        expand=expand_google_scope,
        validate=is_valid_google_scope,
        forbidden=WORKSPACE_FORBIDDEN_SCOPES,
    )
    if len(configured) + len(extra) > WORKSPACE_SCOPE_LIMIT:
        raise DotError(
            f"Workspace login would request {len(configured) + len(extra)} scopes, exceeding the {WORKSPACE_SCOPE_LIMIT}-scope limit"
        )
    args = ["gws", "auth", "login", "--scopes", ",".join([*configured, *extra])]
    if dry_run:
        _dry_run(state, args)
        return
    _reject_env(
        ("GOOGLE_WORKSPACE_CLI_TOKEN", "GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE"),
        "external Workspace credentials override stored OAuth; unset GOOGLE_WORKSPACE_CLI_TOKEN or GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE before using dot login workspace",
    )
    if not force and workspace_ready(state, extra):
        _notice(state, "Workspace is already authenticated with the requested scopes.", "pass")
        return
    require_tools(state, [args])
    _require_tty(state, args[0])
    if is_headless_ssh():
        _notice(
            state,
            "Headless SSH detected: if OAuth redirects to localhost:<PORT>, run `curl -fsS '<URL>'` on this host.",
            "warn",
        )
    execute(state, args)
    config_dir = env_path("GOOGLE_WORKSPACE_CLI_CONFIG_DIR", Path.home() / ".config" / "gws")
    for name in ("token_cache.json", "sa_token_cache.json"):
        (config_dir / name).unlink(missing_ok=True)
    _tighten_secret_dir(config_dir)
    if not workspace_ready(state, extra):
        raise DotError("Workspace login did not satisfy the requested scopes; inspect gws auth status and retry")
    if extra:
        _notice(
            state,
            f"One-off Workspace scopes granted: {', '.join(extra)}. Run dot login workspace --force to reset.",
            "warn",
        )


def login_github(
    state: State,
    *,
    force: bool = False,
    dry_run: bool = False,
    grants: Sequence[str] = (),
    reconcile: bool | None = None,
) -> None:
    reconcile_scopes = not grants if reconcile is None else reconcile
    extra = [] if reconcile_scopes else one_off_scopes(grants, GITHUB_SCOPES, forbidden=GITHUB_FORBIDDEN_SCOPES)
    args = ["gh", "auth", "login", "--hostname", GITHUB_HOST, "--scopes", ",".join([*GITHUB_SCOPES, *extra])]
    remove_list = GITHUB_REMOVE_SCOPES if reconcile_scopes else tuple(sorted(GITHUB_FORBIDDEN_SCOPES))
    remove = ["--remove-scopes", ",".join(remove_list)]
    refresh, web = ["gh", "auth", "refresh", *args[3:], "--clipboard", *remove], [*args, "--web", "--clipboard"]
    if dry_run:
        _dry_run(state, web, refresh)
        return
    entry = None if force else github_status(state)
    if not force and github_ready(entry, reconcile=reconcile_scopes, grants=extra):
        _notice(state, "GitHub is already authenticated with the requested scope policy.", "pass")
        _warn_plaintext(state, entry)
        return
    _reject_env(
        ("GH_TOKEN", "GITHUB_TOKEN"), "an environment token controls GitHub authentication; update or unset it first"
    )
    if entry is None:
        execute(state, web)
        entry = github_status(state)
    if not github_ready(entry, reconcile=reconcile_scopes, grants=extra):
        execute(state, refresh)
        entry = github_status(state)
    if not github_ready(entry, reconcile=reconcile_scopes, grants=extra):
        msg = "GitHub authentication did not satisfy the requested scope policy; inspect gh auth status and retry"
        raise DotError(msg)
    _warn_plaintext(state, entry)
    if extra:
        msg = f"One-off GitHub scopes granted: {', '.join(extra)}; run dot login github to restore defaults."
        _notice(state, msg, "warn")


def login_gcp(state: State, *, force: bool = False, dry_run: bool = False) -> None:
    browser_flag = ["--no-launch-browser"] if is_headless_ssh() else []
    cli, adc = ["gcloud", "auth", "login", *browser_flag], [*adc_cmd("login"), *browser_flag]
    if dry_run:
        _dry_run(state, cli, adc)
        return
    cli_ok, adc_ok = not force and gcloud_ready(state, GCLOUD_CLI_TOKEN), not force and adc_ready(state)
    if cli_ok and adc_ok:
        _notice(state, "Google Cloud CLI and ADC already provide usable credentials.", "pass")
        return
    _reject_env(
        ("GOOGLE_APPLICATION_CREDENTIALS", "CLOUDSDK_AUTH_CREDENTIAL_FILE_OVERRIDE", "CLOUDSDK_AUTH_ACCESS_TOKEN"),
        "external credentials override Google Cloud or ADC; repair or unset the override before OAuth login",
    )
    if not cli_ok:
        execute(state, cli)
    if not adc_ok:
        execute(state, adc)
    if not (gcloud_ready(state, GCLOUD_CLI_TOKEN) and adc_ready(state)):
        msg = "Google Cloud login did not provide usable CLI and ADC credentials; inspect gcloud auth and retry"
        raise DotError(msg)


def provider_ready(state: State, provider: LoginProvider, *, reconcile: bool = False) -> bool:
    if provider == "github":
        return github_ready(github_status(state), reconcile=reconcile)
    if provider == "gcp":
        return gcloud_ready(state, GCLOUD_CLI_TOKEN) and adc_ready(state)
    return workspace_ready(state)


def check_logins(
    state: State,
    providers: Sequence[LoginProvider],
    remedy: str,
    *,
    force: bool,
    dry_run: bool,
    reconcile: bool = False,
) -> None:
    if force or dry_run:
        raise UsageError("--check cannot be combined with --force or --dry-run")

    def inspect(provider: LoginProvider) -> str:
        try:
            return "ready" if provider_ready(state, provider, reconcile=reconcile) else "login needed"
        except (DotError, OSError) as error:
            return f"unknown ({error})"

    verdicts = run_parallel(state.runner, inspect, list(providers), max(1, len(providers)))
    color = use_color(state.stdout, no_color=state.no_color)
    for provider, verdict in zip(providers, verdicts, strict=True):
        tone = "pass" if verdict == "ready" else ("warn" if verdict == "login needed" else "fail")
        print(f"{style(provider, 'bold', enabled=color)}: {style(verdict, tone, enabled=color)}", file=state.stdout)
    if not all(v == "ready" for v in verdicts):
        _notice(state, f"Run {remedy} in a terminal to authenticate.", "warn")
        raise SystemExit(1)


def login_machine(state: State, *, force: bool, dry_run: bool, check: bool) -> None:
    providers = [p for p in LOGIN_ORDER if p in state.config.auth.login]
    if check:
        check_logins(state, providers, "dot login", force=force, dry_run=dry_run, reconcile=True)
        return
    if not dry_run:
        require_tools(state, [[_PROVIDER_TOOL[p]] for p in providers])
    for provider in providers:
        if provider == "github":
            login_github(state, force=force, dry_run=dry_run, reconcile=True)
        elif provider == "workspace":
            login_workspace(state, force=force, dry_run=dry_run)
        else:
            login_gcp(state, force=force, dry_run=dry_run)


def _login_all(state: State, args: argparse.Namespace) -> None:
    login_machine(state, force=args.all_force, dry_run=args.all_dry_run, check=args.all_check)


def _login_provider(state: State, args: argparse.Namespace) -> None:
    provider: LoginProvider = args.provider
    force, dry_run, check = args.force or args.all_force, args.dry_run or args.all_dry_run, args.check or args.all_check
    grants = getattr(args, "grant", [])
    if check:
        if grants:
            raise UsageError("--check cannot be combined with --grant")
        check_logins(state, [provider], f"dot login {provider}", force=force, dry_run=dry_run, reconcile=True)
        return
    if provider == "github":
        login_github(state, force=force, dry_run=dry_run, grants=grants)
    elif provider == "workspace":
        login_workspace(state, force=force, dry_run=dry_run, grants=grants)
    else:
        login_gcp(state, force=force, dry_run=dry_run)
