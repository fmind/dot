# Continuous Delivery Templates

Reference for `v*`-tag templates gated on `ci.yml` via `workflow_call`.

## PyPI Pipeline

- Copy [cd-pypi.yml](templates/cd-pypi.yml) to `.github/workflows/cd.yml` and create the `pypi` environment matching owner, repo, `cd.yml`, and `<slug>` verbatim.
- **Isolated build**: Build `dist/` in a separate job (`cache: false`, no dev deps, no OIDC) after `ci.yml` runs `UV_NO_EDITABLE: "1"`.
- **Version match**: Verify the release tag equals `v$(uv version --short)` before publishing.
- **Preserve PEP 740 attestations**: Let `pypa/gh-action-pypi-publish` sign `publish/v1` directly without pre-creating `*.publish.attestation` or splitting uploads.
- **Release publishing**: Publish assets via `gh release create --verify-tag` using `--notes-from-tag` (or `--generate-notes` for PR-driven repos).
- **Orphan draft cleanup**: Delete partial drafts after mid-upload crashes via `gh release delete "$GITHUB_REF_NAME" --yes`.

## Go Library and GoReleaser Pipelines

- **Pure Go libraries**: Copy [cd-go-lib.yml](templates/cd-go-lib.yml) to publish via `--verify-tag --notes-from-tag` and warm `proxy.golang.org`.
- **GoReleaser binaries**: Copy [cd-goreleaser.yml](templates/cd-goreleaser.yml) to gate `v*` tags on `ci.yml` and run `goreleaser release --clean --draft`.
- **Publish and warm**: Attest `dist/checksums.txt`, publish via `gh release edit --draft=false --verify-tag`, and warm `proxy.golang.org`.
- **Pre-wired tap job**: `release` checks tarballs and Windows zips before publishing. `publish-taps` checks the highest SemVer tag with `pipefail`.
- **Symmetric pull-dispatch**: Trigger `update.yml` on `homebrew-tap` and `scoop-bucket` with one shared `WORKFLOW_DISPATCH_TOKEN` (`Actions: Read and write`).
- **Customize taps**: Replace `<owner>` and `<slug>` for public CLIs, or remove archive checks and `publish-taps` when no taps exist.
- **Receiving tap verification**: `update.yml` verifies archives and attestations against `catalog.json` before committing (`homebrew-tap`, `scoop-bucket`).
- **GoReleaser config**: See [go/release](../../../go/references/release/GUIDE.md) for `.goreleaser.yaml` settings, `cosign`, and `ko`.

## OCI Container Pipeline

- Copy [cd-container.yml](templates/cd-container.yml) with a [containerize](../../../infra/references/containerize/GUIDE.md) `Dockerfile`, `trivy.yaml`, pinned `trivy`/`cosign`, and Sigstore disclosure per [cosign](../../../infra/references/cosign.md).
- **Verify before promotion**: Push `:candidate-<sha>`, validate `PLATFORMS` digests with `jq`, and scan and emit CycloneDX SBOMs per child.
- **Sign and attest**: Sign and verify the index once, attest and verify SBOMs per child, and attest SLSA provenance before promotion.
- **Promote safely**: Promote via [Buildx imagetools](https://docs.docker.com/reference/cli/docker/buildx/imagetools/create/), updating `:latest` only for the highest SemVer `vX.Y.Z` tag.
- **Trivy and GHCR**: Trivy defaults to AMD64 on indexes, and lowercase only the GHCR repo path because Cosign OIDC certs preserve workflow filename casing.
- **No deploy caches**: Pass `cache: false` to `jdx/mise-action` and `cache-binary: false` on Buildx.
- **Stale rollout guard**: Confirm `github.sha` matches `main` head before building and before Cloud Run rollout (`check-head` in `fmind/www`).

## MCP Registry OIDC

- **Tag-triggered keyless publish**: Trigger `release.yml` on `v*` tags with `id-token: write`, `cache: false`, and `MISE_LOCKED_VERIFY_PROVENANCE: "1"` (`fmind/www`).
- **Version parity gate**: Verify the release tag matches `server.json` before publishing to the official **MCP Registry** via **GitHub** OIDC.

## GitHub Pages Pipeline

- **Versioned repos**: Copy [cd-pages.yml](templates/cd-pages.yml) to publish on `v*` tags after package or image release (use [docs.yml](../../../docs/references/site/templates/docs.yml) for standalone sites on `main`).
- **Protect `github-pages`**: Allow only `v*` tags (`type: tag`) and delete `main` (`type: branch`) so non-release runs cannot mint Pages OIDC tokens.
- **Serialize and guard downgrades**: Build isolated (`cache: false`) and serialize `publish-pages` with `cancel-in-progress: false`.
- **Highest SemVer only**: Deploy Pages only for the highest SemVer `vX.Y.Z` tag.
