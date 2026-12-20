---
name: arbitre
description: "Lint and audit GitHub Actions workflows and Dependabot with arbitre (formerly jactionlint)."
---

# arbitre

Static linter and security auditor scanning `.github/workflows/*.{yml,yaml}`, composite actions (`.github/actions/**/action.{yml,yaml}`), `.github/dependabot.yml`, and `.github/arbitre.yaml`, wired into `check` and weekly `security.yml` by [ci-cd](ci-cd/GUIDE.md).

## Commands & Tasks

```bash
arbitre --strict-exit                       # offline gate in check (reads .github/arbitre.yaml)
arbitre --format sarif > arbitre.sarif
arbitre --online=strict --strict-exit       # scheduled audit: archived/impostor/vulnerable actions, fails on skips
arbitre update --min-age=7 --freeze --diff  # inspect pinned SHA updates past the 7d cooldown (--apply writes)
arbitre --fix                               # mechanical fixes, review diff cleanly
```

```toml
# Inside [tasks.check] run = [..., "arbitre --strict-exit", ...]
# Run `arbitre --online=strict --strict-exit` inline in weekly `.github/workflows/security.yml`.
```

## Common Findings and Fixes

| Finding                 | Fix                                                                                        |
| ----------------------- | ------------------------------------------------------------------------------------------ |
| `template-injection`    | Pass `${{ ... }}` values through `env:`.                                                   |
| `artipacked`            | `persist-credentials: false` unless a step pushes.                                         |
| `excessive-permissions` | Set top-level `permissions: {}` and grant minimal scopes per job (e.g., `contents: read`). |
| `unpinned-uses`         | Full commit SHA plus a release comment.                                                    |
| `cache-poisoning`       | `cache: false` in release and deploy jobs.                                                 |
| `self-repository`       | Use `$/.github/...` on runners `>=2.336.0`, or `# arbitre ignore=self-repository`.         |
| `dangerous-triggers`    | No PR code under `pull_request_target`/`workflow_run`.                                     |

## Gotchas

- **Scope rule overrides narrowly**: Copy [arbitre.yaml](../templates/arbitre.yaml) to `.github/arbitre.yaml` (`profile: pedantic` enforces `unpinnable-action` online, `dependabot-cooldown`, `dependabot-missing-actions-update`, and `skipped-required-check` plus `strict-exit: true` on `3.1+`).
- **One-off suppressions**: `action-release-cooldown` is opt-in and needs no override. Use `ignores:` (`rule`, `file`, `reason`) or `# arbitre ignore=RULE` for narrow exceptions, and never disable `unpinned-uses` globally.
- **Migrating from `jactionlint` v2**: Rename `.github/jactionlint.yaml` -> `.github/arbitre.yaml`, `.github/jactionlint-baseline.json` -> `.github/arbitre-baseline.json`, `JACTIONLINT_*` -> `ARBITRE_*`, and `# jactionlint ignore=` -> `# arbitre ignore=` (custom `--format` templates now use Tera).
- **`pull_request_target` default block**: GitHub blocks it by default on public repos (2026-12-02 rollout), so scope any exception to the single workflow file via [event policy](https://docs.github.com/en/actions/how-tos/administer/control-workflow-execution).
- **Keep `--online` out of local and PR gates**: It calls the GitHub API and hits rate limits, so reserve it for manual audits or scheduled jobs and set `GH_TOKEN` for `--online=strict` to avoid the 60 req/hr unauthenticated limit.

## Documentation

- [arbitre](https://arbitre.jdx.dev)
- [Rules](https://arbitre.jdx.dev/rules)
- [Config](https://arbitre.jdx.dev/config)
- [v3 migration guide](https://arbitre.jdx.dev/v3-migration)
- [arbitre releases](https://github.com/jdx/arbitre/releases) ([changelog](https://github.com/jdx/arbitre/blob/main/CHANGELOG.md))
- Companion skills: [ci-cd](ci-cd/GUIDE.md), [dependabot](dependabot.md), [code-security](../../code-security/references/code-review/GUIDE.md).
