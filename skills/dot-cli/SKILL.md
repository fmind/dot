---
name: dot-cli
description: "Run dot/with-secret (check, config, context, doctor, login, privacy, pull, review, status, sync, trust), auth/disk checks, timers."
---

# Dot CLI

Use `dot` for bounded repository checks, workstation diagnostics, provider login, folder trust, headless reviews, context budgets, and scheduled local jobs.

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
- [context-loads](references/context-loads.md): Count sessions that loaded each catalog skill from local agy, Copilot CLI, and Pi transcripts.
- [context](references/context.md): Measure instruction, skill, and subagent discovery budgets in source or installed catalogs.
- [contracts](references/contracts.md): Resolve configuration, JSON output, and exit codes.
- [daily-workflows](references/daily-workflows.md): Run workstation doctor, skill checks, repo privacy/status/pull/review, config sync, folder trust, and completions.
- [disk-space](references/disk-space.md): Audit disk headroom, cache growth, and shared tool versions before large builds or downloads.
- [isolation](references/isolation.md): Isolate customer accounts, Git identity, local Fish overrides, and agent workspace access.
- [scheduled-jobs](references/scheduled-jobs/GUIDE.md): Schedule/debug local jobs via systemd timers, launchd.

<!-- guides:end -->

## Workflow ownership

- Use [git-delivery](../git-delivery/SKILL.md#commit-messages) for commits, [pull-request](../github/references/pull-request.md) for pull requests, and repository mise tasks for releases.
- Use `dot login` for configured provider policy per [authentication](references/authentication.md).
- Use native `gh auth`, `gcloud auth`, and `gws auth` for single-provider diagnostics, and [auth-status](references/auth-status/GUIDE.md) for read-only login sweeps.

## Documentation

- [fmind/dot](https://github.com/fmind/dot)
- [Releases](https://github.com/fmind/dot/releases)
- [mise](../mise/SKILL.md)
- [gws](../gws/SKILL.md)
- [gcloud](../gcloud/SKILL.md)
