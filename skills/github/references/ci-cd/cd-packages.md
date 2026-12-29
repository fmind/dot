# Continuous Delivery for Packages (PyPI, Go Lib & GoReleaser)

Reference for `v*`-tag templates [cd-pypi.yml](templates/cd-pypi.yml), [cd-go-lib.yml](templates/cd-go-lib.yml), and [cd-goreleaser.yml](templates/cd-goreleaser.yml), each gated on `ci.yml` via `workflow_call`.

For containers and GitHub Pages, see [cd-deploy](cd-deploy.md).

## PyPI Pipeline

- Copy [cd-pypi.yml](templates/cd-pypi.yml) to `.github/workflows/cd.yml` and create the `pypi` environment matching owner, repo, `cd.yml`, and `<slug>` verbatim.
- **Isolated build**: Build `dist/` in a separate job (`cache: false`, no dev deps, no OIDC) and verify tag equals `v$(uv version --short)` after `ci.yml` runs `UV_NO_EDITABLE: "1"`.
- **Preserve PEP 740 attestations**: Let `pypa/gh-action-pypi-publish` sign `publish/v1` directly without pre-creating `*.publish.attestation` or splitting uploads.
- **Draft-upload-publish safety**: The `release` job publishes assets via `gh release create --verify-tag --generate-notes` (delete orphan drafts on mid-upload failure).

```bash
# recovery only after a mid-upload crash:
gh release delete "$GITHUB_REF_NAME" --yes
```

## Go Library and GoReleaser Pipelines

- **Pure Go libraries**: Copy [cd-go-lib.yml](templates/cd-go-lib.yml) to publish the release via `--verify-tag --notes-from-tag` and warm `proxy.golang.org`.
- **GoReleaser binaries**: Copy [cd-goreleaser.yml](templates/cd-goreleaser.yml) to gate `v*` tags on `ci.yml` and run `goreleaser release --clean --draft`.
- **Publish and warm**: Attest `dist/checksums.txt`, publish via `gh release edit --draft=false --verify-tag`, and warm `proxy.golang.org`.
- **Pre-wired tap job**: `release` validates rendered manifests and Windows zips against release archives and uploads `package-manifests` (`retention-days: 7`).
- **Retryable Homebrew upload**: `publish-taps` (`environment: release`) checks the highest SemVer tag with `pipefail` and retries HTTP 409 or 5xx cask uploads (`HOMEBREW_TAP_TOKEN`).
- **Scoop dispatch**: Trigger `update.yml` on `scoop-bucket` (`SCOOP_BUCKET_TOKEN`, `Actions: Read and write` only) with HTTP 5xx retries.
- **Customize taps**: Replace `<owner>`, `<repo>`, `<slug>`, and `<spdx-license>` for public CLIs. Repos without taps remove the manifest validate/upload steps and the `publish-taps` job.
- **GoReleaser config**: See [go/release](../../../go/references/release/GUIDE.md) for `.goreleaser.yaml` v2 settings, `skip_upload: true`, `cosign`, and `ko`.

## Documentation

- [cd-pypi.yml](templates/cd-pypi.yml)
- [cd-go-lib.yml](templates/cd-go-lib.yml)
- [cd-goreleaser.yml](templates/cd-goreleaser.yml)
- [go/release](../../../go/references/release/GUIDE.md)
