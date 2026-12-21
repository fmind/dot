# Prepare and Publish a Release

Prefer the repository's native release task when defined. Use this fallback only after confirming a single publication owner (CLI vs CI workflow).

## Workflow

1. **Verify preconditions**:
   - `main` matches `origin/main`. Keep unrelated edits unstaged and gate via the [dirty-tree rule](../../../../mise/SKILL.md#gotchas).
   - List required CI workflows and matrix jobs (the final release commit itself must pass hosted CI).
   - Confirm the target tag exists neither locally nor on `origin`.
   - Confirm whether tag push, branch push, or `workflow_dispatch` owns GitHub Release creation.
2. **Compute the next tag** from commits since the last `v*` tag (`feat` -> minor, `fix`/others -> patch, `!`/`BREAKING CHANGE` -> major; start untagged repos at `v0.1.0`, always keep the `v` prefix):

   ```bash
   prev_tag=$(git describe --tags --abbrev=0 --match 'v*' 2>/dev/null || true)
   git log --no-merges --oneline "${prev_tag:+${prev_tag}..}HEAD"
   tag="vX.Y.Z"
   ```

3. **Bump static manifests**: run `uv version "${tag#v}" --no-sync` for static Python versions (`pyproject.toml` + `uv.lock`) and check OpenTofu version constants. For Go, GoReleaser stamps `main.version` via `-ldflags`, and libraries read versions from VCS tags via `debug.ReadBuildInfo()` (use a `/vN` module path suffix for `v2+`). Skip this step for VCS-versioned (`hatch-vcs`) packages.
4. **Prepare release notes**: Use GitHub Releases as the single source of truth (no duplicate `CHANGELOG.md`): use GoReleaser (`changelog.use: git`) when uploading binaries or archives, `gh release create --verify-tag --title "$TAG" --notes-from-tag` on source-only or direct-to-`main` repos (placing the human-facing summary in the signed annotated tag message via `git tag "$tag" -m "..."`), `--generate-notes` on PR-driven repos, or curated human-facing notes on CLI releases.
5. **Gate the release tree**: run `mise run format` and `mise run all` ([dirty-tree rule](../../../../mise/SKILL.md#gotchas) if needed) and include formatter updates.
6. **Commit**:

   ```bash
   git add pyproject.toml uv.lock   # only bumped manifests or version constants, if any
   git commit -m "chore(release): $tag"
   ```

7. **Push `main`, wait for CI, then tag (CD-owned releases)**:

   ```bash
   release_sha=$(git rev-parse HEAD)
   git push origin main
   gh run list --commit "$release_sha" --limit 100 --json databaseId,workflowName,headSha,status,conclusion,url
   # Watch every required workflow on release_sha to green (gh run watch <id> --exit-status), then:
   # Put human-facing release notes in the signed annotated tag message for `--notes-from-tag` (or pass `-a` to open `$EDITOR`):
   git tag "$tag" -m "$tag" -m "<release summary>" "$release_sha"
   git push origin "refs/tags/$tag"
   ```

   For CLI-owned releases without a tag-triggered `cd.yml`, you may push atomically (`git push --atomic origin main "refs/tags/$tag"`) and wait for every workflow/matrix job on `release_sha` to complete green before publishing ([verify.md](verify.md)).

8. **Publish via the single owner**:
   - If CI owns releases, wait for it and run [verify.md](verify.md).
   - For CLI-owned releases via [github](../../../../github/SKILL.md), stage a draft first because immutable releases freeze tags and assets upon publication.
   - Curate human-facing notes per [humanize](../../../../humanize/SKILL.md) (highlights + upgrade impact over raw commit noise) and gate with `vale` + `betterleaks stdin --redact`:

   ```bash
   umask 077
   release_tmp=$(mktemp -d)
   # Write curated human-facing notes into $release_tmp/release-notes.md per humanize (outcome highlights + upgrade notes), then gate:
   if command -v vale >/dev/null 2>&1; then
     if [ -f .vale.ini ]; then vale --no-global --output=JSON "$release_tmp/release-notes.md"
     elif [ -f ~/.config/vale/.vale.ini ]; then vale --no-global --config ~/.config/vale/.vale.ini --output=JSON "$release_tmp/release-notes.md"; fi
   fi
   betterleaks stdin --redact < "$release_tmp/release-notes.md" >/dev/null
   gh release create "$tag" --verify-tag --draft --title "$tag" --notes-file "$release_tmp/release-notes.md"
   ```

   Upload any release assets to the draft, download and verify their names and SHA-256 checksums via `gh release view "$tag" --json assets`, then publish:

   ```bash
   gh release upload "$tag" <asset>...
   gh release edit "$tag" --draft=false --verify-tag
   ```

9. **Verify and clean up**: run [verify.md](verify.md) and remove `$release_tmp`.
