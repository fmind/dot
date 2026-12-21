# Python PyPI, OCI & Pages CD

Reference for focused `v*`-tag release templates ([cd-pypi.yml](../templates/cd-pypi.yml), [cd-container.yml](../templates/cd-container.yml) + [image-platforms.py](../templates/image-platforms.py), and [cd-pages.yml](../templates/cd-pages.yml)), each gating publication on `ci.yml` via `workflow_call`.

## Setup

- **Copy only the matching target**: copy [cd-pypi.yml](../templates/cd-pypi.yml), [cd-container.yml](../templates/cd-container.yml) (plus stdlib-only [image-platforms.py](../templates/image-platforms.py) to `.github/scripts/image-platforms.py`), or [cd-pages.yml](../templates/cd-pages.yml) to `.github/workflows/cd.yml`. Compose jobs from two templates only when a repo genuinely publishes multiple targets on the same `v*` tag.
- **PyPI Trusted Publisher**: create the `pypi` environment and register the Trusted Publisher matching owner, repo, workflow filename (`cd.yml`), and `pypi` environment verbatim.
- **Container prerequisites**: include Sigstore disclosure ([cosign](../../../../infra/references/docker/references/cosign.md)), [containerize](../../../../infra/references/containerize/GUIDE.md) `Dockerfile`, `trivy.yaml`, and pinned `trivy` + `cosign` in `mise.toml`.

## PyPI Pipeline

- **Separate CI, build, attest, and publish**: gate tags by calling `uses: $/.github/workflows/ci.yml` (which sets `UV_NO_EDITABLE: "1"` so both `uv sync` and `uv run` test the built wheel), build `dist/` in an isolated `build` job (`cache: false`, no dev dependencies or OIDC), verify tag == `v$(uv version --short)`, upload `dist/*`, attest provenance in `attest`, and publish in `publish` (`environment: pypi` + `id-token: write`).
- **Preserve PEP 740 attestations**: `pypa/gh-action-pypi-publish` signs PEP 740 `publish/v1`. Never pre-create `*.publish.attestation` or split uploads.
- **Multi-platform releases**: expand `build` into a matrix without duplicating `ci`.
- **Publish GitHub Releases** (opt-in beyond `cd-pypi.yml`):
  - Run a single `gh release create "$GITHUB_REF_NAME" dist/*.whl dist/*.tar.gz --verify-tag --title "$GITHUB_REF_NAME" --generate-notes --notes "..."` step; with attached assets, `gh` already creates a draft, uploads every file, and publishes atomically (safe with GitHub Immutable Releases).
  - If a mid-upload crash ever leaves an orphan draft, delete it manually (`gh release delete "$GITHUB_REF_NAME" --yes`) before rerunning the failed job.

## OCI Container Pipeline

- **Verify candidate images before promotion**: push `:candidate-<sha>`, resolve `PLATFORMS` digests via `python3 -I .github/scripts/image-platforms.py`, run the [cosign release sequence](../../../../infra/references/docker/references/cosign.md#release-sequence) per child (signing the index once), then promote via [Buildx imagetools](https://docs.docker.com/reference/cli/docker/buildx/imagetools/create/) (updating `:latest` only when `$GITHUB_REF_NAME` is the highest SemVer `vX.Y.Z` tag). Trivy defaults to AMD64.
- **Lowercase only the GHCR repo path**: cosign OIDC certificates preserve workflow filename casing.
- **Disable CI caches on deploy**: pass `cache: false` to `jdx/mise-action` (or `setup-mise`) and `cache-binary: false` on Buildx in release/deploy jobs to prevent cache poisoning.

## GitHub Pages Pipeline

- **Release-synced docs in CD, standalone sites on `main`**:
  - Versioned repos with `cd.yml` publish GitHub Pages from `cd.yml` on `v*` tags after package or image publication succeeds so live docs always match the latest release and CI stays read-only.
  - Standalone doc sites and courses without `v*` releases keep [docs.yml](../../../../docs/references/site/templates/docs.yml) on `main`.
- **Restrict `github-pages` to `v*` tags**: set the `github-pages` environment deployment policy to `v*` (`type: tag`) and delete `main` (`type: branch`) to match `pypi`, so non-release `main` runs cannot mint Pages OIDC tokens.
- **Serialize deploys and block downgrades**:
  - Build and upload `site` in an isolated `build` job (`needs: ci`, `cache: false`) and set job-level `concurrency: { group: github-pages, cancel-in-progress: false }` on `publish-pages`.
  - **Gate `actions/deploy-pages` on `$GITHUB_REF_NAME`**: Ensure it matches the highest SemVer `vX.Y.Z` tag so older tag reruns cannot downgrade live docs.

## Go Library & GoReleaser Pipelines

- For pure Go libraries without binary artifacts, copy [cd-go-lib.yml](../templates/cd-go-lib.yml) to `.github/workflows/cd.yml` so `ci.yml` gates every `v[0-9]*.[0-9]*.[0-9]*` tag before `gh release create "$TAG" --verify-tag --title "$TAG" --notes-from-tag` publishes release notes directly from the signed annotated tag message and `go list -m` warms `https://proxy.golang.org` for immediate `pkg.go.dev` indexing.
- Copy [cd-goreleaser.yml](../templates/cd-goreleaser.yml) to `.github/workflows/cd.yml` so `ci.yml` gates every `v*` tag before `goreleaser release --clean` publishes archives and `checksums.txt`, followed by `actions/attest` (`subject-checksums: dist/checksums.txt`, `fetch-depth: 0`, `cache: false`, `GOTOOLCHAIN: local`, `permissions: { contents: write, id-token: write, attestations: write, artifact-metadata: write }`).
- See [go/release](../../../../go/references/release/GUIDE.md) for `.goreleaser.yaml` v2 (`-trimpath`, `mod_timestamp`, `binary`), `cosign` blob signing, and `ko` images.
