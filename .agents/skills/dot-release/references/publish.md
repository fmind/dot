---
name: publish
description: "Compute tag, push main and signed tag, verify CD release, and recover failures."
---

# Publish `fmind/dot` Release

Run only on `/dot-release` or an explicit release request after [Qualification](../SKILL.md#qualification) passes cleanly.

## Workflow

### 1. Compute tag and verify

- Compute the next `vX.Y.Z` tag from commits since the last tag (`feat` -> minor, `fix`/others -> patch, `!`/`BREAKING CHANGE` -> major).
- Run the full offline gate and GoReleaser snapshot dry-run.

```bash
git fetch --tags origin
mise run all
mise run release:snapshot
```

### 2. Push `main` and signed tag

- Push `origin main` (never force-push), create a signed annotated tag on that exact commit, and push the tag without `--force`.
- Watch [cd.yml](../../../../.github/workflows/cd.yml) gate Linux and macOS CI on the tagged commit, upload draft archives (`dot` + `with-secret`), attest `dist/checksums.txt`, and publish the release.

```bash
git push origin main
release_sha="$(git rev-parse HEAD)"
git tag -s -m vX.Y.Z vX.Y.Z "$release_sha"
git push origin refs/tags/vX.Y.Z
gh run list --workflow cd.yml --branch vX.Y.Z
gh run watch <run-id> --exit-status
```

### 3. Verify and deploy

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

- **Never move tags or force-push**: A failed CD run publishes no release, so fix forward on `main` and cut the next version.
- **Local tag collision**: Confirm the tag never reached remote before running `git tag -d <tag>`.
- **Deploy failed after push**: Retry `mise run deploy` after verifying the environment.
