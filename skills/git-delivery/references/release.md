---
name: release
description: "Prepare, publish when requested, or verify versioned releases."
---

# Release

Prepare, publish on explicit request, or verify versioned releases using Conventional Commits, signed annotated tags, and GitHub release attestations.

Prefer the repository's native release task when defined, and confirm one release owner (CLI vs CI workflow).

## Workflow

### 1. Verify preconditions and compute tag

- Confirm `main` matches `origin/main`, target tag exists neither locally nor on `origin`, and unrelated edits stay unstaged per [mise](../../mise/SKILL.md#gotchas).
- Keep sole-user and pre-1.0 projects on `v0.*`: start untagged repos at `v0.1.0`, bump minor (`v0.(Y+1).0`) on `feat` or breaking changes (`!`/`BREAKING CHANGE`), bump patch (`v0.Y.(Z+1)`) on fixes, and require explicit owner approval before cutting `v1.0.0`.
- For multi-user `v1+` repos, derive SemVer from commits since the last `v*` tag (`feat` minor, `fix`/others patch, `!`/`BREAKING CHANGE` major).

```bash
prev_tag=$(git describe --tags --abbrev=0 --match 'v*' 2>/dev/null || true)
git log --no-merges --oneline "${prev_tag:+${prev_tag}..}HEAD"
tag="vX.Y.Z"
```

### 2. Bump static manifests and gate candidate

- Go: GoReleaser stamps `main.version` via `-ldflags`, while libraries read VCS tags via `debug.ReadBuildInfo()` (use `/vN` module suffixes for `v2+`).
- Python static versions: run `uv version "${tag#v}" --no-sync` (skip for dynamic VCS versions).
- Use GitHub Releases as the sole notes source (no `CHANGELOG.md`): GoReleaser `changelog.use: git`, `gh release create --notes-from-tag`, or `--generate-notes`.
- Run `mise run format && mise run all` (in an isolated snapshot if dirty) and commit only bumped manifests (`chore(release): $tag`).

### 3. Push, watch CI, and sign tag

- Push `main`, confirm every required CI workflow passes on `release_sha`, then sign and push the annotated tag (`-a` bypasses `tag.forceSignAnnotated`).

```bash
release_sha=$(git rev-parse HEAD)
git push origin main
gh run list --commit "$release_sha" --limit 100 --json databaseId,workflowName,headSha,status,conclusion,url
git tag -s "$tag" -m "$tag" -m "<release summary>" "$release_sha"
git verify-tag "$tag"
git push origin "refs/tags/$tag"
```

### 4. Publish via single owner

- Never run manual `gh release create` against a tag-triggered CD workflow, waiting for CD to finish before verifying below.
- For CLI-owned releases without CD, stage a draft first (immutable releases freeze tags and assets).
- Scan notes with `betterleaks stdin --redact=100 --no-banner`, upload assets, then publish with `gh release edit "$tag" --draft=false --verify-tag`.

### 5. Verify published release (read-only)

- Run [verify_release.py](../scripts/verify_release.py) to check the peeled remote tag, non-draft release metadata, immutability, `checksums.txt`, SLSA attestations, dispatched Homebrew/Scoop tap manifests (auto-discovered from `.github/workflows/cd.yml` or passed via `--tap`), and `proxy.golang.org` in one read-only pass.
- Pass `--wait 120` right after `cd.yml` finishes when downstream tap `update.yml` workflows are still running, and pass `--json` for structured output.
- Smoke-test the shipped artifact (`./<slug> --version`, `go install "$(go list -m)/cmd/<slug>@$tag"`, or `uvx --from "$slug==${tag#v}" "$slug" --version`) and report the highest verified rung on the [proof ladder](../../engineering/references/craft.md#proof-ladder).

```bash
uv run --quiet --no-project --script ~/.agents/skills/git-delivery/scripts/verify_release.py \
  "$tag" --commit "$release_sha" --wait 120
```

- When running checks manually without the script, verify the peeled tag (`git ls-remote --exit-code --tags origin "refs/tags/$tag" "refs/tags/$tag^{}"`), release immutability (`gh release verify "$tag" -R "$repo"`), checksums, SLSA attestations (`gh attestation verify`), and downstream tap manifest versions via `gh api`.

## Gotchas

- **Published tags are immutable**: Never delete or re-point a published tag or overwrite assets to mask a failed check. Go module tags stay cached on `proxy.golang.org` and `sum.golang.org`, so keep rapid iterations on `v0.*` until APIs stabilize.
- **Keep `v` prefix**: Always retain `v` on SemVer tags and bump non-VCS version constants alongside the release commit.
- **Read-only audits**: Verification grants zero authority to retag or re-upload.
