# Python PyPI, OCI & Pages CD

Reference for focused `v*`-tag release templates ([cd-pypi.yml](../templates/cd-pypi.yml), [cd-container.yml](../templates/cd-container.yml) + [image-platforms.py](../templates/image-platforms.py), and [cd-pages.yml](../templates/cd-pages.yml)), each gating publication on `validate` running `mise run all`.

## Setup

- **Copy only the matching target**: copy [cd-pypi.yml](../templates/cd-pypi.yml), [cd-container.yml](../templates/cd-container.yml) (plus stdlib-only [image-platforms.py](../templates/image-platforms.py) to `.github/scripts/image-platforms.py`), or [cd-pages.yml](../templates/cd-pages.yml) to `.github/workflows/cd.yml`. Compose jobs from two templates only when a repo genuinely publishes multiple targets on the same `v*` tag.
- **PyPI Trusted Publisher**: create the `pypi` environment and register the Trusted Publisher matching owner, repo, workflow filename (`cd.yml`), and `pypi` environment verbatim.
- **Container prerequisites**: include Sigstore disclosure ([cosign](../../../../infra/references/docker/references/cosign.md)), [containerize](../../../../infra/references/containerize/GUIDE.md) `Dockerfile`, `trivy.yaml`, and pinned `trivy` + `cosign` in `mise.toml`.

## PyPI Pipeline

- **Separate build, attest, and publish**: build `dist/` in `validate` without OIDC, verify tag == `v$(uv version --short)`, attest provenance in `attest` (`id-token: write` for `actions/attest`), and publish in `publish` (`environment: pypi` + `id-token: write` for `pypa/gh-action-pypi-publish`).
- **Preserve PEP 740 attestations**: `pypa/gh-action-pypi-publish` signs PEP 740 `publish/v1`. Never pre-create `*.publish.attestation` or split uploads.
- **Multi-platform releases**: call `ci.yml` via `workflow_call` from `cd.yml` when wheels require multiple runners.
- **Verify GitHub release assets when also publishing Releases** (opt-in beyond `cd-pypi.yml`):
  - Create the release as `--draft`, download it (`gh release download "$RELEASE_TAG" --dir "$RUNNER_TEMP/release-assets"`), and run `diff --recursive dist "$RUNNER_TEMP/release-assets"`.
  - Publish only after the diff matches via `gh release edit "$RELEASE_TAG" --draft=false --verify-tag`.

## OCI Container Pipeline

- **Verify candidate images before promotion**: push `:candidate-<sha>`, resolve `PLATFORMS` digests via `python3 -I .github/scripts/image-platforms.py`, run the [cosign release sequence](../../../../infra/references/docker/references/cosign.md#release-sequence) per child (signing the index once), then promote via [Buildx imagetools](https://docs.docker.com/reference/cli/docker/buildx/imagetools/create/). Trivy defaults to AMD64.
- **Lowercase only the GHCR repo path**: cosign OIDC certificates preserve workflow filename casing.
- **Disable CI caches on deploy**: pass `cache: false` to `jdx/mise-action` (or `setup-mise`) and `cache-binary: false` on Buildx in release/deploy jobs to prevent cache poisoning.

## GitHub Pages Pipeline

- **Release-synced docs in CD, standalone sites on `main`**:
  - Versioned repos with `cd.yml` publish GitHub Pages from `cd.yml` on `v*` tags after package or image publication succeeds so live docs always match the latest release and CI stays read-only.
  - Standalone doc sites and courses without `v*` releases keep [docs.yml](../../../../docs/references/site/templates/docs.yml) on `main`.
- **Restrict `github-pages` to `v*` tags**: set the `github-pages` environment deployment policy to `v*` (`type: tag`) and delete `main` (`type: branch`) to match `pypi`, so non-release `main` runs cannot mint Pages OIDC tokens.
- **Serialize deploys and block downgrades**:
  - Upload the built site from `validate` (`cache: false`) and set job-level `concurrency: { group: github-pages, cancel-in-progress: false }` on `publish-pages`.
  - Gate `actions/deploy-pages` on `$GITHUB_REF_NAME` matching the highest SemVer `vX.Y.Z` tag so older tag reruns cannot downgrade live docs.
