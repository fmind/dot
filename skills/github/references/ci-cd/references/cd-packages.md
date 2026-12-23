# Continuous Delivery for Packages (PyPI, Go Lib & GoReleaser)

Reference for focused `v*`-tag package release templates [cd-pypi.yml](../templates/cd-pypi.yml), [cd-go-lib.yml](../templates/cd-go-lib.yml), and [cd-goreleaser.yml](../templates/cd-goreleaser.yml), each gating publication on `ci.yml` via `workflow_call`.

For container images and GitHub Pages, see [cd-deploy](cd-deploy.md).

## Setup

### Copy the matching template

- Copy [cd-pypi.yml](../templates/cd-pypi.yml), [cd-go-lib.yml](../templates/cd-go-lib.yml), or [cd-goreleaser.yml](../templates/cd-goreleaser.yml) to `.github/workflows/cd.yml`.
- Compose jobs from multiple templates only when one repo publishes several targets on the same `v*` tag.
- For PyPI Trusted Publishing, create the `pypi` environment matching owner, repo, workflow filename (`cd.yml`), and environment name verbatim, and replace `<slug>` in `environment.url`.

## PyPI Pipeline

### Build, attest, and publish

- **Gate tags on CI**: Call `uses: $/.github/workflows/ci.yml` (sets `UV_NO_EDITABLE: "1"` so tests run against the built wheel).
- **Isolate build artifacts**: Build `dist/` in a separate `build` job with `cache: false`, no dev deps, and no OIDC, then verify tag equals `v$(uv version --short)`.
- **Preserve PEP 740 attestations**: `pypa/gh-action-pypi-publish` signs PEP 740 `publish/v1`, so never pre-create `*.publish.attestation` or split uploads.
- **Built-in GitHub Release job**: [cd-pypi.yml](../templates/cd-pypi.yml) includes a `release` job running `gh release create "$GITHUB_REF_NAME" dist/*.whl dist/*.tar.gz --verify-tag --title "$GITHUB_REF_NAME" --generate-notes` atomically (safe with Immutable Releases).
- **Multi-platform releases**: Expand `build` into a matrix without duplicating `ci`.

```bash
# recovery only if a mid-upload crash leaves an orphan draft release:
gh release delete "$GITHUB_REF_NAME" --yes
```

## Go Library and GoReleaser Pipelines

### Pure Go libraries

- Copy [cd-go-lib.yml](../templates/cd-go-lib.yml) to `.github/workflows/cd.yml` so `ci.yml` gates every `v[0-9]*.[0-9]*.[0-9]*` tag.
- The workflow creates the GitHub Release via `--verify-tag --notes-from-tag` and runs `go list -m` to warm `https://proxy.golang.org` for immediate `pkg.go.dev` indexing.

### Binary releases with GoReleaser

- Copy [cd-goreleaser.yml](../templates/cd-goreleaser.yml) to `.github/workflows/cd.yml` so `ci.yml` gates every `v*` tag before `goreleaser release --clean --draft`.
- The workflow attests `dist/checksums.txt` via `actions/attest`, publishes with `gh release edit "$TAG" --draft=false --verify-tag`, and warms `https://proxy.golang.org` via `go list -m` (`fetch-depth: 0`, `cache: false`, `GOTOOLCHAIN: local`).
- For public Go CLIs publishing to `fmind/homebrew-tap` and `fmind/scoop-bucket`, keep `skip_upload: true` in `.goreleaser.yaml` so GoReleaser only receives `GITHUB_TOKEN` and renders `dist/homebrew/Casks/<name>.rb` and `dist/scoop/bucket/<name>.json` locally.
- Add `environment: release` (restricted to `v*` tags) and upload those generated manifests via the GitHub Contents API in separate post-publish steps after `gh release edit --draft=false --verify-tag`, skipping prereleases via `!contains(github.ref_name, '-')`, checking `git hash-object` for idempotent reruns, and scoping `HOMEBREW_TAP_TOKEN` and `SCOOP_BUCKET_TOKEN` to their own steps.
- See [go/release](../../../../go/references/release/GUIDE.md) for `.goreleaser.yaml` v2 settings, `replace_existing_draft`, optional `cosign` signing, and `ko` images.

## Documentation

- [cd-pypi.yml](../templates/cd-pypi.yml)
- [cd-go-lib.yml](../templates/cd-go-lib.yml)
- [cd-goreleaser.yml](../templates/cd-goreleaser.yml)
- [cd-deploy](cd-deploy.md)
- [go/release](../../../../go/references/release/GUIDE.md)
