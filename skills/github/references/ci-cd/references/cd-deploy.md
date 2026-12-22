# Continuous Delivery for OCI Containers and GitHub Pages

Reference for focused `v*`-tag deployment templates [cd-container.yml](../templates/cd-container.yml), [image-platforms.py](../templates/image-platforms.py), and [cd-pages.yml](../templates/cd-pages.yml), each gating publication on `ci.yml` via `workflow_call`.

For PyPI and Go package releases, see [cd-packages](cd-packages.md).

## Setup

### Copy the matching template

- Copy [cd-container.yml](../templates/cd-container.yml), stdlib-only [image-platforms.py](../templates/image-platforms.py) to `.github/scripts/image-platforms.py`, or [cd-pages.yml](../templates/cd-pages.yml) to `.github/workflows/cd.yml`.
- Container prerequisites include Sigstore disclosure per [cosign](../../../../infra/references/cosign.md), a [containerize](../../../../infra/references/containerize/GUIDE.md) `Dockerfile`, `trivy.yaml`, and pinned `trivy` and `cosign` in `mise.toml`.

## OCI Container Pipeline

### Verify candidates and promote digests

- **Verify before promotion**: Push `:candidate-<sha>`, resolve `PLATFORMS` digests via `python3 -I .github/scripts/image-platforms.py`, and run the [cosign release sequence](../../../../infra/references/cosign.md#release-sequence) per child before signing the index once.
- **Promote safely**: Promote via [Buildx imagetools](https://docs.docker.com/reference/cli/docker/buildx/imagetools/create/), updating `:latest` only when `$GITHUB_REF_NAME` is the highest SemVer `vX.Y.Z` tag.
- **Trivy architecture default**: Trivy defaults to AMD64 when scanning multi-arch indexes.
- **Lowercase only the GHCR repo path**: Cosign OIDC certificates preserve workflow filename casing.
- **Disable CI caches on deploy**: Pass `cache: false` to `jdx/mise-action` (or `setup-mise`) and `cache-binary: false` on Buildx in release jobs to prevent cache poisoning.

## GitHub Pages Pipeline

### Release-synced docs vs standalone sites

- **Versioned repos**: Publish GitHub Pages from `cd.yml` on `v*` tags after package or image publication so live docs match the latest release and CI stays read-only.
- **Standalone sites**: Keep [docs.yml](../../../../docs/references/site/templates/docs.yml) on `main` for doc sites and courses without `v*` releases.

### Environment protection and downgrade guards

- **Restrict `github-pages` to `v*` tags**: Set the environment policy to `v*` (`type: tag`) and delete `main` (`type: branch`) so non-release runs cannot mint Pages OIDC tokens.
- **Serialize deploys**: Build and upload `site` in an isolated `build` job (`needs: ci`, `cache: false`) with job-level `concurrency: { group: github-pages, cancel-in-progress: false }` on `publish-pages`.
- **Block downgrades**: Gate `actions/deploy-pages` on `$GITHUB_REF_NAME` matching the highest SemVer `vX.Y.Z` tag so older tag reruns cannot overwrite live docs.

## Documentation

- [cd-container.yml](../templates/cd-container.yml)
- [cd-pages.yml](../templates/cd-pages.yml)
- [Buildx imagetools](https://docs.docker.com/reference/cli/docker/buildx/imagetools/create/)
- [cd-packages](cd-packages.md)
- [cosign](../../../../infra/references/cosign.md)
- [containerize](../../../../infra/references/containerize/GUIDE.md)
