---
name: publish
description: "Bump version, push main, wait for CI, push signed tag, verify CD release, and recover failures."
---

# Publish `fmind/dot` Release

Run only on `/dot-release` or an explicit release request after [Qualification](../SKILL.md#qualification) passes cleanly.

## Workflow

### 1. Bump version and verify

- Compute the next `vX.Y.Z` tag from commits since the last tag (`feat` -> minor, `fix`/others -> patch, `!`/`BREAKING CHANGE` -> major).
- Write `X.Y.Z` into `dot/VERSION`, then run the full offline gate and GoReleaser dry-run.

```bash
printf '%s\n' X.Y.Z > dot/VERSION
mise run all
goreleaser release --snapshot --clean
```

### 2. Commit and push `main`

- Verify only `dot/VERSION` changed.
- Commit as `chore(release): vX.Y.Z` and push `origin main` (never force-push).
- Wait for hosted CI (`ci`, `starters`, `macos`) to pass on that exact commit before tagging.

```bash
git add dot/VERSION
git commit -m "chore(release): vX.Y.Z"
git push origin main
release_sha="$(git rev-parse HEAD)"
gh run list --commit "$release_sha" --limit 20 --json databaseId,workflowName,status,conclusion,url
gh run watch <run-id> --exit-status
```

### 3. Tag to publish

- Create a signed annotated tag pointing at `release_sha` and push it without `--force`.
- Watch [cd.yml](../../../../.github/workflows/cd.yml) rerun CI, publish GoReleaser archives (`dot` + `with-secret`), and attest `dist/checksums.txt`.

```bash
git tag -m vX.Y.Z vX.Y.Z "$release_sha"
git push origin refs/tags/vX.Y.Z
gh run list --workflow cd.yml --branch vX.Y.Z
gh run watch <run-id> --exit-status
```

### 4. Verify and deploy

- Confirm the peeled remote tag matches `release_sha`, inspect the GitHub Release, and deploy the installed binaries.

```bash
git ls-remote --exit-code --tags origin "refs/tags/vX.Y.Z" "refs/tags/vX.Y.Z^{}"
gh release view vX.Y.Z
mise run deploy
~/.local/bin/dot --version
~/.local/bin/with-secret --version
```

## Recovery

Inspect `git status --short`, local tags, and remote state first.

- **Never move tags or force-push**: If CD fails after a tag push, no release is published. Fix forward on `main` and cut the next version.
- **Prepared bump failed gates**: Drop only generated release edits with `git restore --staged --worktree -- dot/VERSION`, fix the cause, and rerun.
- **Local tag collision**: Confirm the tag never reached remote before running `git tag -d <tag>`.
- **Deploy failed after push**: Retry `mise run deploy` after verifying the environment.
