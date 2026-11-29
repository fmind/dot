"""Google Workspace OAuth client and API enablement helpers for `dot login workspace`."""

from __future__ import annotations

import itertools
import os
from collections.abc import Callable, Sequence

from fmind_dot.auth_probes import WORKSPACE_STATUS, probe_json
from fmind_dot.config import PROJECT_RE
from fmind_dot.errors import DotError, UsageError
from fmind_dot.state import State

# Service Usage (serviceusage.googleapis.com) caps gcloud services enable at 20 services per call.
_SERVICE_ENABLE_BATCH_SIZE = 20
_SERVICE_ENABLE_TIMEOUT_SECONDS = 120.0
_SERVICE_PERMISSION_MARKERS = (
    "AUTH_PERMISSION_DENIED",
    "serviceusage.services.enable",
    "Permission denied to enable service",
)


def has_env_workspace_client() -> bool:
    return bool(
        os.environ.get("GOOGLE_WORKSPACE_CLI_CLIENT_ID") and os.environ.get("GOOGLE_WORKSPACE_CLI_CLIENT_SECRET")
    )


def workspace_mismatch_error(existing: object, project: str) -> DotError:
    has_dir = bool(os.environ.get("GOOGLE_WORKSPACE_CLI_CONFIG_DIR"))
    has_existing = isinstance(existing, str) and bool(existing)
    valid_existing = has_existing and PROJECT_RE.fullmatch(existing) is not None
    subject = (
        f"Workspace OAuth client is configured for project {existing!r}, not {project!r}"
        if has_existing
        else f"Workspace OAuth client has an unknown project, not {project!r}"
    )
    env_note = " (GOOGLE_WORKSPACE_CLI_CONFIG_DIR is set)" if has_dir else ""
    if has_dir:
        actions = ["unset GOOGLE_WORKSPACE_CLI_CONFIG_DIR"]
        if valid_existing:
            actions.append(f"run dot login workspace --project {existing}")
        actions.append("run dot login workspace --setup to reconfigure")
    else:
        actions = [
            f"run dot login workspace --project {existing}" if valid_existing else "update the project setting",
            "run dot login workspace --setup to reconfigure",
        ]
    remedy = f"{actions[0]}, {actions[1]}, or {actions[2]}" if len(actions) == 3 else f"{actions[0]} or {actions[1]}"
    return DotError(f"{subject}{env_note}; {remedy}")


def workspace_client(
    state: State, project: str, *, allow_project_mismatch: bool = False
) -> tuple[bool, set[str] | None]:
    status = probe_json(state, WORKSPACE_STATUS)
    if not isinstance(status, dict) or type(status.get("client_config_exists")) is not bool:
        raise DotError("Workspace client configuration state is unknown; inspect gws auth status before setup")
    existing = status.get("project_id")
    same_project = existing == project
    has_valid_client = status["client_config_exists"] and not status.get("client_config_error")
    if has_valid_client and not same_project and not allow_project_mismatch:
        raise workspace_mismatch_error(existing, project)
    configured = has_valid_client and same_project
    apis = status.get("enabled_apis")
    return configured, set(apis) if same_project and isinstance(apis, list) and all(
        isinstance(a, str) for a in apis
    ) else None


def enable_commands(apis: Sequence[str], project: str) -> list[list[str]]:
    return [
        ["gcloud", "services", "enable", *batch, "--project", project, "--quiet"]
        for batch in itertools.batched(apis, _SERVICE_ENABLE_BATCH_SIZE, strict=False)
    ]


def enable_workspace_apis(
    state: State,
    apis: Sequence[str],
    project: str,
    *,
    allow_permission_denied: bool,
    notice_fn: Callable[[State, str, str], None],
) -> bool:
    for cmd in enable_commands(apis, project):
        try:
            result = state.runner.run(cmd, timeout=_SERVICE_ENABLE_TIMEOUT_SECONDS, check=False)
        finally:
            state.clear_probes()
        if result.returncode == 0:
            continue
        if allow_permission_denied and any(m in result.stderr for m in _SERVICE_PERMISSION_MARKERS):
            notice_fn(
                state,
                f"Warning: cannot enable remaining Workspace APIs on {project} (missing serviceusage.services.enable); using pre-enabled APIs.",
                "warn",
            )
            return False
        if result.stderr:
            state.stderr.write(result.stderr)
        raise DotError(f"command failed ({result.returncode}): {cmd[0]}")
    return True


def resolve_workspace_project(state: State, project: str | None) -> str | None:
    raw = (
        project
        if project is not None
        else (os.environ.get("GWS_PROJECT") or state.config.auth.workspace.project or None)
    )
    if raw is None:
        return None
    if PROJECT_RE.fullmatch(raw) is None:
        raise UsageError("PROJECT: set a valid project ID through --project, GWS_PROJECT, or auth.workspace.project")
    return raw
