---
name: release
description: "Release Go binaries and modules with GoReleaser v2 (CGO_ENABLED=0, checksums, cosign), ko images, and SemVer tags."
---

# Go Releases (GoReleaser v2 & Modules)

Build, archive, checksum, sign, and publish static Go binaries from one [.goreleaser.yaml](templates/goreleaser.yaml) when a `v*` tag lands, and publish reusable libraries via SemVer Git tags (`pkg.go.dev` indexes once `proxy.golang.org` fetches the tag).

[git-delivery](../../../git-delivery/SKILL.md) owns versioning and tags, [containerize](../../../infra/references/containerize/GUIDE.md) owns `ko` and Docker images, and [cosign](../../../infra/references/docker/references/cosign.md) owns signatures.

## Workflow

### 1. Configure minimal `.goreleaser.yaml`

- Copy [goreleaser.yaml](templates/goreleaser.yaml), keep `CGO_ENABLED=0`, `binary: <slug>`, `mod_timestamp: "{{ .CommitTimestamp }}"`, and `flags: [-trimpath]` for reproducible builds, stamp `main.version` via `-ldflags`, and set `changelog.use: git` (lists direct commits too, not only merged PRs).
- Note `goreleaser check` requires a Git remote (`origin`) unless `release.disable: true`.

### 2. Validate and dry-run locally

```bash
goreleaser check
goreleaser release --snapshot --clean
# current host only:
goreleaser build --single-target --snapshot --clean -o dist/<slug>
```

### 3. Automate tag releases in CI

- Copy [cd-goreleaser.yml](../../../github/references/ci-cd/templates/cd-goreleaser.yml) to `.github/workflows/cd.yml` so `ci.yml` gates every `v*` tag before GoReleaser publishes archives and `checksums.txt`, and `actions/attest` attests `dist/checksums.txt` (`gh attestation verify`).
- Keep `fetch-depth: 0`, `cache: false`, and `permissions: { contents: write, id-token: write, attestations: write, artifact-metadata: write }` on the release job.

### 4. Optional `ko` images, Homebrew, and libraries

- Add `kos:` (`repositories`, `platforms`) for multi-arch distroless images without a Dockerfile.
- Add `homebrew_casks:` (not deprecated `brews:`) with a dedicated tap write token (never default `GITHUB_TOKEN`).
- For Go libraries and `go tool` modules without binary archives to upload, skip GoReleaser: tag `vX.Y.Z` (or `v2.0.0` with `/v2` module suffix for breaking majors), copy [cd-go-lib.yml](../../../github/references/ci-cd/templates/cd-go-lib.yml) to publish the GitHub Release and warm `https://proxy.golang.org` with `GOPROXY=https://proxy.golang.org go list -m <module>@<tag>` (which verifies `sum.golang.org` and triggers `pkg.go.dev` indexing).

## Gotchas

- **Deprecated v1 keys**: `archives.format` became `formats`, `brews` became `homebrew_casks`, and `kos.repository` became `repositories`.
- **Dirty tree and missing tag**: `goreleaser release` fails without a clean tree and tag; always use `--snapshot` for local dry runs.
- **Avoid CGO in cross-builds**: Keep pure-Go drivers (`modernc.org/sqlite`); CGO requires per-OS C toolchains.

## Documentation

- [GoReleaser](https://goreleaser.com/)
- [GoReleaser GitHub Actions](https://goreleaser.com/ci/actions/)
- [GoReleaser signing](https://goreleaser.com/customization/sign/)
- [Publishing Go modules](https://go.dev/doc/modules/publishing)
- Companion guides: [foundation](../foundation/GUIDE.md), [github/ci-cd](../../../github/references/ci-cd/GUIDE.md), [infra/containerize](../../../infra/references/containerize/GUIDE.md).
