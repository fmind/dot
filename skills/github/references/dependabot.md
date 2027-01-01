---
name: dependabot
description: "Configure Dependabot for security-only grouped lockfile PRs and optional Docker bumps."
---

# Dependabot

Use security-only grouped PRs (`open-pull-requests-limit: 0`) for `gomod`, `uv`, and `npm`, and optional monthly grouped `docker` updates with a 7-day cooldown when a repo ships a `Dockerfile`.

Update SHA-pinned `github-actions` via `mise run upgrade` (`arbitre update --apply`) with `dependabot-missing-actions-update: off` in [arbitre.yaml](../templates/arbitre.yaml), since repository-level Dependabot security updates still cover vulnerable GitHub Actions independently of `dependabot.yml`.

## Workflow

### 1. Enable alerts and copy config

- Enable alerts and security updates (free on public and private repos).
- Copy [dependabot.yml](../templates/dependabot.yml) (defaults to `gomod` for Go, swap to `uv` on Python repos).
- Use `directories:` (`["/", "/submod"]`) for multi-module roots in one entry because Dependabot does not recurse.
- Validate with [arbitre](ci-cd.md#arbitre-workflow-linting) and test PRs locally before merge without enabling auto-merge.

```bash
gh api -X PUT "repos/<owner>/<repo>/vulnerability-alerts"
gh api -X PUT "repos/<owner>/<repo>/automated-security-fixes"
gh pr list --app dependabot
gh pr checkout <number>
mise run check && mise run test
```

## Gotchas

### Ecosystems and cooldowns

- **Docker ecosystem**: Add a monthly grouped `docker` entry with `cooldown: default-days: 7` and `open-pull-requests-limit: 1` when a repo ships a `Dockerfile`.
- **No-advisory ecosystems**: Omit `docker-compose`, `terraform`, and `opentofu`, covering them with Trivy and [upgrade-tools](../../mise/references/upgrade-tools.md).
- **Avoid `allow` and `ignore`**: Both filter security updates too and can hide vulnerability fixes.
- **`uv exclude-newer`**: Still applies to Dependabot security PRs, so override per package for urgent CVEs.

### Alerts and removed manifests

- **Grouped updates**: Enable in GitHub account or org security settings, and list remaining alerts with `GET` (omit `-f`, which switches to `POST`).
- **Deleted lockfiles**: Confirm the active lock is patched, dismiss the alert, and cycle alerts with admin authority if it reopens.

```bash
gh api --paginate 'repos/<owner>/<repo>/dependabot/alerts?state=open&per_page=100'
gh api -X PATCH 'repos/<owner>/<repo>/dependabot/alerts/<number>' \
  -f state=dismissed -f dismissed_reason=not_used \
  -f dismissed_comment="Manifest removed, active lock resolves <package> <version>"
```
