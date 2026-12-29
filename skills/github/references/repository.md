---
name: repository
description: "Set GitHub repo description, homepage, topics, merge policy, and security settings."
---

# GitHub Repository

Set repository metadata and topics via `gh` per [github](../SKILL.md).

Run the settings baseline only for new solo-maintained repos or explicit settings passes, never on metadata-only requests.

## Metadata and topics

- Derive a single-line `<140`-char description, canonical homepage URL, and `3` to `6` lowercase `[a-z0-9-]` topics (`<=50` chars) from the manifest and `README.md`.
- Replace topics declaratively via `PUT`, never pass `--visibility` unasked, and re-read live repo metadata with `gh repo view`.

```bash
repository="$(gh repo view --json nameWithOwner | jq -er .nameWithOwner)"
gh repo edit "$repository" --description "<description>" --homepage "<homepage-url>"
jq -nc '{names: ["tag1", "tag2", "tag3"]}' | gh api --method PUT "repos/$repository/topics" --input -
```

## Settings baseline

Apply to new solo-maintained `github.com` repos or explicit settings passes, preserving team policies unless removal is requested.

`dot tool github baseline` defaults to a GET-only check and writes idempotently only with `--apply`.

- Pass `--disable wiki --disable projects --disable discussions` on new repos (on existing repos, pass only requested removals).
- Pass `--skip-sha-pinning` while workflows have unpinned `uses:` per [arbitre](arbitre.md).
- Pass repeatable `--secret NAME` (or `ENV:NAME` on one repo) to sync `release` or `production` secrets from `dot secret`.
- With `--owner`, `NAME` auto-discovers target environments from `.github/workflows/*.yml`.
- Secret sync fails closed on missing secrets, dynamic environments, non-`v*` `release` policies, or unlocked `production` environments.
- Run read-only first, then `--apply` (aborts on failed reads or duplicate rulesets), inspecting `state`, `changed`, `notes`, and `drift` in JSON.

```bash
dot tool github baseline OWNER/REPO
dot tool github baseline --owner OWNER --check
dot tool github baseline OWNER/REPO --apply --disable wiki --disable projects --disable discussions
dot tool github baseline --owner OWNER --secret WORKFLOW_DISPATCH_TOKEN --apply
```

| Setting                                                                      | Applied when                                               |
| ---------------------------------------------------------------------------- | ---------------------------------------------------------- |
| Squash-only (`PR_TITLE`+`PR_BODY`), auto-delete branches, branch sync        | Always                                                     |
| Secret scanning & push protection                                            | Public or `secret_scanning` available                      |
| Dependabot alerts & security updates                                         | Always per [dependabot](dependabot.md)                     |
| Full-SHA pins, read-only `GITHUB_TOKEN`, no Actions PR approvals             | Actions enabled                                            |
| Outside-contributor fork PR approval                                         | Public + Actions enabled                                   |
| Immutable releases, `Protect release tags` (`v*`), and `pypi`/`release` envs | Public + Actions enabled, or release/env (plan permitting) |
| `Protect default branch`                                                     | Always (plan permitting)                                   |
| Private vulnerability reporting                                              | Public                                                     |

## Gotchas

### Rulesets and releases

- **Immutable releases & envs**: Upload assets before publishing, and rerun baseline after a repo's first release or new publishing environment.
- **Environment preservation**: Environment `PUT` preserves reviewers, `prevent_self_review`, and `wait_timer`, and surfaces extra policies in `drift`.
- **Ruleset scope**: `Protect default branch` blocks deletion, force-pushes, and merge commits (`required_linear_history`) without requiring PRs.
- **Tag protection and bypass**: `Protect release tags` protects `refs/tags/v*`, and both enforce with `bypass_actors: []` (no admin bypass).
- **Overwrite semantics**: Preserve compliant rulesets (extra checks or stricter bypass), repair incomplete owned rulesets via `PUT`, and abort on duplicates.

### Plan and org limits

- **Free-plan limits**: Private secret scanning requires Secret Protection/GHAS, and private rulesets (403 on Free) are noted instead of forced.
- **Org rulesets**: `rules/branches/<branch>` merges org and repo rules, so mutate only the repo's owned ruleset.
- **Owner-level `.github` defaults**: Public `<owner>/.github` covers all public repos unless a local override like [SECURITY.md](../templates/SECURITY.md) is needed.
- **Personal repos**: Remove inactive collaborators because downgrading to `pull` returns HTTP 422.
- **Org hardening**: Request temporary access via `dot login github --grant admin:org`.
