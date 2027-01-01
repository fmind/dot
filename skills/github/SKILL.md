---
name: github
description: "GitHub via gh (issues, PRs, repos, Actions), repo bootstrap, ignores, CI/CD, Dependabot, arbitre."
---

# GitHub & Actions

Use `gh` for authenticated GitHub reads and writes, repository bootstrap, ignores, pinned GitHub Actions CI/CD, Dependabot, and arbitre.

[git-delivery](../git-delivery/SKILL.md) owns commits, branches, pushes, hooks, and releases.

## Workflow (`gh` CLI)

### 1. Resolve host and repository

- Confirm the target repository via `gh repo view`, never by printing raw remote URLs.
- Pass `-R <owner>/<repo>` on CLI commands and `--hostname <host>` on `gh api` calls.

```bash
gh repo view --json nameWithOwner
```

### 2. Verify authentication

- Check active host auth without `--json` for exit-code gating. If using `--json`, inspect both stdout and stderr because `--json` can exit `0` on failure.
- Never print tokens or pass `--show-token`, and follow [workstation authentication](../workstation/references/authentication.md) for account switches or scopes.

```bash
gh auth status --active --hostname <host>
```

### 3. Use bounded native reads

- Always pass `--limit` and explicit `--json` fields on list queries.
- Use native file, directory, and failed-job log readers instead of cloning or dumping full logs.

```bash
gh repo read-file <path> -R <owner>/<repo> --ref <sha>
gh repo read-dir <path> -R <owner>/<repo> --ref <sha>
gh run view <run-id> --job <job-id> --log-failed
```

### 4. Write from files, scan, and read back

- Shape external or stakeholder-facing prose with [humanize](../humanize/SKILL.md), scan payloads for secrets before sending, and pass `--body-file` or `gh api --input`.
- Re-read modified fields before retrying any failed or partial write.

```bash
betterleaks stdin --redact=100 --no-banner < body.md
```

## Task guides

<!-- guides:start -->

- [bootstrap](references/bootstrap.md): Create a new repository: location, visibility, license, stack composition, ignore hygiene, and first push.
- [ci-cd](references/ci-cd.md): Wire Go and Python CI, scheduled security scans, GoReleaser/PyPI CD, and arbitre workflow linting.
- [dependabot](references/dependabot.md): Configure Dependabot for security-only grouped lockfile PRs and optional Docker bumps.
- [issues](references/issues.md): Plan, draft, deduplicate, update, and close GitHub issues.
- [pull-request](references/pull-request.md): Open, update, verify, comment on, and merge GitHub pull requests.
- [repository](references/repository.md): Set GitHub repo description, homepage, topics, and repository settings.

<!-- guides:end -->

## Documentation

- [git-delivery](../git-delivery/SKILL.md)
- [mise](../mise/SKILL.md)
- [code-security](../code-security/SKILL.md)
