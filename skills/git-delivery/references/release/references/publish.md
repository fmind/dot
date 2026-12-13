# Prepare and Publish a Release

Prefer the repository's native release task when defined. Use this fallback only after confirming a single publication owner (CLI vs CI workflow).

## Workflow

1. **Verify preconditions**:
   - `main` matches `origin/main`. Keep unrelated edits unstaged and gate via the [dirty-tree rule](../../../../mise/SKILL.md#gotchas).
   - List required CI workflows and matrix jobs (the final release commit itself must pass hosted CI).
   - Confirm the target tag exists neither locally nor on `origin`.
   - Confirm whether tag push, branch push, or `workflow_dispatch` owns GitHub Release creation.
1. **Compute the next tag** (`feat` → minor, `fix`/others → patch, `!`/`BREAKING CHANGE` → major). Keep the `v` prefix, start untagged repos at `v0.1.0`, and override `git-cliff` only for deliberate milestones:

   ```bash
   # Pass --config pyproject.toml (or cliff.toml) if [tool.git-cliff] is used; global ~/.config/git-cliff shadows pyproject.toml.
   cliff_cfg=$([ -f cliff.toml ] && printf cliff.toml || printf pyproject.toml)
   tag=$(git-cliff --config "$cliff_cfg" --bumped-version)
   ```

1. **Bump static manifests**: run `uv version "${tag#v}" --no-sync` for static Python versions (`pyproject.toml` + `uv.lock`) and check OpenTofu version constants. Skip this step for VCS-versioned (`hatch-vcs`) packages.
1. **Update `CHANGELOG.md`**: copy [cliff.toml](../../../templates/cliff.toml) if the repo has no local config. The `--prepend` flag populates a header stub and preserves prior edits, while `-o CHANGELOG.md` initializes a missing file:

   ```bash
   git-cliff --config "$cliff_cfg" --unreleased --tag "$tag" --prepend CHANGELOG.md
   ```

1. **Gate the release tree**: run `mise run format` and `mise run all` ([dirty-tree rule](../../../../mise/SKILL.md#gotchas) if needed) and include formatter updates.
1. **Commit**:

   ```bash
   git add CHANGELOG.md   # plus bumped manifests (pyproject.toml, uv.lock), if any
   git commit -m "chore(release): $tag"
   ```

1. **Tag and push atomically**:

   ```bash
   release_sha=$(git rev-parse HEAD)
   git tag "$tag" -m "$tag" "$release_sha"   # -m without -a keeps tag.forceSignAnnotated signing
   git push --atomic origin main "refs/tags/$tag"
   ```

1. **Wait for exact-commit CI**: for CLI-owned releases, watch active runs (`gh run watch <id> --exit-status`) and require every workflow/matrix job on `release_sha` to complete green before publishing ([verify.md](verify.md)):

   ```bash
   gh run list --commit "$release_sha" --limit 100 --json databaseId,workflowName,headSha,status,conclusion,url
   ```

1. **Publish via the single owner**:
   - If CI owns releases, wait for it and run [verify.md](verify.md).
   - For CLI-owned releases via [github](../../../../github/SKILL.md), stage a draft first because immutable releases freeze tags and assets upon publication.
   - Curate human-facing notes per [humanize](../../../../humanize/SKILL.md) (highlights + upgrade impact over raw commit noise) and gate with `vale` + `betterleaks stdin --redact`:

   ```bash
   umask 077
   release_tmp=$(mktemp -d)
   git-cliff --config "$cliff_cfg" --latest --strip all > "$release_tmp/release-notes.md"
   # Curate $release_tmp/release-notes.md per humanize (outcome highlights + upgrade notes), then gate:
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

1. **Verify and clean up**: run [verify.md](verify.md) and remove `$release_tmp`.
