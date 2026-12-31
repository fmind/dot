---
name: commit-and-push
description: "Stage, commit, push, heal hooks, and resolve conflicts within authorized scope."
---

# Commit and Push

Stage, commit, and push authorized changes while preserving unrelated work and healing hook failures within scope.

See [commit messages](../SKILL.md#commit-messages) for subject and trailer rules.

## Workflow

### 1. Inspect scope, branch, and index

- Check working-tree and staged status, keeping existing staged selections and staging only intended paths or hunks (never `git add -A`).
- Apply branch or snapshot rules via [worktree](worktree.md), and stop if nothing authorized remains.

```bash
git status --short --branch
git diff
git diff --cached
```

### 2. Validate and commit

- Confirm affected tests, static gates, and `betterleaks` passed on the exact candidate.
- Skip `fmind-review-*` subagents on routine commits, reserving them for explicit asks, PR/release gates, or untrusted boundaries per `AGENTS.md`.
- Commit with a [Conventional Commit](../SKILL.md#commit-messages) subject, adding `-m "<body>"` for non-trivial rationale.

```bash
git commit -m "<subject>"
```

### 3. Heal pre-commit hook failures

- Fix the root cause, format only intended paths (use an isolated candidate for whole-tree formatters on dirty trees), restage authorized fixes, and retry.

### 4. Push, heal pre-push, and verify

- Push directly without `-u` when `push.autoSetupRemote` is enabled.
- Fix failing pre-push checks without weakening assertions, and reconcile remote refs before retrying uncertain pushes.
- Amend only the unpublished commit just created when fixes belong to its scope, or make a separate authorized commit otherwise.
- Confirm remote ref matches local SHA and report subject, SHA, and destination (hosted CI is separate).

## Gotchas

### Hooks and partial staging

- **Keep hooks enabled**: Never pass `--no-verify` or `LEFTHOOK=0`, and verify `lefthook check-install` exits `0` when configured (run `lefthook install` if missing or stale).
- **Match gate scope**: Verify affected tests and checks on commit-only tasks (since `pre-commit` runs fast staged checks only), running full `mise run all` before push, PR, or shared-contract edits per [lefthook](lefthook.md).
- **Dirty trees and partial staging**: `pre-commit` stashes unstaged hunks (safe across separate files, risky with `stage_fixed: true` on same-file hunks).
- **Full-tree gates**: `pre-push` and `mise run all` read the full working tree, so gate mixed dirty trees in a disposable clone snapshot per [worktree](worktree.md).

### Signing and commit safety

- **Preserve signing**: Never pass `--no-gpg-sign` or override `commit.gpgSign`, and report signing errors directly.
- **Create signed tags safely**: Use `git tag -s NAME -m MSG` and `git verify-tag NAME` because explicit `-a` bypasses `tag.forceSignAnnotated`.
- **Never amend user or published commits**: Leave existing history intact during hook recovery.

### Merge and rebase conflicts

- **Conflict config**: Never persist global conflict settings (`merge.conflictStyle`, `rerere`) on external machines without consent.
- **Regenerate locks**: Inspect both sides with `git log --merge --oneline -- <file>`, regenerate lockfiles (`uv lock`, `mise lock`), and continue with `GIT_EDITOR=true`.
- **Gate dirty trees**: Run `mise run all` (via [worktree](worktree.md) on dirty trees), require authority for `--force-with-lease`, and never force-push `main`.

### Push rejections

| Rejection reason      | Action                                                                  |
| --------------------- | ----------------------------------------------------------------------- |
| Branch protection     | Open a [PR](../../github/references/pull-request.md) instead of forcing |
| Non-fast-forward race | Fetch and preserve both commit histories                                |
| Auth failure          | Report the error directly without retry                                 |
