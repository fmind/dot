---
name: git-add-commit-push
description: "Stage, commit, push, and recover hook failures within the authorized scope."
---

# Git Add, Commit, and Push

Stage, commit, and push authorized changes while preserving unrelated work and healing hook failures within scope.

See [commit messages](../SKILL.md#commit-messages) for subject and trailer rules.

## Workflow

### 1. Inspect scope, branch, and index

- Check working-tree and staged status, applying any PR or branch rules via [git-worktree](git-worktree.md).
- Keep existing staged selections, stage only intended files or hunks (never `git add -A`), and stop if nothing authorized remains.

```bash
git status --short --branch
git diff
git diff --cached
```

### 2. Validate and commit

- Confirm affected tests, static gates, and `betterleaks` passed on the exact candidate.
- Run risk-gated fresh-session reviews per `AGENTS.md`, skipping trivial edits and unchanged candidates.
- Commit with a [Conventional Commit](../SKILL.md#commit-messages) subject, adding `-m "<body>"` when rationale helps future readers.

```bash
git commit -m "<subject>"
```

### 3. Heal pre-commit hook failures

- Fix the root cause, format only intended paths (use an isolated candidate for whole-tree formatters on dirty trees), restage authorized fixes, and retry.

### 4. Push, heal pre-push, and verify

- Confirm the remote target and push (`dot`'s `push.autoSetupRemote` and `push.default=current` handle new branches without `-u`).
- On pre-push failures, fix failing tests or checks without weakening assertions, and reconcile remote refs before retrying uncertain pushes.
- Amend only the unpublished commit just created when fixes belong to its scope, or make a separate authorized commit otherwise.
- Confirm the remote ref matches the local SHA and report subject, SHA, and destination (hosted CI is separate).

## Gotchas

### Hooks and partial staging

- **Keep hooks enabled**: Never pass `--no-verify` or `LEFTHOOK=0`, and verify `lefthook check-install` exits `0` when configured (`mise run install` on fresh clones).
- **Run full suites on commit-only tasks**: `pre-commit` runs fast format and lint checks while full suites live in `pre-push`, so run affected gates explicitly before commit-only handoffs.
- **Split mixed dirty trees**: Partial staging hides unstaged hunks during Lefthook runs, so use the detached worktree flow in [git-worktree](git-worktree.md#split-mixed-dirty-trees).

### Signing and commit safety

- **Preserve signing**: Never pass `--no-gpg-sign` or override `commit.gpgSign`, and report signing errors directly.
- **Create signed tags safely**: Use `git tag -s NAME -m MSG` and `git verify-tag NAME` because explicit `-a` bypasses `tag.forceSignAnnotated`.
- **Never amend user or published commits**: Leave existing history intact during hook recovery.

### Push rejections

| Rejection reason      | Action                                   |
| --------------------- | ---------------------------------------- |
| Branch protection     | Open a pull request instead of forcing   |
| Non-fast-forward race | Fetch and preserve both commit histories |
| Auth failure          | Report the error directly without retry  |

## Documentation

- [Git push](https://git-scm.com/docs/git-push)
- [Lefthook](lefthook.md)
- [git-worktree](git-worktree.md)
- [pull-request](../../github/references/pull-request.md)
- [resolve-conflicts](resolve-conflicts.md)
