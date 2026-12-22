---
name: arbitre
description: "Lint and audit GitHub Actions workflows and Dependabot with arbitre."
---

# arbitre

Static linter and security auditor scanning `.github/workflows/*.{yml,yaml}`, `action.{yml,yaml}` composite actions, `.github/dependabot.{yml,yaml}`, and `.github/workflows/actions.lock` using `.github/arbitre.yaml` config.

Wired into `check` and weekly `security.yml` by [ci-cd](ci-cd/GUIDE.md).

## Commands & Tasks

- Add `arbitre --strict-exit` to `[tasks.check]` for offline checks, and run `arbitre --online=strict --strict-exit` inline in weekly `.github/workflows/security.yml`.

```bash
arbitre --strict-exit                       # offline gate in check (reads .github/arbitre.yaml)
arbitre --format sarif > arbitre.sarif
arbitre --online=strict --strict-exit       # scheduled audit: archived/impostor/vulnerable actions
arbitre update --min-age=7 --freeze --diff  # inspect pinned SHA updates past the 7d cooldown
arbitre --fix                               # mechanical fixes, review diff cleanly
```

## Common Findings and Fixes

| Finding                 | Fix                                                                              |
| ----------------------- | -------------------------------------------------------------------------------- |
| `template-injection`    | Pass `${{ ... }}` values through `env:`                                          |
| `artipacked`            | Set `persist-credentials: false` unless a step pushes                            |
| `excessive-permissions` | Set top-level `permissions: {}` and grant minimal job scopes                     |
| `unpinned-uses`         | Full commit SHA plus a release comment                                           |
| `cache-poisoning`       | Set `cache: false` in release and deploy jobs                                    |
| `self-repository`       | Use `$/.github/...` on supporting runners, or `# arbitre ignore=self-repository` |
| `dangerous-triggers`    | No PR code under `pull_request_target` or `workflow_run`                         |

## Gotchas

### Profiles and rules

- **Copy `arbitre.yaml`**: Copy [arbitre.yaml](../templates/arbitre.yaml) to `.github/arbitre.yaml` (`profile: pedantic` adds `unpinnable-action` online and `strict-exit: true`).
- **Default and opt-in rules**: `dependabot-cooldown`, `dependabot-missing-actions-update`, and `gate-job-skipped-on-failure` are in `default`, while `unreachable-required-check` is opt-in when `required-checks` is configured.
- **One-off suppressions**: `action-release-cooldown` is opt-in and needs no override.
- **Narrow ignores**: Use `ignores:` (`rule`, `file`, `reason`) or `# arbitre ignore=RULE`, and never disable `unpinned-uses` globally.

### Trigger and online limits

- **`pull_request_target` default block**: GitHub blocks it by default on public repos, so scope exceptions per file via [event policy](https://docs.github.com/en/actions/how-tos/administer/control-workflow-execution).
- **Keep `--online` out of local and PR gates**: It hits the GitHub API rate limit, so reserve it for scheduled audits and set `GH_TOKEN` for `--online=strict` to avoid the 60 req/hr unauthenticated cap.

## Documentation

- [arbitre](https://arbitre.jdx.dev)
- [Rules](https://arbitre.jdx.dev/rules)
- [Config](https://arbitre.jdx.dev/config)
- [v3 migration guide](https://arbitre.jdx.dev/v3-migration)
- [arbitre releases](https://github.com/jdx/arbitre/releases)
- [arbitre changelog](https://github.com/jdx/arbitre/blob/main/CHANGELOG.md)
- [ci-cd](ci-cd/GUIDE.md)
- [dependabot](dependabot.md)
- [code-security](../../code-security/references/code-review/GUIDE.md)
