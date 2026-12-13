---
name: git-add-commit-push
description: "Stage, commit, push, and recover hook failures within the authorized scope."
---

# Git Add, Commit, and Push

Stage, commit, and push authorized changes while preserving unrelated work and healing hook failures within scope ([commit messages](../SKILL.md#commit-messages)).

## Workflow

### 1. Inspect scope, branch, and index

- Check `git status --short --branch`, `git diff`, and `git diff --cached`, applying any PR or branch rules via [git-worktree](git-worktree/GUIDE.md).
- Keep existing staged selections, stage only intended files or hunks (never `git add -A`), and stop if nothing authorized remains.

### 2. Validate and commit

- Confirm affected tests, static gates, secret scans (`betterleaks`), and any risk-gated fresh-session reviews per `AGENTS.md` have passed on the exact candidate (skipping trivial edits and unchanged candidates).
- Commit with a [Conventional Commit](../SKILL.md#commit-messages) subject (adding `-m "<body>"` when root-cause or trade-off context helps future readers).

```bash
git commit -m "<subject>"
```

### 3. Heal pre-commit hook failures

- Fix the root cause, format only intended paths (use an isolated candidate for whole-tree formatters on dirty trees), restage authorized fixes, and retry.

### 4. Push, heal pre-push, and verify

- Confirm the remote target and push (`dot`'s `push.autoSetupRemote` and `push.default=current` handle new branches without `-u`).
- On pre-push failures, fix failing tests or `check:network` checks without weakening assertions, amending only the unpublished commit just created when fixes belong to its scope (else make a separate authorized commit), and reconcile remote refs before retrying uncertain pushes.
- Confirm the remote ref matches the local SHA and report subject, SHA, and destination (hosted CI is separate).

## Gotchas

- **Keep hooks enabled**: Never pass `--no-verify` or `LEFTHOOK=0`, and verify `lefthook check-install` exits `0` when a Lefthook config exists (run `mise run install` on fresh clones). Commit-only workflows still need affected test and review gates run explicitly because `pre-commit` runs fast format and lint checks while full suites live in `pre-push`.
- **Split mixed dirty trees in a detached worktree**: Partial staging hides unstaged hunks during Lefthook runs. Save unrelated staged hunks (`git diff --cached -- <unrelated> > "$tmp/unrelated.patch"`), capture `snap=$(git stash create)` (guard `[ -n "$snap" ]`, since `git stash create` returns empty when only untracked files changed), open a detached [worktree](git-worktree/GUIDE.md) at `HEAD` with hooks active, apply tracked files via `git checkout "$snap" -- <paths>` or context patches from `git diff HEAD "$snap" -- <path>` (never `git apply --unidiff-zero`), copy intended untracked files, commit sequentially to `<tip>`, diff `<tip>` against `"$snap"` to confirm only unrelated tracked edits remain, then run `git reset <tip>` in the source checkout and restore unrelated staged hunks with `git apply --cached`.
- **Preserve commit and tag signing**: Never pass `--no-gpg-sign` or override `commit.gpgSign`, create signed tags via `git tag NAME -m MSG` (explicit `-a` skips signing), and report signing errors directly.
- **Never amend user or published commits** during hook recovery, and classify rejected pushes separately (branch protection -> open a PR, non-fast-forward race -> preserve both histories, auth failure -> report directly).

## Documentation

- [Git push](https://git-scm.com/docs/git-push)
- [Lefthook](lefthook.md)
- Companion skills: [git-worktree](git-worktree/GUIDE.md), [pull-request](../../github/references/pull-request.md), [resolve-conflicts](resolve-conflicts.md).
