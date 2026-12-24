# Continuous Delivery for OCI Containers and GitHub Pages

Reference for `v*`-tag templates [cd-container.yml](../templates/cd-container.yml) and [cd-pages.yml](../templates/cd-pages.yml), each gated on `ci.yml` via `workflow_call`.

For PyPI and Go packages, see [cd-packages](cd-packages.md).

## OCI Container Pipeline

- Copy [cd-container.yml](../templates/cd-container.yml) to `.github/workflows/cd.yml` with a [containerize](../../../../infra/references/containerize/GUIDE.md) `Dockerfile`, `trivy.yaml`, pinned `trivy`/`cosign`, and Sigstore disclosure per [cosign](../../../../infra/references/cosign.md).
- **Verify before promotion**: Push `:candidate-<sha>`, validate `PLATFORMS` digests with `jq`, and scan and emit CycloneDX SBOMs per child.
- **Sign and attest**: Sign/verify the index once, attest/verify SBOMs per child, and attest SLSA provenance before promotion.
- **Promote safely**: Promote via [Buildx imagetools](https://docs.docker.com/reference/cli/docker/buildx/imagetools/create/), updating `:latest` only for the highest SemVer `vX.Y.Z` tag.
- **Trivy and GHCR**: Trivy defaults to AMD64 on indexes, and lowercase only the GHCR repo path since Cosign OIDC certs preserve workflow filename casing.
- **No deploy caches**: Pass `cache: false` to `jdx/mise-action` and `cache-binary: false` on Buildx.

## GitHub Pages Pipeline

- **Versioned repos**: Copy [cd-pages.yml](../templates/cd-pages.yml) to publish Pages on `v*` tags after package or image release (use [docs.yml](../../../../docs/references/site/templates/docs.yml) for standalone sites on `main`).
- **Protect `github-pages`**: Allow only `v*` tags (`type: tag`) and delete `main` (`type: branch`) so non-release runs cannot mint Pages OIDC tokens.
- **Serialize and guard downgrades**: Build in an isolated job (`cache: false`), serialize `publish-pages` with `cancel-in-progress: false`, and gate `actions/deploy-pages` on the highest SemVer `vX.Y.Z` tag.

## Documentation

- [cd-container.yml](../templates/cd-container.yml)
- [cd-pages.yml](../templates/cd-pages.yml)
- [Buildx imagetools](https://docs.docker.com/reference/cli/docker/buildx/imagetools/create/)
- [cosign](../../../../infra/references/cosign.md)
