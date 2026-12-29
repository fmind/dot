---
name: release
description: "Prepare, publish when requested, or verify versioned releases."
---

# Release

Prepare, publish on explicit request, or verify versioned releases using Conventional Commits, signed annotated tags, and GitHub release attestations.

Prefer the repository's native release task when defined, and confirm one release owner (CLI vs CI workflow).

## Workflow

### 1. Verify preconditions and compute tag

- Confirm `main` matches `origin/main`, target tag exists neither locally nor on `origin`, and unrelated edits stay unstaged per the [dirty-tree rule](../../../mise/SKILL.md#gotchas).
- List required CI workflows because the final release commit itself must pass hosted CI.
- Derive SemVer from commits since the last `v*` tag (`feat` minor, `fix`/others patch, `!`/`BREAKING CHANGE` major), starting untagged repos at `v0.1.0`.

```bash
prev_tag=$(git describe --tags --abbrev=0 --match 'v*' 2>/dev/null || true)
git log --no-merges --oneline "${prev_tag:+${prev_tag}..}HEAD"
tag="vX.Y.Z"
```

### 2. Bump static manifests and prepare notes

- Python static versions: run `uv version "${tag#v}" --no-sync` (skip for `hatch-vcs`), and check OpenTofu version constants.
- Go: GoReleaser stamps `main.version` via `-ldflags`, while libraries read VCS tags via `debug.ReadBuildInfo()` (use `/vN` module suffixes for `v2+`).
- Use GitHub Releases as the sole notes source with no duplicate `CHANGELOG.md`:

| Release mode           | Notes configuration                                              |
| ---------------------- | ---------------------------------------------------------------- |
| GoReleaser binaries    | `changelog.use: git` in `.goreleaser.yaml`                       |
| Direct-to-`main` / raw | `gh release create --verify-tag --title "$TAG" --notes-from-tag` |
| PR-driven repositories | `gh release create --generate-notes`                             |
| CLI-owned releases     | Curated notes file gated with `vale` and `betterleaks`           |

### 3. Gate and commit candidate

- Run `mise run format` and `mise run all` (in a snapshot if unrelated edits exist), include formatter updates, and commit only bumped manifests.

```bash
git add pyproject.toml uv.lock   # only bumped manifests or version constants, if any
git commit -m "chore(release): $tag"
```

### 4. Push, watch CI, and sign tag

- On CD-owned releases, push `main`, wait for every required workflow on `release_sha` to turn green, then push the signed annotated tag.
- On CLI-owned releases without tag-triggered `cd.yml`, push atomically with `git push --atomic origin main "refs/tags/$tag"` and await green CI before publishing.

```bash
release_sha=$(git rev-parse HEAD)
git push origin main
gh run list --commit "$release_sha" --limit 100 --json databaseId,workflowName,headSha,status,conclusion,url
# Watch required workflows green (gh run watch <id> --exit-status), then sign (-a bypasses tag.forceSignAnnotated):
git tag -s "$tag" -m "$tag" -m "<release summary>" "$release_sha"
git verify-tag "$tag"
git push origin "refs/tags/$tag"
```

### 5. Publish via single owner

- Never run manual `gh release create` against a tag-triggered release workflow. If CI owns releases, wait for it and run [verify.md](verify.md).
- For CLI-owned releases via [github](../../../github/SKILL.md), stage a draft first (immutable releases freeze tags and assets on publication).
- Curate notes per [humanize](../../../humanize/SKILL.md), gate with `vale` and `betterleaks`, upload assets, check SHA-256 checksums via `gh release view`, then publish.

```bash
umask 077
release_tmp=$(mktemp -d)
trap 'rm -rf -- "$release_tmp"' EXIT
vale --no-global --config ~/.config/vale/.vale.ini --output=JSON "$release_tmp/release-notes.md"
betterleaks stdin --redact=100 --no-banner < "$release_tmp/release-notes.md" >/dev/null
gh release create "$tag" --verify-tag --draft --title "$tag" --notes-file "$release_tmp/release-notes.md"
gh release upload "$tag" <asset>...
gh release edit "$tag" --draft=false --verify-tag
```

### 6. Verify and report evidence

- Run read-only [verify.md](verify.md) and report URL, version, peeled SHA, verified artifacts, and any unproven boundary (local gate vs remote release vs deploy).

## Gotchas

- **Published tags are immutable**: Never move a published tag or overwrite assets to mask a failed check.
- **Keep `v` prefix**: Always retain `v` on SemVer tags and bump non-VCS version constants alongside the release commit.
- **Gate the materialized commit**: Preserve unrelated dirty edits and qualify the release commit rather than an earlier `HEAD`.
- **Read-only audits**: Verification grants zero authority to retag or re-upload.
