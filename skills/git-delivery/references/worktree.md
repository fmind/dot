---
name: worktree
description: "Create Git branches, worktrees, or isolated snapshots of uncommitted work."
---

# Worktree

Create a local branch, linked worktree, or isolated dirty-tree clone and report the exact candidate tested.

## Workflow

### 1. Branch in place when clean

- Name branches `<type>/<slug>` using a Conventional Commit type and lowercase kebab-case.
- Stop if the branch already exists, and never stash or reset to switch branches.

```bash
git switch -c <branch> <base>
```

### 2. Choose the right isolation mode

- Pick a detached worktree to inspect a commit, a branch worktree to edit a branch, or a disposable clone for uncommitted edits and isolated hooks.
- `invoke_subagent` with `Workspace="share"` or `"branch"` snapshots staged, unstaged, and untracked edits automatically per [agy features](../../agent-harnesses/references/agy-cli/features.md).

```bash
# inspect a commit:
git worktree add --detach <dest> <rev>
# build on a new branch:
git worktree add -b <branch> <dest> <base>
```

### 3. Snapshot a dirty tree

- Clone without hardlinks or checkout and detach at the recorded `HEAD`.
- Copy tracked and untracked files, modes, unfollowed symlinks, and deletions via `git ls-files --cached --others --exclude-standard -z`.
- Exclude ignored caches, `.venv`, and secrets from snapshots.
- Diff against `<source>` before running checks.

```bash
git clone --no-hardlinks --no-checkout <source> <dest>
```

### 4. Gate in isolation

- Isolate test ports, databases, and mutable caches.
- Pass `MISE_TRUSTED_CONFIG_PATHS=<dest>` instead of persisting `mise trust`.

### 5. Clean up and report

- Inspect formatter diffs before copying edits back, and preserve the source index.
- Remove only task-created worktrees or clones with no unique work left, and report the tested SHA, overlaid paths, gate results, and any kept workspace.

### Split mixed dirty trees

1. Save unrelated staged hunks with `git diff --cached -- <unrelated>` and capture `snap=$(git stash create)` (guard `[ -n "$snap" ]` for untracked-only edits).
1. Open a detached worktree at `HEAD` with hooks active, copy untracked files, and apply tracked edits via `git checkout "$snap" -- <paths>` (never `--unidiff-zero`).
1. Commit sequentially to `<tip>`, and diff `<tip>` against `"$snap"` to confirm only unrelated tracked edits remain.
1. Run `git reset <tip>` in the source checkout, and restore unrelated staged hunks with `git apply --cached`.

## Gotchas

### Isolation boundaries

- **Linked worktrees are not sandboxes**: They share `.git` objects, refs, config, and hooks.
- **Replace external symlinks**: Symlinks pointing back into `<source>` break isolation, so swap in fixtures or stop that test.

### Dirty-tree safety

- **Clean `HEAD` differs from dirty checkout**: Passing in a clean worktree never proves uncommitted edits.
- **Never force reuse**: Never force, stash, reset, or clean a busy branch or dirty path.
