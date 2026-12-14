---
name: publish
description: "Commit, push atomic tags, publish via mise run release, verify CI/CD, and recover failures."
---

# Publish `fmind/dot` Release

Run only on `/dot-release` or an explicit release request after [Qualification](../SKILL.md#qualification) passes cleanly.

## Workflow

### 1. Confirm authority

- `/dot-release` or explicit release authority covers commits, pushing `main`, `mise run release`, and forward CI/CD fixes.
- Stop if any gate stays red or needs a user decision.

### 2. Commit and push `main`

- Group work into logical [Conventional Commits](../../../../skills/git-delivery/SKILL.md#commit-messages) so `mise run release` bumps the version accurately.
- Run `mise run all`, fetch, and push `main`.
- Integrate disjoint upstream commits without rewriting history, otherwise stop.

### 3. Cut and push the release

- Confirm `main` is clean and matches `origin/main`, then run `mise run release` (implemented in [release.py](../../../../dot/dot_tasks/release.py)).
- Preserve unrelated work if preflight stops.

```bash
mise run release        # interactive
# non-interactive when authorized:
mise run release -- -y
```

### 4. Verify CI/CD and release publication

- Confirm the tag triggers [cd.yml](../../../../.github/workflows/cd.yml), watch CI (including macOS) and CD to completion, and inspect the GitHub release.

```bash
gh run list --workflow cd.yml --branch <tag>
gh run watch <id> --exit-status
gh release view <tag>
# on failure:
gh run view <id> --log-failed
```

## Recovery

Inspect `git status --short`, local tags, and remote state first. On most failures, follow the exact retry command printed by [release.py](../../../../dot/dot_tasks/release.py).

- **Never move tags or force-push**: If CD fails after a tag push, no release is published. Fix forward on `main` and cut the next version.
- **Prepared bump failed gates**: Drop only generated release edits with `git restore --staged --worktree -- dot/pyproject.toml dot/uv.lock`, fix the cause, and rerun.
- **Local tag collision**: Confirm the tag never reached remote before running `git tag -d <tag>`.
- **Push or deploy failed**: Reconcile remote state without losing the release commit before retrying push or `mise run deploy`.
