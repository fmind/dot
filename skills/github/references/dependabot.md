---
name: dependabot
description: "Configure Dependabot for monthly Actions bumps and security-only lockfile PRs."
---

# Dependabot

Use a hybrid policy: grouped monthly version bumps with a 7-day cooldown for SHA-pinned `github-actions` (Dependabot security alerts ignore commit SHAs), and security-only grouped PRs (`open-pull-requests-limit: 0`) for advisory-backed lockfiles (`uv`, `npm`, `gomod`). [upgrade-tools](../../mise/references/upgrade-tools/GUIDE.md) owns planned dependency upgrades, and [code-security](../../code-security/references/code-review/GUIDE.md) adds `.github/dependabot.yml`.

## Workflow

### 1. Enable repository alerts and security updates

- Enable both features (free on public and private repos, and included in the [settings baseline](repository/references/settings-baseline.md)).

```bash
gh api -X PUT "repos/$repository/vulnerability-alerts"
gh api -X PUT "repos/$repository/automated-security-fixes"
gh api "repos/$repository/automated-security-fixes" --jq .enabled   # expect true
```

### 2. Write `.github/dependabot.yml`

- Copy [dependabot.yml](../templates/dependabot.yml) (or [dependabot-go.yml](../templates/dependabot-go.yml) for Go) and add one entry per advisory-backed manifest root (`uv`, `npm`, `gomod`).
- For `github-actions`, use `directory: /` for `.github/workflows` alone or `directories: ["/", "/.github/actions/**/*"]` with local composite actions (`schedule.interval: monthly`, `open-pull-requests-limit: 1`, `cooldown.default-days: 7`, `chore(deps)`, wildcard group).
- For lockfile ecosystems, keep `open-pull-requests-limit: 0`, `fix(deps)`, and single-PR `security-updates` grouping (`schedule` is schema-required only).

### 3. Validate config and verify PRs locally

- Run [arbitre](arbitre.md): with `profile: pedantic`, it enforces `dependabot-cooldown` (`default-days >= 7`) and `dependabot-missing-actions-update` (including local composite-action paths) with no override needed, and GitHub re-validates on push under Insights -> Dependency graph -> Dependabot.
- Verify Dependabot PRs locally before merge without ever enabling auto-merge.

```bash
gh pr list --app dependabot
gh pr checkout <number>
mise run check && mise run test
```

## Gotchas

- **Omit ecosystems without advisories**: `docker`, `docker-compose`, `terraform`, and `opentofu` emit no security updates (Trivy and [upgrade-tools](../../mise/references/upgrade-tools/GUIDE.md) cover them). Keep `dependabot.yml` so monthly SHA-pinned Actions updates, commit prefixes, and security PR grouping remain active.
- **Cooldowns and `uv exclude-newer`**: `github-actions` supports `cooldown.default-days` (not `semver-*-days`), while security-only lockfile entries skip `cooldown`, `allow.update-types`, and `schedule.day`/`time`. Dependabot security PRs bypass Dependabot cooldowns, but `uv` still enforces `[tool.uv] exclude-newer`, so patch urgent CVEs manually with a per-package override when blocked.
- **Avoid `allow` and `ignore`**: Both filter security updates too and can silently block vulnerability fixes.
- **Check remaining open alerts and manifest scope**: Grouped PRs skip conflicting bumps, so check `gh api --paginate 'repos/OWNER/REPO/dependabot/alerts?state=open&per_page=100'` (omit `-f`, which switches to POST). Dependabot does not recurse (`dot/` needs `directory: /dot`), `directory: /` covers only `.github/workflows` (add `directories: ["/", "/.github/actions/**/*"]` for composite actions), and templates outside `.github/` update via [upgrade-tools](../../mise/references/upgrade-tools/GUIDE.md).
- **Account grouping and removed manifests**: Toggle "Grouped security updates" in GitHub account/org `security_analysis` settings. On deleted lockfiles (`<directories> not found`), confirm the active lock is patched, dismiss via `gh api -X PATCH repos/OWNER/REPO/dependabot/alerts/N -f state=dismissed -f dismissed_reason=not_used -f dismissed_comment="Manifest removed, active lock resolves PACKAGE VERSION"`, and if reopened cycle `DELETE`/`PUT` on `vulnerability-alerts` (admin authority) plus `PUT` `automated-security-fixes` (confirming `.enabled == true`). Manual re-checks are web-only under Insights -> Dependency graph -> Dependabot.

## Documentation

- [Dependabot](https://docs.github.com/en/code-security/how-tos/secure-your-supply-chain)
- [Dependabot options reference](https://docs.github.com/en/code-security/reference/supply-chain-security/dependabot-options-reference)
- [Configure security updates](https://docs.github.com/en/code-security/how-tos/secure-your-supply-chain/secure-your-dependencies/configure-security-updates)
- [Supply-chain security changelog](https://blog.github.com/changelog/?label=supply-chain-security)
- Companion skills: [code-security](../../code-security/references/code-review/GUIDE.md), [upgrade-tools](../../mise/references/upgrade-tools/GUIDE.md), [arbitre](arbitre.md), [settings baseline](repository/references/settings-baseline.md).
