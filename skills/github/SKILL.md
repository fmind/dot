---
name: github
description: "GitHub via gh (issues, PRs, repos, Actions), repo bootstrap, LICENSE, CI/CD, Dependabot."
---

# GitHub & Actions

Use `gh` for authenticated GitHub reads and writes, repository bootstrap, licenses, pinned GitHub Actions CI/CD, Dependabot, and arbitre.

[git-delivery](../git-delivery/SKILL.md) owns commits, branches, pushes, hooks, and releases.

## Workflow (`gh` CLI)

### 1. Resolve host and repository

- Confirm the target repository via `gh repo view`, never by printing raw remote URLs.
- Pass `-R <owner>/<repo>` on CLI commands and `--hostname <host>` on `gh api` calls.

```bash
gh repo view --json nameWithOwner
```

### 2. Verify authentication

- Check active host auth without `--json`, since `--json` can exit `0` on failed auth.
- Never print tokens or pass `--show-token`, and follow [dot-cli authentication](../dot-cli/references/authentication.md) for account switches or scopes.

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

- Shape prose with [humanize](../humanize/SKILL.md), scan payloads for secrets before sending, and pass `--body-file` or `gh api --input`.
- Re-read modified fields before retrying any failed or partial write.

```bash
betterleaks stdin --redact < body.md
```

## Task guides

<!-- guides:start -->

- [arbitre](references/arbitre.md): Lint and audit GitHub Actions workflows and Dependabot with arbitre.
- [bootstrap](references/bootstrap.md): Create a new repository: location, visibility, stack composition, shared layer, checks, and first push.
- [ci-cd](references/ci-cd/GUIDE.md): Wire Python and Go CI, scheduled security scans, and OIDC PyPI/OCI/Pages/GoReleaser CD.
- [dependabot](references/dependabot.md): Configure Dependabot for monthly Actions bumps and security-only lockfile PRs.
- [issues](references/issues/GUIDE.md): Plan, draft, deduplicate, update, link, and close GitHub issues.
- [project-license](references/project-license/GUIDE.md): Choose, write, and declare a repository LICENSE (MIT, CC-BY-4.0, or proprietary) by namespace and content.
- [pull-request](references/pull-request.md): Open, update, verify, comment on, and merge GitHub pull requests.
- [repository](references/repository/GUIDE.md): Set GitHub repo description, homepage, topics, merge policy, and security settings.
- [update-ignores](references/update-ignores.md): Audit and fix .gitignore, .ignore, .dockerignore, and tool excludes for the stack.

<!-- guides:end -->

## Official Skills

- Upstream `cli/cli` ships `gh`, skipped alongside this skill per [vendor-skill policy](../agent-harnesses/references/vendor-skills.md#name-collisions), and `gh-skill`.

## Documentation

- [GitHub CLI manual](https://cli.github.com/manual/)
- [GitHub Actions](https://docs.github.com/en/actions)
- [Dependabot](https://docs.github.com/en/code-security/how-tos/secure-your-supply-chain)
- [git-delivery](../git-delivery/SKILL.md)
- [mise](../mise/SKILL.md)
- [code-security](../code-security/SKILL.md)
