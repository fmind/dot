# Settings Baseline

Apply to new solo-maintained `github.com` repos or explicit settings passes. Preserve team policies and active wiki/projects/discussions unless removal is requested. [settings_baseline.py](../scripts/settings_baseline.py) defaults to a GET-only check and writes idempotently only with `--apply`.

## Workflow

1. **Select flags**: pass `--disable wiki --disable projects --disable discussions` on new repos (on existing repos, pass only requested removals, and pass `--disable issues` only if tracked externally). Add `--skip-sha-pinning` while workflows/actions have unpinned `uses:` ([arbitre](../../arbitre.md)), or `--skip-code-scanning` when using CodeQL Advanced Setup workflows (including Go 1.27+ repos using `build-mode: manual` with `setup-mise` until GitHub runners ship Go 1.27).
1. **Preview (`GET`-only) or apply (`--apply`)**: aborts on failed reads or duplicate rulesets. Verify `state`, `changed`, `notes`, and `drift` JSON:

   ```bash
   python3 -I ~/.agents/skills/github/references/repository/scripts/settings_baseline.py OWNER/REPO
   python3 -I ~/.agents/skills/github/references/repository/scripts/settings_baseline.py OWNER/REPO --apply --disable wiki --disable projects --disable discussions
   ```

## Decisions

| Setting                                                                                     | Applied when                                       |
| ------------------------------------------------------------------------------------------- | -------------------------------------------------- |
| Squash-only (`PR_TITLE`+`PR_BODY`), auto-delete branches, branch sync                       | Always                                             |
| Secret scanning & push protection                                                           | Public or `secret_scanning` available (else noted) |
| Dependabot alerts & security updates                                                        | Always ([dependabot](../../dependabot.md))         |
| Full-SHA pins, read-only `GITHUB_TOKEN`, no Actions PR approvals                            | Actions enabled                                    |
| Outside-contributor fork PR approval                                                        | Public + Actions enabled                           |
| Immutable releases, `Protect release tags` (`v*`), and `pypi`/`release` envs                | Public + release or env                            |
| Private vulnerability reporting, CodeQL default setup, and `Protect default branch` ruleset | Public (CodeQL when Actions enabled)               |

- **Immutable releases & env policies**: upload assets before publishing and rerun baseline after a repo's first release. Environment `PUT` preserves reviewers/`prevent_self_review`/`wait_timer`. Extra deploy policies appear in `drift` with `DELETE` paths for approval.
- **Ruleset overwrite semantics**: `Protect default branch` blocks deletion/force-pushes without requiring PRs or signatures; `Protect release tags` blocks deleting, updating, or force-pushing `refs/tags/v*` on publishing repos (`includes_parents=true` recognizes covering org tag rulesets without mutating them). Running `--apply` overwrites an existing owned ruleset of that name via `PUT` (resetting manual edits) and aborts with IDs if duplicates exist.
- **CodeQL async setup & 403s**: `GET /code-scanning/default-setup` fails closed on HTTP 403 (insufficient scope, rate limit, or SSO; pass `--skip-code-scanning` explicitly when intentionally excluded), and async HTTP 202 `PATCH` responses that still read back `"not-configured"` emit a note instead of false drift (rerun `--check` once setup finishes).

## Gotchas

- **Free-plan & secret-scanning limits**: private/internal secret scanning needs Secret Protection/GHAS. Private rulesets (403 on Free) and public-only vulnerability reporting are noted, not forced. Paid secret-scanning subfeatures stay `disabled` silently.
- **Organization rulesets**: `rules/branches/<branch>` merges org and repo rules, so mutate only the repo's owned ruleset.
- **Owner-level `.github` defaults**: public `<owner>/.github` (`CODE_OF_CONDUCT.md`, `CONTRIBUTING.md`, `SECURITY.md`, `PULL_REQUEST_TEMPLATE.md`, `FUNDING.yml`) covers all public repos automatically unless repo-specific scope needs a local override ([SECURITY.md template](../../../templates/SECURITY.md)).
- **Personal repos & orgs**: user repos reject collaborator downgrade to `pull` (422), so remove inactive collaborators instead. Harden orgs once (2FA, SHA pins, GitHub-recommended security) with temporary `dot login github --grant admin:org`, then `dot login github`.

## Documentation

- [Rulesets API](https://docs.github.com/en/rest/repos/rules) · [Dependabot API](https://docs.github.com/en/rest/repos/repos#enable-dependabot-security-updates) · [Vulnerability reporting API](https://docs.github.com/en/rest/repos/repos#enable-private-vulnerability-reporting-for-a-repository)
- [Actions permissions](https://docs.github.com/en/rest/actions/permissions) · [Immutable releases](https://docs.github.com/en/code-security/concepts/supply-chain-security/immutable-releases) · [Default health files](https://docs.github.com/en/communities/setting-up-your-project-for-healthy-contributions/creating-a-default-community-health-file)
