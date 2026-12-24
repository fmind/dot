# Verify a Published Release

Read-only post-publication audit via [github](../../../../github/SKILL.md) that never edits releases, moves tags, or re-uploads assets.

For a single-command read-only check of peeled tag, exact-commit workflows, release metadata, and optional asset checks, run the command below.

Releases with assets require `checksums.txt` covering every non-checksum asset unless `--skip-assets` is passed.

`dot tool github verify-release <OWNER/REPO> <TAG> [--sha <SHA>] [--skip-assets] --json`.

## Workflow

### 1. Pin expected identity

- Derive identity from the approved candidate, not current `main`.

```bash
repo=$(gh repo view --json nameWithOwner --jq .nameWithOwner)
tag=vX.Y.Z
release_sha=$(git rev-parse HEAD)
```

### 2. Check the peeled remote tag

- `refs/tags/$tag^{}` must match `release_sha`, while the unpeeled line is the tag object.

```bash
git ls-remote --exit-code --tags origin "refs/tags/$tag" "refs/tags/$tag^{}"
```

### 3. Inspect release metadata

- `targetCommitish` may say `main` and never substitutes for the peeled tag check.

```bash
gh release view "$tag" -R "$repo" --json tagName,name,isDraft,isPrerelease,isImmutable,publishedAt,targetCommitish,assets,url
```

### 4. Confirm exact-commit workflows

- Confirm every required workflow completed green on `release_sha`.

```bash
gh run list -R "$repo" --commit "$release_sha" --limit 100 --json workflowName,attempt,headSha,status,conclusion,event,url
```

### 5. Verify assets, checksums, and build provenance

- Verify in a fresh temp directory, failing closed on missing immutable release or asset (skip asset steps for asset-less Go library releases).

```bash
umask 077
release_dir=$(mktemp -d)
trap 'rm -rf -- "$release_dir"' EXIT
gh release download "$tag" -R "$repo" --dir "$release_dir"
gh release verify "$tag" -R "$repo"
gh release verify-asset "$tag" "$release_dir/checksums.txt" -R "$repo"   # binary releases
(cd "$release_dir" && shasum -a 256 -c checksums.txt)   # Linux: sha256sum -c checksums.txt
asset=project_X.Y.Z_linux_amd64.tar.gz   # Python: verify each .whl and .tar.gz in $release_dir
gh release verify-asset "$tag" "$release_dir/$asset" -R "$repo"
gh attestation verify "$release_dir/$asset" --repo "$repo" --signer-workflow "$repo/.github/workflows/cd.yml" --source-ref "refs/tags/$tag" --source-digest "$release_sha"
```

### 6. Smoke-test the shipped artifact

- Run the matching ecosystem smoke test and confirm its reported version, using [containerize](../../../../infra/references/containerize/GUIDE.md) for `@sha256:` OCI, Cosign, and SBOM checks.

```bash
# Python CLI:
uvx --from "$slug==${tag#v}" "$slug" --version
# Python library:
uv run --isolated --no-project --with "$slug==${tag#v}" python -c "import <pkg>"
# Go binary (after extracting archive):
./<slug> --version
# Go module:
go list -m "<module>@$tag"
```

### 7. Report receipt

- Report the highest proven rung on the [proof ladder](../../../../full-review/SKILL.md#proof-ladder), `release_sha`, tag object, and peeled SHA.
- Include workflow URLs, release URL and state, asset checksum and attestation results, and verified artifact version.
