---
name: dependabot
description: "Configure Dependabot for monthly Actions bumps and security-only lockfile PRs."
---

# Dependabot

Use a hybrid policy: grouped monthly updates with a 7-day cooldown for SHA-pinned `github-actions`, and security-only grouped PRs for advisory-backed lockfiles (`uv`, `npm`, `gomod`).

[bootstrap](bootstrap.md) and [ci-cd](ci-cd/GUIDE.md) add `.github/dependabot.yml`, [code-security](../../code-security/references/code-review/GUIDE.md) audits it, and [upgrade-tools](../../mise/references/upgrade-tools/GUIDE.md) owns planned upgrades.

## Workflow

### 1. Enable alerts and security updates

- Enable both features, free on public and private repos and included in the [settings baseline](repository/references/settings-baseline.md).

```bash
gh api -X PUT "repos/$repository/vulnerability-alerts"
gh api -X PUT "repos/$repository/automated-security-fixes"
gh api "repos/$repository/automated-security-fixes" --jq .enabled   # expect true
```

### 2. Copy `.github/dependabot.yml`

- Copy [dependabot.yml](../templates/dependabot.yml) or [dependabot-go.yml](../templates/dependabot-go.yml) and add one entry per advisory-backed manifest root (`uv`, `npm`, `gomod`).
- The templates already set `schedule`, `open-pull-requests-limit`, `cooldown`, `commit-message`, and `groups` defaults.
- Dependabot does not recurse, so add `directories: ["/", "/.github/actions/**/*"]` for composite actions and separate entries for nested roots like `/dot`.

### 3. Validate config and verify PRs locally

- Run [arbitre](arbitre.md) to enforce `dependabot-cooldown` and `dependabot-missing-actions-update` with no override needed.
- GitHub re-validates on push under Insights -> Dependency graph -> Dependabot.
- Verify Dependabot PRs locally before merge without ever enabling auto-merge.

```bash
gh pr list --app dependabot
gh pr checkout <number>
mise run check && mise run test
```

## Gotchas

### Ecosystems and cooldowns

- **Omit ecosystems without advisories**: `docker`, `docker-compose`, `terraform`, and `opentofu` emit no security updates, so cover them with Trivy and [upgrade-tools](../../mise/references/upgrade-tools/GUIDE.md).
- **Cooldown support**: `github-actions` supports `cooldown.default-days` only (not `semver-*-days`), while security-only lockfile entries omit `cooldown`, `allow.update-types`, and `schedule.day` or `time`.
- **`uv exclude-newer` still applies**: Dependabot security PRs bypass Dependabot cooldowns, so override `exclude-newer` per package when an urgent CVE is blocked.
- **Avoid `allow` and `ignore`**: Both filter security updates too and can silently block vulnerability fixes.

### Alerts and removed manifests

- **Account grouping**: Enable "Grouped security updates" in GitHub account or org `security_analysis` settings.
- **Remaining open alerts**: Grouped PRs skip conflicting bumps, so list remaining alerts with `GET` (omit `-f`, which switches to `POST`).
- **Deleted lockfiles**: Confirm the active lock is patched, dismiss the alert, and cycle alerts and fixes with admin authority if it reopens.
- **Manual re-checks**: Trigger re-checks in the web UI under Insights -> Dependency graph -> Dependabot.

```bash
# check remaining open alerts (omit -f):
gh api --paginate 'repos/OWNER/REPO/dependabot/alerts?state=open&per_page=100'
# dismiss an alert on a removed manifest:
gh api -X PATCH repos/OWNER/REPO/dependabot/alerts/N \
  -f state=dismissed -f dismissed_reason=not_used \
  -f dismissed_comment="Manifest removed, active lock resolves PACKAGE VERSION"
# if reopened, cycle alerts (admin authority) and re-enable fixes:
gh api -X DELETE repos/OWNER/REPO/vulnerability-alerts
gh api -X PUT repos/OWNER/REPO/vulnerability-alerts
gh api -X PUT repos/OWNER/REPO/automated-security-fixes
```

## Documentation

- [Dependabot](https://docs.github.com/en/code-security/how-tos/secure-your-supply-chain)
- [Dependabot options reference](https://docs.github.com/en/code-security/reference/supply-chain-security/dependabot-options-reference)
- [Configure security updates](https://docs.github.com/en/code-security/how-tos/secure-your-supply-chain/secure-your-dependencies/configure-security-updates)
- [Supply-chain security changelog](https://blog.github.com/changelog/?label=supply-chain-security)
- [code-security](../../code-security/references/code-review/GUIDE.md)
- [upgrade-tools](../../mise/references/upgrade-tools/GUIDE.md)
- [arbitre](arbitre.md)
- [settings baseline](repository/references/settings-baseline.md)
