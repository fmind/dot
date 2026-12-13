---
name: resolve-conflicts
description: "Resolve Git merge or rebase conflicts by both sides' intent and verify the result."
---

# Resolve Conflicts

Complete a paused `git merge` or `git rebase` by preserving both sides' intent rather than blindly taking `--ours` or `--theirs`. Report wrong bases or unsafe states before aborting.

## Workflow

### 1. Inspect both sides

- Review the commits touching each conflicted path (`--merge` supports rebase since Git 2.45).

```bash
git log --merge --oneline -- <file>
```

### 2. Resolve and continue

- Regenerate lockfiles and generated outputs via their owners (`uv lock`) rather than hand-merging.
- Stage resolved files and continue non-interactively.

```bash
GIT_EDITOR=true git rebase --continue
# or for a merge:
GIT_EDITOR=true git merge --continue
```

### 3. Gate and push only when authorized

- Run `mise run all` (apply the [dirty-tree rule](../../mise/SKILL.md#gotchas) if unrelated edits exist).
- Rewritten private branches require explicit authority for `git push --force-with-lease`, and never force-push `main` or shared branches.

## Gotchas

- **Managed Git config**: `fmind/dot` enables `merge.conflictStyle=zdiff3` and `rerere` globally, so never persist those settings on external machines without consent.

## Documentation

- [git merge](https://git-scm.com/docs/git-merge#_how_to_resolve_conflicts)
- [git rebase](https://git-scm.com/docs/git-rebase)
- Adapted from [mattpocock/skills resolving-merge-conflicts](https://github.com/mattpocock/skills/blob/321658273cb1d20b76026717d027d505790106d4/skills/engineering/resolving-merge-conflicts/SKILL.md) (removed upstream in `daa01d8`)
- Companion skills: [git-add-commit-push](git-add-commit-push.md), [mise](../../mise/SKILL.md).
