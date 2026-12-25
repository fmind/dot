# Settings Baseline

Apply to new solo-maintained `github.com` repos or explicit settings passes, preserving team policies unless removal is requested.

`dot tool github baseline` defaults to a GET-only check and writes idempotently only with `--apply`.

## Workflow

### 1. Select flags

- Pass `--disable wiki --disable projects --disable discussions` on new repos (on existing repos, pass only requested removals).
- Pass `--skip-sha-pinning` while workflows have unpinned `uses:` per [arbitre](../../arbitre.md).
- Pass repeatable `--secret NAME` to verify or sync `release` environment secrets from `dot secret` (fails closed on missing local secrets or non-`v*` policies, and cannot combine with `--owner`).

### 2. Preview or apply

- Run read-only first, then `--apply` (aborts on failed reads or duplicate rulesets).
- Check `state`, `changed`, `notes`, and `drift` in the JSON output.

```bash
dot tool github baseline OWNER/REPO
dot tool github baseline --owner OWNER --check
dot tool github baseline OWNER/REPO --apply --disable wiki --disable projects --disable discussions
dot tool github baseline OWNER/REPO --secret HOMEBREW_TAP_TOKEN --apply
```

## Decisions

| Setting                                                                      | Applied when                                               |
| ---------------------------------------------------------------------------- | ---------------------------------------------------------- |
| Squash-only (`PR_TITLE`+`PR_BODY`), auto-delete branches, branch sync        | Always                                                     |
| Secret scanning & push protection                                            | Public or `secret_scanning` available                      |
| Dependabot alerts & security updates                                         | Always per [dependabot](../../dependabot.md)               |
| Full-SHA pins, read-only `GITHUB_TOKEN`, no Actions PR approvals             | Actions enabled                                            |
| Outside-contributor fork PR approval                                         | Public + Actions enabled                                   |
| Immutable releases, `Protect release tags` (`v*`), and `pypi`/`release` envs | Public + Actions enabled, or release/env (plan permitting) |
| `Protect default branch`                                                     | Always (plan permitting)                                   |
| Private vulnerability reporting                                              | Public                                                     |

### Rulesets and releases

- **Immutable releases & envs**: Upload assets before publishing, and rerun baseline after a repo's first release or new publishing environment.
- **Environment preservation**: Environment `PUT` preserves reviewers, `prevent_self_review`, and `wait_timer`, and surfaces extra policies in `drift`.
- **Ruleset scope**: `Protect default branch` blocks deletion, force-pushes, and merge commits (`required_linear_history`) without requiring PRs.
- **Tag protection and bypass**: `Protect release tags` protects `refs/tags/v*`, and both enforce with `bypass_actors: []` (no admin bypass).
- **Overwrite semantics**: Already-compliant rulesets (including extra required status checks or stricter bypass settings) are preserved, while incomplete owned rulesets are repaired via `PUT` and duplicates abort.

## Gotchas

### Plan and org limits

- **Free-plan limits**: Private secret scanning requires Secret Protection/GHAS, and private rulesets (403 on Free) are noted instead of forced.
- **Org rulesets**: `rules/branches/<branch>` merges org and repo rules, so mutate only the repo's owned ruleset.
- **Owner-level `.github` defaults**: Public `<owner>/.github` covers all public repos unless a local override like [SECURITY.md](../../../templates/SECURITY.md) is needed.
- **Personal vs org hardening**: Remove inactive collaborators on user repos (downgrade to `pull` returns 422), and harden orgs with temporary `dot login github --grant admin:org`.

## Documentation

- [Rulesets API](https://docs.github.com/en/rest/repos/rules)
- [Dependabot API](https://docs.github.com/en/rest/repos/repos#enable-dependabot-security-updates)
- [Vulnerability reporting API](https://docs.github.com/en/rest/repos/repos#enable-private-vulnerability-reporting-for-a-repository)
- [Actions permissions](https://docs.github.com/en/rest/actions/permissions)
- [Immutable releases](https://docs.github.com/en/code-security/concepts/supply-chain-security/immutable-releases)
- [Default health files](https://docs.github.com/en/communities/setting-up-your-project-for-healthy-contributions/creating-a-default-community-health-file)
