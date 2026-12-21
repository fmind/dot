---
name: git-worktree
description: "Create Git branches, worktrees, or isolated snapshots of uncommitted work."
---

# Git Worktree

Create a local branch, linked worktree, or isolated dirty-tree clone and report the exact candidate tested.

## Workflow

### 1. Branch in place when clean

- Name branches `<type>/<slug>` using a Conventional Commit type and lowercase kebab-case.
- Stop if the branch already exists, and never stash or reset to switch branches.

```bash
git switch -c <branch> <base>
```

### 2. Choose the right isolation mode

- Use a detached worktree to inspect a commit, a branch worktree to build on a branch, or a disposable clone when uncommitted edits or independent refs and hooks are needed.
- In `agy` `1.5.5+`, `invoke_subagent` with `Workspace="share"` or `"branch"` snapshots staged, unstaged, and untracked edits up to 100k entries or 4 GiB automatically ([agy features](../../../agent-harnesses/references/agy-cli/references/features.md)).

```bash
# inspect a commit:
git worktree add --detach <dest> <rev>
# build on a new branch:
git worktree add -b <branch> <dest> <base>
```

### 3. Snapshot a dirty tree

- Clone without hardlinks or checkout and detach at the recorded `HEAD`.
- Copy tracked and untracked bytes, modes, unfollowed symlinks, and deletions from `git ls-files --cached --others --exclude-standard -z` (excluding ignored caches, `.venv`, and secrets), then diff against `<source>` before running checks.

```bash
git clone --no-hardlinks --no-checkout <source> <dest>
```

### 4. Gate in isolation

- Isolate test ports, databases, and mutable caches.
- Pass `MISE_TRUSTED_CONFIG_PATHS=<dest>` instead of persisting `mise trust`.

### 5. Clean up and report

- Inspect formatter diffs before copying edits back, and preserve the source index.
- Remove only task-created worktrees or clones with no unique work left (managed Fish hosts provide `gwt` and `gwd` helpers for linked worktree + Zellij session setup and cleanup), and report the tested SHA, overlaid paths, gate results, and any kept workspace.

### Split mixed dirty trees

1. Save unrelated staged hunks (`git diff --cached -- <unrelated> > "$tmp/unrelated.patch"`) and capture `snap=$(git stash create)` (guard `[ -n "$snap" ]`, since it returns empty when only untracked files changed).
2. Open a detached worktree at `HEAD` with hooks active, apply tracked files via `git checkout "$snap" -- <paths>` or context patches from `git diff HEAD "$snap" -- <path>` (never `git apply --unidiff-zero`), and copy intended untracked files.
3. Commit sequentially to `<tip>`, diff `<tip>` against `"$snap"` to confirm only unrelated tracked edits remain, then run `git reset <tip>` in the source checkout and restore unrelated staged hunks with `git apply --cached`.

## Gotchas

### Isolation boundaries

- **Linked worktrees are not sandboxes**: They share `.git` objects, refs, config, and hooks.
- **Replace external symlinks**: Symlinks pointing back into `<source>` break isolation, so swap in fixtures or stop that test.

### Dirty-tree safety

- **Clean `HEAD` != dirty checkout**: Passing in a clean worktree never proves uncommitted edits.
- **Never force reuse**: Never force, stash, reset, or clean a busy branch or dirty path.

## Documentation

- [Git worktree](https://git-scm.com/docs/git-worktree)
- [Git clone](https://git-scm.com/docs/git-clone)
- Companion skills: [mise](../../../mise/SKILL.md), [resolve-conflicts](../resolve-conflicts.md).
