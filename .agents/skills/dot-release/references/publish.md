---
name: publish
description: "Commit, push atomic tags, publish via mise run release, and verify CI/CD."
---

# Publish `fmind/dot` Release

Execute only on `/dot-release` or an explicit release request after [Qualification](../SKILL.md#qualification) passes cleanly.

## Workflow

### 1. Confirm authority

- `/dot-release` or explicit release authority covers commits, pushing `main`, `mise run release`, and forward CI/CD fixes.
- Stop if any gate stays red or needs a user decision.

### 2. Commit and sync `main`

- Group work into logical [Conventional Commits](../../../../skills/git-delivery/SKILL.md#commit-messages) (`git-cliff` groups sections from them), run `mise run all`, then `git fetch` and push `main` (Lefthook `pre-commit` formats staged files and scans leaks and privacy, and `pre-push` runs `mise run check` and `mise run test`).
- Integrate upstream moves without rewriting history only if commits are disjoint, otherwise stop.

### 3. Check release preconditions

- Confirm `dprint`, `git`, `git-cliff`, `mise`, and `uv` are installed, `main` is clean and matches fetched `origin/main`, the next tag does not exist locally, and at least one new Conventional Commit exists.
- Preserve unrelated work if preflight stops.

### 4. Run `mise run release` from source

- `mise run release` invokes `uv run --locked --directory dot python -m dot_tasks.release`, updating `dot/pyproject.toml`, `CHANGELOG.md` (dprint-formatted), and `dot/uv.lock`, gating the bump (`all`, `test:starters`, `check:completions`), committing with visible Lefthook output, tagging, running `git push --atomic`, and running `mise run deploy`.

```bash
mise run release        # interactive
# non-interactive when authorized:
mise run release -- -y
```

### 5. Verify CI/CD and release publication

- Confirm the tag push triggers [cd.yml](../../../../.github/workflows/cd.yml) (`ci` / `Gate release` plus `notes` plus `publish`), watch CI (including macOS) and CD to completion, and inspect the published GitHub release.
- On failure, inspect failed logs, fix forward on `main`, and cut the next release per [recovery](recovery.md).

```bash
gh run list --workflow cd.yml --branch <tag>
gh run watch <id> --exit-status
gh release view <tag>
# on failure:
gh run view <id> --log-failed
```
