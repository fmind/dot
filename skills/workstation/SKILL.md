---
name: workstation
description: "Operate workstation dot CLI, auth probes, Fish logins, customer isolation, fleet alignment, and timers."
---

# Workstation & Dot CLI

Use `dot` for workstation checks, folder trust, context budgets, privacy scans, and repo status/sync.

Installed `dot --help` owns exact subcommands and flags, and native CLIs own stored credentials.

## Workflow

- **Check `--help` only when needed**: Run documented commands directly and inspect `--help` for unfamiliar subcommands or usage errors.
- **Treat previews as read-only**: Previews, diagnostics, and `--dry-run` never authorize login, cleanup, publication, or remote writes.
- **Separate local and remote evidence**: Report workstation checks and hosted remote state independently.

## Workflow ownership

- Keep `dot` workstation-only: run it locally and mention it in `fmind/dot` skills, never making other repos depend on it (`mise.toml`, hooks, CI, or scripts).
- Use [git-delivery](../git-delivery/SKILL.md#commit-messages) for commits, [pull-request](../github/references/pull-request.md) for pull requests, and repository mise tasks for releases.
- Use Fish aliases `login-github` and `login-gcp` plus repo-local auth tasks per [authentication](references/authentication.md).

## Task guides

<!-- guides:start -->

- [alignment](references/alignment.md): Align personal fmind repositories with shared mise, Lefthook, CI, security, and prose baselines.
- [authentication](references/authentication.md): Check CLI/ADC auth status and scopes, run Fish logins, repo-local Workspace auth, one-off grants, and scoped secrets.
- [daily-workflows](references/daily-workflows.md): Run dot daily workflows, context budgets, disk headroom checks, JSON errors, exit codes, and CLI traps.
- [isolation](references/isolation.md): Isolate customer accounts, Git identity, local Fish overrides, and agent workspace access.
- [scheduled-jobs](references/scheduled-jobs.md): Schedule/debug local jobs via systemd timers, launchd.

<!-- guides:end -->

## Documentation

- [mise](../mise/SKILL.md)
- [gws](../gws/SKILL.md)
- [gcloud](../gcloud/SKILL.md)
