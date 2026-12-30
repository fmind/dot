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

- Pick a detached worktree to inspect a commit, or a branch worktree to edit a branch.
- Use a disposable clone (`git clone --no-hardlinks`) to gate uncommitted edits without touching the source checkout.

```bash
# inspect a commit:
git worktree add --detach <dest> <rev>
# build on a new branch:
git worktree add -b <branch> <dest> <base>
```

### 3. Gate in isolation and clean up

- Copy tracked and untracked files (excluding `.git`, `.venv`, and secrets) into a disposable clone when gating a dirty tree.
- Pass `MISE_TRUSTED_CONFIG_PATHS=<dest>` instead of persisting `mise trust`.
- Isolate test ports, databases, and mutable caches.
- Inspect formatter diffs before copying edits back, preserve the source index, and remove task-created worktrees or clones once no unique work remains.

## Gotchas

- **Linked worktrees are not sandboxes**: They share `.git` objects, refs, config, and hooks.
- **Clean `HEAD` differs from dirty checkout**: Passing in a clean worktree never proves uncommitted edits.
- **Replace external symlinks**: Symlinks pointing back into `<source>` break isolation.
- **Never force reuse**: Never force, stash, reset, or clean a busy branch or dirty path.
