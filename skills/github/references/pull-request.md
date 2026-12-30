---
name: pull-request
description: "Open, update, verify, comment on, and merge GitHub pull requests."
---

# GitHub Pull Request

Open, update, review, or merge pull requests via [gh](../SKILL.md).

[worktree](../../git-delivery/references/worktree.md) owns branching, and [commit-and-push](../../git-delivery/references/commit-and-push.md) owns commits and pushes.

## Workflow

### 1. Resolve repo, head, and base

- Inspect the current PR and distinguish no open PR from auth or network errors.
- Resolve base in order request -> open PR -> `defaultBranchRef` (never assume `main`), and review `<base>...HEAD`.

```bash
gh pr view --json number,state,url,baseRefName,headRefName,headRefOid
```

### 2. Draft, scan, and push within scope

- Write a [Conventional Commits](../../git-delivery/SKILL.md#commit-messages) title, and draft the body per [humanize examples](../../humanize/references/examples/GUIDE.md).
- Follow the [scan, `--body-file`, and read-back](../SKILL.md#4-write-from-files-scan-and-read-back) loop with a plain summary, `- [x]` checklist, and compact bottom table.
- Push intended commits only when code updates are authorized (title or body edits never push local commits).

### 3. Create or edit the open PR and verify on GitHub

- Never reuse closed or merged PRs for new work, and re-read title, body, base, `headRefOid`, state, and URL.
- Watch hosted CI to completion without `--fail-fast` so all failing jobs surface at once.

```bash
gh pr create -R <owner>/<repo> --base <base> --head <head> --title '<title>' --body-file <body-file>
gh pr edit <number> -R <owner>/<repo> --title '<title>' --body-file <body-file>
gh pr checks <number> -R <owner>/<repo> --watch
```

### 4. Write and handle review comments

- **Reviewing peers**: Ask concrete, humble questions with readable link labels instead of bare `path:line` or `"Nit:"` tags.
- **Handling comments**: Verify claims against code before fixing or pushing back, and reply in-thread only when authorized after pushing fixes.

```bash
gh api --paginate repos/<owner>/<repo>/pulls/<number>/comments --jq '.[] | {id, path, line, user: .user.login, body}'
gh api -X POST repos/<owner>/<repo>/pulls/<number>/comments/<id>/replies -F body=@<reply-file>
```

### 5. Merge only on request after green checks and verified author email

- Confirm `gh pr checks` is green and `mergeStateStatus` is clean first.
- Squash merges default to the opener's primary GitHub email, so read `user.email` inside the target checkout and verify the expected domain.
- Pin `--match-head-commit` on `gh pr merge` and confirm the landed commit author afterward.

```bash
email=$(git -C <checkout> config user.email) && case "$email" in *@<expected-domain>) ;; *) echo "author $email is not @<expected-domain>" >&2; false ;; esac &&
  gh pr merge <number> -R <owner>/<repo> --squash --match-head-commit <head-sha> --author-email "$email"
git fetch && git log -1 --format='%an <%ae>' origin/<base>
```
