# Verify a Published Release

Read-only post-publication audit via [github](../../../../github/SKILL.md) (never edits releases, moves tags, or re-uploads assets).

1. **Pin expected identity** from the approved candidate (not current `main`):

   ```bash
   repo=$(gh repo view --json nameWithOwner --jq .nameWithOwner)
   tag=vX.Y.Z
   release_sha=$(git rev-parse HEAD)
   ```

1. **Check the peeled remote tag** (`refs/tags/$tag^{}` must match `release_sha`, while the unpeeled line is the tag object):

   ```bash
   git ls-remote --exit-code --tags origin "refs/tags/$tag" "refs/tags/$tag^{}"
   ```

1. **Inspect release metadata** (`targetCommitish` may say `main` and never substitutes for the peeled tag check):

   ```bash
   gh release view "$tag" -R "$repo" --json tagName,name,isDraft,isPrerelease,isImmutable,publishedAt,targetCommitish,assets,url
   ```

1. **Confirm exact-commit workflows** all completed green on `release_sha`:

   ```bash
   gh run list -R "$repo" --commit "$release_sha" --limit 100 --json workflowName,attempt,headSha,status,conclusion,event,url
   ```

1. **Verify assets, checksums, and build provenance** in a fresh temp directory (fails closed on missing immutable release or asset):

   ```bash
   release_dir=$(mktemp -d)
   gh release download "$tag" -R "$repo" --dir "$release_dir"
   gh release verify "$tag" -R "$repo"
   gh release verify-asset "$tag" "$release_dir/checksums.txt" -R "$repo"   # binary releases
   (cd "$release_dir" && shasum -a 256 -c checksums.txt)   # Linux: sha256sum -c checksums.txt
   asset=project_vX.Y.Z_linux_amd64.tar.gz   # Python: dist/*.whl and dist/*.tar.gz
   gh release verify-asset "$tag" "$release_dir/$asset" -R "$repo"
   gh attestation verify "$release_dir/$asset" --repo "$repo" --signer-workflow "$repo/.github/workflows/cd.yml" --source-ref "refs/tags/$tag" --source-digest "$release_sha"
   ```
1. **Smoke-test the shipped artifact** and its reported version (Python: `uvx --from "$slug==${tag#v}" "$slug" --version` or `uv run --isolated --no-project --with "$slug==${tag#v}" python -c "import <pkg>"`; Go binary: extract the archive and run `./<slug> --version`; Go module: `go list -m <module>@<tag>`; [containerize](../../../../infra/references/containerize/GUIDE.md) for `@sha256:` OCI, Cosign, and SBOM checks).
1. **Report receipt**: highest proven rung on the [proof ladder](../../../../full-review/SKILL.md#proof-ladder), `release_sha`, tag object + peeled SHA, workflow URLs, release URL/state, asset/checksum/attestation results, and verified artifact version.
