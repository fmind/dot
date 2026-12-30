# Continuous Delivery Patterns

Reference for `v*`-tag releases gated on `ci.yml` via `workflow_call`.

## GoReleaser Binaries (Primary)

- Copy [cd-goreleaser.yml](../../templates/workflows/cd-goreleaser.yml) to `.github/workflows/cd.yml` for CI-gated `v*` draft uploads and publication.
- The workflow attests `dist/checksums.txt` via `actions/attest` and warms `proxy.golang.org`.
- **Package taps (opt-in)**: For public Homebrew or Scoop CLIs, add a `publish-taps` job (`environment: release`, non-prerelease tags only).
- **Tap dispatch**: Dispatch `update.yml` with `WORKFLOW_DISPATCH_TOKEN`, verifying downloaded archives and attestations on the receiving tap repo.
- **GoReleaser config**: See [go/release](../../../go/references/release.md) for `.goreleaser.yaml` settings.

## Go Libraries

- Pure Go libraries need no binary release job. Gate on `ci.yml`, then run `gh release create "$TAG" --verify-tag --title "$TAG" --notes-from-tag`.
- Warm the module proxy with `GOPROXY=https://proxy.golang.org go list -m "$(go list -m)@${TAG}"`.

## Cloud Run Services

- Use [gcloud/cloud-run](../../../gcloud/references/cloud-run/GUIDE.md) for Workload Identity Federation builds, Trivy image scans, GitHub attestations, and private candidate probing.

## Opt-In Publishers (Python PyPI / Hosted Docs)

- **PyPI Trusted Publishing**: Build `dist/` in an isolated `cache: false` job and verify the tag matches package version.
- **PyPI publish job**: Publish via `pypa/gh-action-pypi-publish` inside a `pypi` environment (PEP 740 attestations enabled automatically).
- **Standalone Docs Sites**: Use [docs.yml](../../../docs/templates/site/docs.yml) on `main` for Zensical sites.
