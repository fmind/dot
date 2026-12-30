---
name: issues
description: "Plan, draft, deduplicate, update, and close GitHub issues."
---

# GitHub Issues

Plan, read, and update GitHub issues from verified repo and remote state via [gh](../SKILL.md).

Stay read-only until creation is authorized, and never leak private paths, credentials, customer data, or internal details into public repos.

## Workflow

### 1. Resolve repo and check duplicates

- Confirm `OWNER/REPO` via `gh repo view --json nameWithOwner,visibility`, never inferring from a similarly named checkout.
- Search open and closed issues before creating a new one, updating an existing issue when it shares the same root cause.

```bash
gh issue view <number> -R <owner>/<repo> --json number,title,body,state,labels,url
gh issue list -R <owner>/<repo> --state all --search '<distinct terms>' --limit 20 --json number,title,state,url
```

### 2. Draft concise, verifiable issues

- State the problem, proposed fix, acceptance criteria (`- [ ]`), evidence, and verification command.
- Shape complex feature requests or PRDs with [spec](../../docs/references/spec.md), and stop for approval unless creation is authorized.

### 3. Apply via `--body-file` and read back

- Follow the [scan, `--body-file`, and read-back](../SKILL.md#4-write-from-files-scan-and-read-back) loop and report live URLs.

```bash
gh issue create -R <owner>/<repo> --title '<title>' --body-file body.md
gh issue edit <number> -R <owner>/<repo> --body-file body.md
```

## Gotchas

- **Green is not closed**: Confirm acceptance criteria and the requested delivery boundary before running `gh issue close`.
- **Touch coordination fields only when asked**: Change assignees, milestones, projects, or comment pings only on explicit request.
