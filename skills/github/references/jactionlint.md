---
name: jactionlint
description: "Lint and audit GitHub Actions workflows and Dependabot with jactionlint."
---

# jactionlint

Static linter and security auditor scanning `.github/workflows/*.{yml,yaml}`, composite actions (`.github/actions/**/action.{yml,yaml}`), `.github/dependabot.yml`, and `.github/jactionlint.yaml`, wired into `check:actions` by [ci-cd](ci-cd/GUIDE.md).

## Commands & Tasks

```bash
jactionlint --profile pedantic              # offline gate (check:actions)
jactionlint --format sarif > jactionlint.sarif
jactionlint --online=strict --strict-exit   # scheduled audit: archived/impostor/vulnerable actions; fails on skips
jactionlint update --min-age=0 --freeze --diff  # inspect available pinned SHA updates (--apply writes changes)
jactionlint --fix                           # mechanical fixes; review diff cleanly
gh-actions-lock --verify-local              # offline check that .github/workflows/actions.lock covers every uses:
gh-actions-lock --verify                    # online provenance check for direct and transitive composite actions
```

```toml
[tasks."check:actions"]
description = "Validate GitHub Actions workflows and Dependabot config"
run = "jactionlint --profile pedantic"

[tasks."check:actions:online"]
description = "Audit workflows online for impostor commits and vulnerable actions"
run = "jactionlint --online=strict --strict-exit"
```

## Common Findings and Fixes

| Finding                 | Fix                                                                                        |
| ----------------------- | ------------------------------------------------------------------------------------------ |
| `template-injection`    | Pass `${{ ... }}` values through `env:`.                                                   |
| `artipacked`            | `persist-credentials: false` unless a step pushes.                                         |
| `excessive-permissions` | Set top-level `permissions: {}` and grant minimal scopes per job (e.g., `contents: read`). |
| `unpinned-uses`         | Full commit SHA plus a release comment.                                                    |
| `cache-poisoning`       | `cache: false` in release and deploy jobs.                                                 |
| `self-repository`       | Use `$/.github/...` on runners `>=2.336.0`, or `# jactionlint ignore=self-repository`.     |
| `dangerous-triggers`    | No PR code under `pull_request_target`/`workflow_run`.                                     |

## Gotchas

- **Scope rule overrides narrowly**: copy [jactionlint.yaml](../templates/jactionlint.yaml) to `.github/jactionlint.yaml`, which sets `profile: pedantic` (so `check:actions:online` also enforces `unpinnable-action`) and `dependabot-missing-actions-update: off` for security-only Dependabot. The `action-release-cooldown` rule is opt-in and needs no override. Because disabling `dependabot-missing-actions-update` also silences missing `.github/actions/**` entries, verify `directories:` explicitly whenever composite actions exist. Use `ignores:` (`rule`, `file`, `reason`) or `# jactionlint ignore=RULE` for one-offs, and never disable `unpinned-uses` globally.
- **`pull_request_target` default block**: GitHub blocks it by default on public repos (2026-12-02 rollout). Scope any exception to the single workflow file via [event policy](https://docs.github.com/en/actions/how-tos/administer/control-workflow-execution).
- **Keep `--online` out of local/PR gates**: it calls the GitHub API and hits rate limits. Reserve it for manual audits or scheduled jobs, and set `GH_TOKEN` for `--online=strict` to avoid the 60 req/hr unauthenticated limit.

## Documentation

- [jactionlint](https://jactionlint.jdx.dev) · [Rules](https://jactionlint.jdx.dev/rules) · [Config](https://jactionlint.jdx.dev/config) · [releases](https://github.com/jdx/jactionlint/releases) · [changelog](https://github.com/jdx/jactionlint/blob/main/CHANGELOG.md)
- Companion skills: [ci-cd](ci-cd/GUIDE.md), [dependabot](dependabot.md), [code-security](../../code-security/references/code-review/GUIDE.md).
