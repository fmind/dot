---
name: dependabot
description: "Configure Dependabot for monthly Actions bumps and security-only lockfile PRs."
---

# Dependabot

Use grouped monthly updates with a 7-day cooldown for SHA-pinned `github-actions`, and security-only grouped PRs for advisory-backed lockfiles (`uv`, `npm`, `gomod`).

## Workflow

### 1. Enable alerts and copy config

- Enable alerts and security updates (free on public and private repos, also covered by [settings baseline](repository/references/settings-baseline.md)).
- Copy [dependabot.yml](../templates/dependabot.yml) or [dependabot-go.yml](../templates/dependabot-go.yml), adding one entry per manifest root (Dependabot does not recurse).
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

- **No-advisory ecosystems**: Omit `docker`, `docker-compose`, `terraform`, and `opentofu`, covering them with Trivy and [upgrade-tools](../../mise/references/upgrade-tools/GUIDE.md).
- **Cooldown support**: `github-actions` supports `cooldown.default-days` only.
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

## Documentation

- [Dependabot options reference](https://docs.github.com/en/code-security/reference/supply-chain-security/dependabot-options-reference)
- [arbitre](arbitre.md)
- [upgrade-tools](../../mise/references/upgrade-tools/GUIDE.md)
- [settings baseline](repository/references/settings-baseline.md)
