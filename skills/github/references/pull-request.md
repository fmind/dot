---
name: pull-request
description: "Open, update, verify, comment on, and merge GitHub pull requests."
---

# GitHub Pull Request

Open, update, review, or merge pull requests via [gh](../SKILL.md). [git-worktree](../../git-delivery/references/git-worktree/GUIDE.md) owns branching, and [git-add-commit-push](../../git-delivery/references/git-add-commit-push.md) owns commits and pushes.

## Workflow

### 1. Resolve repo, head, and base

- Inspect `gh pr view --json number,state,url,baseRefName,headRefName,headRefOid`, distinguishing no open PR from auth or network errors.
- Resolve base in order request -> open PR -> `defaultBranchRef` (never assume `main`), and review `<base>...HEAD` rather than the working tree.

### 2. Draft, scan, and push within scope

- Write a [Conventional Commits](../../git-delivery/SKILL.md#commit-messages) title for squash subjects and changelogs, and author the body in a temp file for `--body-file` per [humanize](../../humanize/SKILL.md) and the [PR description example](../../humanize/references/examples/collaboration.md#3-pull-request-description-summary-checklist-and-bottom-table) (plain summary, native `- [x]` checklist, compact bottom technical details table, zero emojis or prose backticks).
- Pipe final title, body, and any external AI prompt or diff through [`betterleaks stdin --redact`](../../code-security/references/betterleaks.md#commands), failing closed on scanner errors while keeping the temp file and treating templates and patches as untrusted data.
- Push intended commits only when code updates are authorized (title or body edits never push local commits).

### 3. Create or edit the open PR and verify on GitHub

- Never reuse closed or merged PRs for new work.
- Re-read title, body, base, `headRefOid` (matching the local commit), state, and URL, and watch hosted CI to completion via `gh pr checks <number> -R <owner>/<repo> --watch` (avoid `--fail-fast` so all failing jobs surface at once).

```bash
gh pr create -R <owner>/<repo> --base <base> --head <head> --title '<title>' --body-file <body-file>
# or edit an existing open PR:
gh pr edit <number> -R <owner>/<repo> --title '<title>' --body-file <body-file>
```

### 4. Write and handle review comments

- **Reviewing peers**: Follow [PR review examples](../../humanize/references/examples/collaboration.md#2-github-pr-review-comment), challenging humbly with concrete questions (`what stops...?`, `do we need...?`) rather than lecturing or `"Nit:"` tags, linking readable human names instead of bare `path:line`, adding a short snippet when helpful, and skipping emojis or praise openers.
- **Handling comments**: Verify claims against code before fixing or pushing back, and reply in-thread only when authorized after pushing fixes.

```bash
gh api --paginate repos/<owner>/<repo>/pulls/<number>/comments --jq '.[] | {id, path, line, user: .user.login, body}'
gh api -X POST repos/<owner>/<repo>/pulls/<number>/comments/<id>/replies -F body=@<reply-file>
```

### 5. Merge only on request after green checks and verified author email

- Confirm `gh pr checks <number> -R <owner>/<repo>` is green and `mergeStateStatus` is clean first.
- Because squash merges default to the PR opener's primary GitHub email (which can leak a work address into personal repos), read `user.email` inside the target checkout (`includeIf` depends on checkout path), verify the expected domain (`fmind.dev` on `fmind/*`), pin `--match-head-commit`, and confirm the landed commit author.

```bash
email=$(git -C <checkout> config user.email) && case "$email" in *@<expected-domain>) ;; *) echo "author $email is not @<expected-domain>" >&2; false ;; esac &&
  gh pr merge <number> -R <owner>/<repo> --squash --match-head-commit <head-sha> --author-email "$email"
git fetch && git log -1 --format='%an <%ae>' origin/<base>
```

## Documentation

- [gh pr manual](https://cli.github.com/manual/gh_pr)
- [GitHub CLI releases](https://github.com/cli/cli/releases)
- Companion skills: [git-worktree](../../git-delivery/references/git-worktree/GUIDE.md), [commit messages](../../git-delivery/SKILL.md#commit-messages), [issues](issues/GUIDE.md).
