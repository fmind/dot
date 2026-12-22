---
name: jujutsu
description: "Work safely in colocated Jujutsu (jj) repos: detached HEAD, snapshots, non-interactive commits, hooks, bookmarks."
---

# Jujutsu (jj) in Colocated Repos

Activate this workflow only when `.jj/` already exists (`test -d .jj` or `jj root`).

Never initialize `jj` in a pure Git repository unless explicitly asked, and keep Git LFS repositories (`filter=lfs` in `.gitattributes`) pure Git.

Before colocating a repository, mirror any repo-local `[user]` identity from `.git/config` into `~/.config/jj/conf.d/local.toml`, and run `jj bookmark track <branch>@origin` after `jj git init` so `jj git fetch` updates the local bookmark.

## Workflow

### 1. Detect colocation and inspect state

- When `.jj/` is present, Git `HEAD` is intentionally detached.
- Never run mutating Git commands (`git add`, `git commit`, `git switch`, `git checkout`, `git stash`, `git reset`) in a colocated repo.
- Inspect mutable state non-interactively with `--no-pager` so commands never hang in headless or `TERM=dumb` shells.

```bash
test -d .jj
jj --no-pager status
jj --no-pager log -r '::@ & mutable()' -n 5
jj --no-pager diff --stat
```

### 2. Isolate task edits from unrelated work

- If `@` already holds unrelated user edits, isolate task work on top or as a sibling revision.
- Use `jj workspace add <dest>` when parallel agents need to touch overlapping files.
- Prefix in-progress descriptions with `wip:` or `private:` so `dot`'s `git.private-commits` rule blocks accidental pushes.

```bash
# on top of @:
jj new -m "wip: <task>"
# as a sibling of @:
jj new <base> -m "wip: <task>"
```

### 3. Run gates explicitly before committing

- `jj` does not run Git hooks (`lefthook` `pre-commit` or `pre-push`).
- Run `mise run check`, `betterleaks`, `dot privacy`, affected tests, or `lefthook run pre-commit --all-files --no-stage-fixed` and `lefthook run pre-push` before committing or pushing.

### 4. Commit non-interactively with explicit paths

- Never invoke interactive TUI editors (`jj split` without filesets, `jj squash -i`, or `jj describe` without `-m`).
- Use `jj commit` with explicit paths to commit authorized edits with a [Conventional Commit](../SKILL.md#commit-messages) message while moving unrelated edits into the new `@`.
- Use `jj describe` and `jj new` only when every change in `@` belongs to the task.

```bash
jj commit -m "<type>(<scope>): <description>" <path1> <path2>
# only when every change in @ belongs to the task:
jj describe -m "<subject>" && jj new
```

### 5. Push bookmarks only with explicit authority

- Move or create the target bookmark explicitly, push only that bookmark (never `--all`), and verify the resulting ref.

```bash
jj bookmark set <branch> -r <rev>
jj git push --bookmark <branch>
jj --no-pager log -r '<branch>'
```

## Gotchas

- **Never undo or abandon user work**: Restrict `jj undo`, `jj abandon`, and `jj op restore` strictly to changes created by the current task, or ask first.
- **Preserve SSH signing and `private-commits`**: Never override `signing.behavior` or bypass `git.private-commits`.
- **Conflicts do not block commits**: Run `jj --no-pager log -r 'conflicts()'` before declaring work ready, and resolve conflict markers explicitly.
- **Always pass `--no-pager` and `-m`**: Prevents headless or `TERM=dumb` agent runs from blocking on pagers or editors.

## Documentation

- [Jujutsu docs](https://docs.jj-vcs.dev/latest/)
- [Git compatibility](https://docs.jj-vcs.dev/latest/git-compatibility/)
- [Bookmarks](https://docs.jj-vcs.dev/latest/bookmarks/)
- [git-add-commit-push](git-add-commit-push.md)
- [git-worktree](git-worktree.md)
- [lefthook](lefthook.md)
- [resolve-conflicts](resolve-conflicts.md)
