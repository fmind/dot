---
name: dot-cli
description: "Run dot (check, config, context, doctor, login, privacy, pull, review, secret, status, sync, tool, trust), auth/disk checks, timers."
---

# Dot CLI

Use `dot` for repo checks, workstation doctor, provider login, folder trust, headless reviews, context budgets, `dot tool` helpers, and local schedulers.

Installed `--help` owns exact flags, and native CLIs own stored credentials.

## Workflow

- **Check `--help` only when needed**: Run documented commands directly and inspect `--help` only for unfamiliar subcommands or usage errors.
- **Pick the matching guide**: Use the index below for auth, isolation, context budgets, daily repo checks, headless reviews, disk headroom, or timers.
- **Treat previews as read-only**: Previews, diagnostics, and `--dry-run` never authorize login, cleanup, publication, or remote writes.
- **Separate local and remote evidence**: Report workstation checks and hosted remote state independently.

## Task guides

<!-- guides:start -->

- [auth-status](references/auth-status/GUIDE.md): Check CLI/ADC logins: expiry, scopes, re-login commands.
- [authentication](references/authentication.md): Reconcile configured provider logins, OAuth scopes, one-off grants, and scoped secrets.
- [context](references/context.md): Measure instruction, skill, and subagent discovery budgets in source or installed catalogs.
- [daily-workflows](references/daily-workflows.md): Run dot daily workflows, resolve config, JSON errors, exit codes, and non-obvious CLI traps.
- [disk-space](references/disk-space.md): Audit disk headroom, cache growth, and shared tool versions before large builds or downloads.
- [isolation](references/isolation.md): Isolate customer accounts, Git identity, local Fish overrides, and agent workspace access.
- [scheduled-jobs](references/scheduled-jobs.md): Schedule/debug local jobs via systemd timers, launchd.

<!-- guides:end -->

## Workflow ownership

- Keep `dot` workstation-only: run it locally and mention it in `fmind/dot` skills, never making other repos depend on it (`mise.toml`, hooks, CI, or scripts).
- Use [git-delivery](../git-delivery/SKILL.md#commit-messages) for commits, [pull-request](../github/references/pull-request.md) for pull requests, and repository mise tasks for releases.
- Use `dot login` for configured provider policy per [authentication](references/authentication.md).
- Use native `gh auth`, `gcloud auth`, and `gws auth` for single-provider diagnostics, and [auth-status](references/auth-status/GUIDE.md) for read-only login sweeps.

## Documentation

- [mise](../mise/SKILL.md)
- [gws](../gws/SKILL.md)
- [gcloud](../gcloud/SKILL.md)
