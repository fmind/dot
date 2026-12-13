"""Typed static policy catalogs for provider scopes, login markers, and workstation tools."""

from __future__ import annotations

from typing import Final

_GWS_AUTH: Final[str] = "https://www.googleapis.com/auth/"

GITHUB_SCOPES: Final[tuple[str, ...]] = (
    "gist",
    "notifications",
    "project",
    "read:audit_log",
    "read:discussion",
    "read:enterprise",
    "read:gpg_key",
    "read:org",
    "read:packages",
    "read:public_key",
    "read:ssh_signing_key",
    "read:user",
    "repo",
    "user:email",
    "workflow",
)

GITHUB_REMOVE_SCOPES: Final[tuple[str, ...]] = (
    "admin:enterprise",
    "admin:gpg_key",
    "admin:org",
    "admin:org_hook",
    "admin:public_key",
    "admin:ssh_signing_key",
    "codespace",
    "delete:packages",
    "delete_repo",
    "manage_billing:enterprise",
    "manage_runners:enterprise",
    "write:gpg_key",
    "write:org",
    "write:packages",
    "write:public_key",
    "write:ssh_signing_key",
)

GITHUB_FORBIDDEN_SCOPES: Final[frozenset[str]] = frozenset(
    {
        "admin:enterprise",
        "manage_billing:enterprise",
        "manage_runners:enterprise",
    }
)

GITHUB_IMPLIED_SCOPES: Final[dict[str, frozenset[str]]] = {
    "repo": frozenset(
        {
            "repo:status",
            "repo_deployment",
            "public_repo",
            "repo:invite",
            "security_events",
            "admin:repo_hook",
            "write:repo_hook",
            "read:repo_hook",
        }
    ),
    "public_repo": frozenset({"admin:repo_hook", "write:repo_hook", "read:repo_hook"}),
    "admin:repo_hook": frozenset({"write:repo_hook", "read:repo_hook"}),
    "write:repo_hook": frozenset({"read:repo_hook"}),
    "admin:org": frozenset({"write:org", "read:org"}),
    "write:org": frozenset({"read:org"}),
    "admin:public_key": frozenset({"write:public_key", "read:public_key"}),
    "write:public_key": frozenset({"read:public_key"}),
    "admin:gpg_key": frozenset({"write:gpg_key", "read:gpg_key"}),
    "write:gpg_key": frozenset({"read:gpg_key"}),
    "admin:ssh_signing_key": frozenset({"write:ssh_signing_key", "read:ssh_signing_key"}),
    "write:ssh_signing_key": frozenset({"read:ssh_signing_key"}),
    "user": frozenset({"read:user", "user:email", "user:follow"}),
    "project": frozenset({"read:project"}),
    "write:packages": frozenset({"read:packages"}),
    "write:discussion": frozenset({"read:discussion"}),
    "admin:enterprise": frozenset({"manage_runners:enterprise", "manage_billing:enterprise", "read:enterprise"}),
}

WORKSPACE_SCOPE_SUFFIXES: Final[tuple[str, ...]] = (
    "userinfo.email",
    "userinfo.profile",
    "calendar",
    "chat.customemojis",
    "chat.memberships",
    "chat.memberships.app",
    "chat.messages",
    "chat.messages.reactions",
    "chat.spaces",
    "chat.spaces.create",
    "chat.users.readstate",
    "chat.users.spacesettings",
    "cloudsupport",
    "contacts",
    "contacts.other.readonly",
    "directory.readonly",
    "documents",
    "drive",
    "drive.activity.readonly",
    "forms.body",
    "forms.responses.readonly",
    "gmail.modify",
    "gmail.settings.basic",
    "meetings.conference.media.readonly",
    "meetings.space.created",
    "meetings.space.readonly",
    "meetings.space.settings",
    "presentations",
    "pubsub",
    "script.deployments",
    "script.processes",
    "script.projects",
    "spreadsheets",
    "tasks",
)

WORKSPACE_SCOPES: Final[tuple[str, ...]] = ("openid", *(f"{_GWS_AUTH}{s}" for s in WORKSPACE_SCOPE_SUFFIXES))

WORKSPACE_FORBIDDEN_SCOPES: Final[frozenset[str]] = frozenset(
    {
        "https://mail.google.com/",
        "https://www.googleapis.com/auth/cloud-platform",
        "https://www.googleapis.com/auth/gmail.settings.sharing",
    }
)

GCP_ADC_SCOPE_SUFFIXES: Final[tuple[str, ...]] = (
    "userinfo.email",
    "cloud-platform",
    "sqlservice.login",
    "bigquery.readonly",
    "logging.read",
    "cloud-platform.read-only",
)

GCP_ADC_SCOPES: Final[tuple[str, ...]] = ("openid", *(f"{_GWS_AUTH}{s}" for s in GCP_ADC_SCOPE_SUFFIXES))

GCP_LOGIN_MARKERS: Final[tuple[str, ...]] = (
    "invalid scopes value",
    "invalid_grant",
    "expired or revoked",
    "reauthenticat",
    "to obtain new credentials",
    "gcloud auth login",
    "gcloud auth application-default login",
    "not currently have an active account",
    "no credentialed accounts",
    "default credentials were not found",
    "could not automatically determine credentials",
    "credentials not found",
)

# Core workstation, agent, quality, data, and first-party CLIs probed by `dot doctor`.
# Optional/domain cloud CLIs (acli, databricks, genie, hf) stay out of base workstation health probes.
DOCTOR_TOOLS: Final[tuple[str, ...]] = (
    "agy",
    "ast-grep",
    "betterleaks",
    "bf",
    "chezmoi",
    "copilot",
    "dprint",
    "duckdb",
    "file",
    "fmind",
    "gcloud",
    "gh",
    "git",
    "gws",
    "mise",
    "nvim",
    "opengrep",
    "pi",
    "python",
    "ruff",
    "sqlite3",
    "supagents",
    "tree-sitter",
    "trivy",
    "ty",
    "typst",
    "typstyle",
    "uv",
    "vale",
)
