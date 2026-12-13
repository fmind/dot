---
name: jactionlint
description: "Lint and audit GitHub Actions workflows and Dependabot with jactionlint."
---

# jactionlint

Static linter and security auditor scanning `.github/workflows/*.{yml,yaml}`, composite actions (`.github/actions/**/action.{yml,yaml}`), `.github/dependabot.yml`, and `.github/jactionlint.yaml`, wired into `check` and `check:actions:online` by [ci-cd](ci-cd/GUIDE.md).

## Commands & Tasks

```bash
jactionlint --strict-exit                       # offline gate in check (reads .github/jactionlint.yaml)
jactionlint --format sarif > jactionlint.sarif
jactionlint --online=strict --strict-exit       # scheduled audit: archived/impostor/vulnerable actions, fails on skips
jactionlint update --min-age=7 --freeze --diff  # inspect pinned SHA updates past the 7d cooldown (--apply writes)
jactionlint --fix                               # mechanical fixes, review diff cleanly
```

```toml
# Inside [tasks.check] run = [..., "jactionlint --strict-exit", ...]

[tasks."check:actions:online"]
description = "Audit GitHub Actions workflows online (weekly in security.yml)"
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

- **Scope rule overrides narrowly**: Copy [jactionlint.yaml](../templates/jactionlint.yaml) to `.github/jactionlint.yaml` (`profile: pedantic` enforces `unpinnable-action` online, `dependabot-cooldown`, and `dependabot-missing-actions-update`).
- **One-off suppressions**: `action-release-cooldown` is opt-in and needs no override. Use `ignores:` (`rule`, `file`, `reason`) or `# jactionlint ignore=RULE` for narrow exceptions, and never disable `unpinned-uses` globally.
- **`pull_request_target` default block**: GitHub blocks it by default on public repos (2026-12-02 rollout), so scope any exception to the single workflow file via [event policy](https://docs.github.com/en/actions/how-tos/administer/control-workflow-execution).
- **Keep `--online` out of local and PR gates**: It calls the GitHub API and hits rate limits, so reserve it for manual audits or scheduled jobs and set `GH_TOKEN` for `--online=strict` to avoid the 60 req/hr unauthenticated limit.

## Documentation

- [jactionlint](https://jactionlint.jdx.dev)
- [Rules](https://jactionlint.jdx.dev/rules)
- [Config](https://jactionlint.jdx.dev/config)
- [jactionlint releases](https://github.com/jdx/jactionlint/releases) ([changelog](https://github.com/jdx/jactionlint/blob/main/CHANGELOG.md))
- Companion skills: [ci-cd](ci-cd/GUIDE.md), [dependabot](dependabot.md), [code-security](../../code-security/references/code-review/GUIDE.md).
