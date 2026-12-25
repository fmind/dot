---
name: arbitre
description: "Lint and audit GitHub Actions workflows and Dependabot with arbitre."
---

# arbitre

Static linter and security auditor for `.github/workflows/*.{yml,yaml}`, composite actions, `.github/dependabot.{yml,yaml}`, and `actions.lock` using `.github/arbitre.yaml`.

Wired into `check` and weekly `security.yml` by [ci-cd](ci-cd/GUIDE.md).

## Commands & Tasks

```bash
arbitre                                     # offline gate in check
arbitre --online=strict                     # scheduled audit (needs GH_TOKEN)
arbitre update --diff                       # inspect SHA updates using arbitre.yaml defaults
arbitre --fix                               # mechanical fixes (review diff)
```

## Common Findings and Fixes

| Finding                 | Fix                                                          |
| ----------------------- | ------------------------------------------------------------ |
| `template-injection`    | Pass `${{ ... }}` values through `env:`                      |
| `artipacked`            | Set `persist-credentials: false` unless a step pushes        |
| `excessive-permissions` | Set top-level `permissions: {}` and grant minimal job scopes |
| `unpinned-uses`         | Full commit SHA plus release comment                         |
| `cache-poisoning`       | Set `cache: false` in release and deploy jobs                |
| `self-repository`       | Use `$/.github/...` or `# arbitre ignore=self-repository`    |
| `dangerous-triggers`    | No PR code under `pull_request_target` or `workflow_run`     |

## Gotchas

### Profiles and rules

- **Copy `arbitre.yaml`**: Copy [arbitre.yaml](../templates/arbitre.yaml) (`profile: pedantic`, `strict-exit: true`, 7-day `update` and `action-release-cooldown` defaults).
- **Profile split**: `dependabot-cooldown` and `gate-job-skipped-on-failure` live in `default`.
- **Pedantic and opt-in**: `dependabot-missing-actions-update` lives in `pedantic`, and `action-release-cooldown` and `unreachable-required-check` are opt-in.
- **Narrow ignores**: Use `ignores:` (`rule`, `file`, `reason`) or `# arbitre ignore=RULE`, never disabling `unpinned-uses` globally.

### Trigger and online limits

- **`pull_request_target` default block**: Scope exceptions per file via [event policy](https://docs.github.com/en/actions/how-tos/administer/control-workflow-execution).
- **Keep `--online` off local and PR gates**: Reserve it for scheduled audits with `GH_TOKEN` to avoid the 60 req/hr unauthenticated cap.

## Documentation

- [arbitre](https://arbitre.jdx.dev)
- [Rules](https://arbitre.jdx.dev/rules)
- [Config](https://arbitre.jdx.dev/config)
- [dependabot](dependabot.md)
