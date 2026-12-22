---
name: git-delivery
description: "Commit, push, release (Conventional Commits, signed tags), branches, worktrees, Jujutsu (jj), conflicts, Lefthook hooks."
---

# Git Delivery

Deliver only authorized changes while preserving the index, branch state, and enabled Git hooks across branching, commits, pushes, and releases.

## Workflow

### 1. Confirm authority and target branch

- Inspect the active branch and unmerged work before switching, and never overwrite existing branches or move unrelated commits.
- Keep history investigation read-only by fetching into an isolated clone and bisecting in a disposable worktree.
- Require explicit authority before pulling or rewriting history.

### 2. Match the requested boundary

- For commit-only requests, keep the staged selection and stop at `git commit`.
- For delivery requests, stage and push only intended changes without publishing a release.

### 3. Select branch, PR, or release mode

- Follow [git-worktree](references/git-worktree.md) and [pull-request](../github/references/pull-request.md) when branching or opening a PR.
- In colocated Jujutsu repos (`.jj/` present), follow [jujutsu](references/jujutsu.md) instead of mutating Git commands and run Git hooks explicitly, since Git `HEAD` is detached by design and `jj` skips hooks.
- For releases, prefer the repository's native release task over manual steps.

### 4. Verify delivery

- Confirm the exact commit SHA, remote ref, and publication level after pushing.
- Keep published tags immutable and Git hooks enabled.

## Commit messages

### Message format

- **Use Conventional Commits with _why_ context**: Format headers as `<type>(<scope>): <description>` using `feat`, `fix`, `chore`, `docs`, `refactor`, `test`, `perf`, `ci`, `build`, `style`, or `revert` (imperative, `<72` chars, `!` before `:` for breaking changes).
- **Add concise rationale on non-trivial changes**: Explain root cause, trade-offs, or migration notes in the body, with zero AI attribution or `Co-authored-by` trailers.

### Staging, LFS, and tags

- **Commit only staged changes**: Never auto-stage unrelated files, and report hook failures or empty indexes without amending.
- **Keep `git lfs` explicit**: Never run `git lfs install` globally or auto-fetch or upload LFS blobs without repo confirmation.
- **Push tags explicitly**: Avoid `push.followTags=true` or `--follow-tags`, and push explicit `"refs/tags/$tag"` only when releasing.

## Task guides

<!-- guides:start -->

- [git-add-commit-push](references/git-add-commit-push.md): Stage, commit, push, and recover hook failures within the authorized scope.
- [git-worktree](references/git-worktree.md): Create Git branches, worktrees, or isolated snapshots of uncommitted work.
- [jujutsu](references/jujutsu.md): Work safely in colocated Jujutsu (jj) repos: detached HEAD, snapshots, non-interactive commits, hooks, bookmarks.
- [lefthook](references/lefthook.md): Configure local Lefthook Git hooks via mise tasks.
- [release](references/release/GUIDE.md): Prepare, publish when requested, or verify versioned releases.
- [resolve-conflicts](references/resolve-conflicts.md): Resolve Git merge or rebase conflicts by both sides' intent and verify the result.

<!-- guides:end -->

## Documentation

- [Git reference](https://git-scm.com/docs)
- [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/)
- [Git LFS](https://git-lfs.com/)
- [github](../github/SKILL.md)
- [full-review](../full-review/SKILL.md)
