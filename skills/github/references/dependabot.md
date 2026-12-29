---
name: dependabot
description: "Configure Dependabot for monthly Actions bumps and security-only lockfile PRs."
---

# Dependabot

Use monthly grouped updates with a 7-day cooldown for SHA-pinned `github-actions` (plus `docker` with a `Dockerfile`), and security-only PRs for `uv`, `npm`, and `gomod`.

## Workflow

### 1. Enable alerts and copy config

- Enable alerts and security updates (free on public and private repos, also in [repository](repository.md)).
- Copy [dependabot.yml](../templates/dependabot.yml), swapping `uv` for `gomod` on Go repos and adding one entry per manifest root (Dependabot does not recurse).
- Validate with [arbitre](arbitre.md) and test PRs locally before merge without enabling auto-merge.

```bash
gh api -X PUT "repos/<owner>/<repo>/vulnerability-alerts"
gh api -X PUT "repos/<owner>/<repo>/automated-security-fixes"
gh pr list --app dependabot
gh pr checkout <number>
mise run check && mise run test
```

## Gotchas

### Ecosystems and cooldowns

- **Docker ecosystem**: Add `docker` (monthly, 7-day cooldown, `open-pull-requests-limit: 1`, grouped `*`) when a repo ships a `Dockerfile`.
- **No-advisory ecosystems**: Omit `docker-compose`, `terraform`, and `opentofu`, covering them with Trivy and [upgrade-tools](../../mise/references/upgrade-tools.md).
- **Cooldown support**: `github-actions` and `docker` use `cooldown.default-days` only.
- **Lockfile exclusions**: Security-only lockfile entries omit `cooldown`, `allow.update-types`, and `schedule.day` or `time`.
- **Avoid `allow` and `ignore`**: Both filter security updates too and can hide vulnerability fixes.
- **`uv exclude-newer`**: Still applies to Dependabot security PRs, so override per package for urgent CVEs.

### Alerts and removed manifests

- **Grouped updates**: Enable in GitHub account or org `security_analysis`, and list remaining alerts with `GET` (omit `-f`, which switches to `POST`).
- **Deleted lockfiles**: Confirm the active lock is patched, dismiss the alert, and cycle alerts with admin authority if it reopens.

```bash
gh api --paginate 'repos/<owner>/<repo>/dependabot/alerts?state=open&per_page=100'
gh api -X PATCH 'repos/<owner>/<repo>/dependabot/alerts/<number>' \
  -f state=dismissed -f dismissed_reason=not_used \
  -f dismissed_comment="Manifest removed, active lock resolves <package> <version>"
```
