# Python PyPI, OCI & Pages CD

Reference for [cd.yml](../templates/cd.yml) and [image-platforms.py](../templates/image-platforms.py), triggered by `v*` tags after `validate` passes `mise run all`.

## Setup

- **Copy CD assets**: copy [cd.yml](../templates/cd.yml) to `.github/workflows/cd.yml` and stdlib-only [image-platforms.py](../templates/image-platforms.py) to `.github/scripts/image-platforms.py`.
- **Gate deploy targets**: set repository variables `ENABLE_DEPLOY_PYPI`, `ENABLE_DEPLOY_CONTAINER`, and/or `ENABLE_DEPLOY_PAGES` to `true` only after `validate` passes `mise run all` (building `dist/*.whl` + `dist/*.tar.gz` for PyPI and `site` for Pages).
- **PyPI Trusted Publisher**: create the `pypi` environment and register the Trusted Publisher matching owner, repo, workflow filename (`cd.yml`), and `pypi` environment verbatim.
- **Container prerequisites**: include Sigstore disclosure ([cosign](../../../../infra/references/docker/references/cosign.md)), [containerize](../../../../infra/references/containerize/GUIDE.md) `Dockerfile`, `trivy.yaml`, and pinned `trivy` + `cosign` in `mise.toml`.

## PyPI Pipeline

- **Separate build, attest, and publish**: build `dist/` without OIDC, verify tag == `v$(uv version --short)` and `python-package.sha256`, attest provenance in an isolated job (`actions/attest` after verifying hashes and file count), and grant `id-token: write` solely to `pypa/gh-action-pypi-publish`.
- **Preserve PEP 740 attestations**: `pypa/gh-action-pypi-publish` signs PEP 740 `publish/v1`. Never pre-create `*.publish.attestation` or split uploads.
- **Multi-platform releases**: call `ci.yml` via `workflow_call` from `cd.yml` when wheels require multiple runners.
- **Verify GitHub release assets before publishing**: create the release as `--draft`, download the uploaded files (`gh release download "$RELEASE_TAG" --dir "$RUNNER_TEMP/release-assets"`), run `diff --recursive dist "$RUNNER_TEMP/release-assets"`, and publish with `gh release edit "$RELEASE_TAG" --draft=false --verify-tag` only after byte equality passes.

## OCI Container Pipeline

- **Verify candidate images before promotion**: push `:candidate-<sha>`, resolve `PLATFORMS` digests via `python3 -I .github/scripts/image-platforms.py`, run the [cosign release sequence](../../../../infra/references/docker/references/cosign.md#release-sequence) per child (signing the index once), then promote via [Buildx imagetools](https://docs.docker.com/reference/cli/docker/buildx/imagetools/create/). Trivy defaults to AMD64.
- **Lowercase only the GHCR repo path**: cosign OIDC certificates preserve workflow filename casing.
- **Disable CI caches on deploy**: pass `cache: false` to `jdx/mise-action` (or `setup-mise`) and `cache-binary: false` on Buildx in release/deploy jobs to prevent cache poisoning.

## GitHub Pages Pipeline

- **Release-synced docs in CD, standalone sites on `main`**: versioned repos with `cd.yml` publish GitHub Pages from `cd.yml` on `v*` tags after package or image publication succeeds so live docs always match the latest release and CI stays read-only. Standalone doc sites and courses without `v*` releases keep [docs.yml](../../../../docs/references/site/templates/docs.yml) on `main`.
- **Restrict `github-pages` to `v*` tags**: set the `github-pages` environment deployment policy to `v*` (`type: tag`) and delete `main` (`type: branch`) to match `pypi`, so non-release `main` runs cannot mint Pages OIDC tokens.
- **Serialize deploys and block downgrades**: upload the built site from `validate` (`cache: false`), set job-level `concurrency: { group: github-pages, cancel-in-progress: false }` on `publish-github-pages` (preventing cross-tag races under `cd-${{ github.ref }}`), and gate `actions/deploy-pages` on `$GITHUB_REF_NAME` matching the highest SemVer `vX.Y.Z` tag so older tag reruns cannot downgrade live docs.
