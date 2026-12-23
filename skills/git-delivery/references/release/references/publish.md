# Prepare and Publish a Release

Prefer the repository's native release task when defined.

Use this fallback only after confirming a single publication owner (CLI vs CI workflow).

## Workflow

### 1. Verify preconditions

- Confirm `main` matches `origin/main`, keeping unrelated edits unstaged and gating via the [dirty-tree rule](../../../../mise/SKILL.md#gotchas).
- List required CI workflows and matrix jobs, since the final release commit itself must pass hosted CI.
- Confirm the target tag exists neither locally nor on `origin`.
- Confirm whether tag push, branch push, or `workflow_dispatch` owns GitHub Release creation.

### 2. Compute the next tag

- Derive the next SemVer bump from commits since the last `v*` tag (`feat` minor, `fix`/others patch, `!`/`BREAKING CHANGE` major).
- Start untagged repositories at `v0.1.0` and always keep the `v` prefix.

```bash
prev_tag=$(git describe --tags --abbrev=0 --match 'v*' 2>/dev/null || true)
git log --no-merges --oneline "${prev_tag:+${prev_tag}..}HEAD"
tag="vX.Y.Z"
```

### 3. Bump static manifests

- For static Python versions (`pyproject.toml` and `uv.lock`), run `uv version "${tag#v}" --no-sync` and check OpenTofu version constants.
- For Go, GoReleaser stamps `main.version` via `-ldflags`, while libraries read VCS tags via `debug.ReadBuildInfo()` (use `/vN` module suffixes for `v2+`).
- Skip this step for VCS-versioned (`hatch-vcs`) packages.

### 4. Prepare release notes

Use GitHub Releases as the single source of truth with no duplicate `CHANGELOG.md`:

| Release mode           | Notes configuration                                              |
| ---------------------- | ---------------------------------------------------------------- |
| GoReleaser binaries    | `changelog.use: git` in `.goreleaser.yaml`                       |
| Direct-to-`main` / raw | `gh release create --verify-tag --title "$TAG" --notes-from-tag` |
| PR-driven repositories | `gh release create --generate-notes`                             |
| CLI-owned releases     | Curated notes file gated with `vale` and `betterleaks`           |

### 5. Gate the release tree

- Run `mise run format` and `mise run all`, applying the [dirty-tree rule](../../../../mise/SKILL.md#gotchas) if unrelated edits exist, and include formatter updates.

### 6. Commit

```bash
git add pyproject.toml uv.lock   # only bumped manifests or version constants, if any
git commit -m "chore(release): $tag"
```

### 7. Push `main`, wait for CI, then tag

- On CD-owned releases, push `main`, wait for every required workflow on `release_sha` to turn green, then push the signed annotated tag.
- On CLI-owned releases without a tag-triggered `cd.yml`, you may push atomically with `git push --atomic origin main "refs/tags/$tag"` and wait for green CI before publishing.

```bash
release_sha=$(git rev-parse HEAD)
git push origin main
gh run list --commit "$release_sha" --limit 100 --json databaseId,workflowName,headSha,status,conclusion,url
# Watch every required workflow on release_sha to green (gh run watch <id> --exit-status), then:
# Put release notes in the signed annotated tag message and verify the signature before pushing.
# Explicit -a skips signing and bypasses tag.forceSignAnnotated.
git tag -s "$tag" -m "$tag" -m "<release summary>" "$release_sha"
git verify-tag "$tag"
git push origin "refs/tags/$tag"
```

### 8. Publish via the single owner

- If CI owns releases, wait for it and run [verify.md](verify.md).
- For CLI-owned releases via [github](../../../../github/SKILL.md), stage a draft first because immutable releases freeze tags and assets on publication.
- Curate human-facing notes per [humanize](../../../../humanize/SKILL.md) (highlights and upgrade impact over commit noise) and gate with `vale` and `betterleaks`.

```bash
umask 077
release_tmp=$(mktemp -d)
trap 'rm -rf -- "$release_tmp"' EXIT
# Write curated human-facing notes into $release_tmp/release-notes.md, then gate:
if command -v vale >/dev/null 2>&1; then
  if [ -f .vale.ini ]; then vale --no-global --output=JSON "$release_tmp/release-notes.md"
  elif [ -f ~/.config/vale/.vale.ini ]; then vale --no-global --config ~/.config/vale/.vale.ini --output=JSON "$release_tmp/release-notes.md"; fi
fi
betterleaks stdin --redact=100 --no-banner < "$release_tmp/release-notes.md" >/dev/null
gh release create "$tag" --verify-tag --draft --title "$tag" --notes-file "$release_tmp/release-notes.md"
```

- Upload any assets to the draft, verify names and SHA-256 checksums via `gh release view "$tag" --json assets`, then publish.

```bash
gh release upload "$tag" <asset>...
gh release edit "$tag" --draft=false --verify-tag
```

### 9. Verify

- Run [verify.md](verify.md) (the `EXIT` trap cleans up `$release_tmp`).
