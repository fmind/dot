---
name: release
description: "Release Go binaries and modules with GoReleaser v2 (CGO_ENABLED=0, checksums, actions/attest), ko images, and SemVer tags."
---

# Go Releases (GoReleaser v2 & Modules)

Build, archive, checksum, sign, and publish static Go binaries from [goreleaser.yaml](templates/goreleaser.yaml) when a `v*` tag lands, and publish libraries via SemVer Git tags.

[git-delivery](../../../git-delivery/SKILL.md) owns versioning and tags, [containerize](../../../infra/references/containerize/GUIDE.md) owns ko and Docker images, and [cosign](../../../infra/references/cosign.md) owns optional signatures beyond GitHub `actions/attest`.

## Workflow

### 1. Configure minimal `.goreleaser.yaml`

- Copy [goreleaser.yaml](templates/goreleaser.yaml), which pins `CGO_ENABLED=0`, `-trimpath`, reproducible timestamps/ownership, Linux/macOS `tar.gz` and Windows `zip` archives, lowercase names, and `main.version` ldflags.
- For multi-binary modules or a shared internal version package, inject via `{{ .ModulePath }}/internal/buildinfo.Version={{ .Version }}` instead of hardcoding the module path (`gomod.dir` sets `.ModulePath` when `go.mod` lives in a subdirectory).
- Keep GoReleaser's default `git` changelog rather than switching to `github` so direct commits appear alongside merged PRs.
- Note that `goreleaser check` requires an `origin` Git remote unless `release.disable: true` is set.

### 2. Validate and dry-run locally

```bash
goreleaser check
goreleaser release --snapshot --clean
# current host only:
goreleaser build --single-target --snapshot --clean -o dist/<slug>
```

### 3. Automate tag releases in CI

- Copy [cd-goreleaser.yml](../../../github/references/ci-cd/templates/cd-goreleaser.yml) to `.github/workflows/cd.yml` to gate every `v*` tag on `ci.yml` before uploading draft archives and `checksums.txt`.
- The workflow attests `dist/checksums.txt` via `actions/attest`, publishes atomically with `gh release edit --draft=false --verify-tag` so immutable releases and reruns stay safe, and warms `proxy.golang.org`.
- Keep `fetch-depth: 0`, `cache: false`, and the minimal `contents`, `id-token`, `attestations`, and `artifact-metadata` write permissions from the template.

### 4. Package managers, ko images, and libraries

- For public end-user Go CLIs, configure `homebrew_casks:` (`fmind/homebrew-tap`, avoiding deprecated `brews:` and `hooks.post.install`) and `scoops:` (`fmind/scoop-bucket`) with `skip_upload: true` and no inline token so `goreleaser release --draft` only renders `dist/homebrew/Casks/<name>.rb` and `dist/scoop/bucket/<name>.json` locally.
- Publish those manifests in `cd.yml` only after `actions/attest` and `gh release edit --draft=false --verify-tag` succeed, using separate idempotent GitHub Contents API upload steps with `HOMEBREW_TAP_TOKEN` and `SCOOP_BUCKET_TOKEN` in a `v*`-tag-restricted `release` environment per [cd-packages](../../../github/references/ci-cd/references/cd-packages.md#binary-releases-with-goreleaser).
- Add `kos:` (`repositories`, `platforms`) for multi-arch distroless server images without a Dockerfile.
- Skip GoReleaser for libraries and `go tool` modules, tag `vX.Y.Z` (or `v2.0.0` with `/v2` suffix), and copy [cd-go-lib.yml](../../../github/references/ci-cd/templates/cd-go-lib.yml) to publish the release and warm `proxy.golang.org` and `pkg.go.dev`.

## Gotchas

- **Deprecated v1 keys**: `archives.format` became `formats`, `brews` became `homebrew_casks`, and `kos.repository` became `repositories`.
- **Dirty tree and missing tag**: `goreleaser release` fails without a clean tree and tag, so always use `--snapshot` for local dry runs.
- **Avoid CGO in cross-builds**: Keep pure-Go drivers such as `modernc.org/sqlite` because CGO requires per-OS C toolchains.

## Documentation

- [GoReleaser](https://goreleaser.com/)
- [GoReleaser GitHub Actions](https://goreleaser.com/ci/actions/)
- [GoReleaser signing](https://goreleaser.com/customization/sign/)
- [Publishing Go modules](https://go.dev/doc/modules/publishing)
- [foundation](../foundation/GUIDE.md)
- [github/ci-cd](../../../github/references/ci-cd/GUIDE.md)
- [infra/containerize](../../../infra/references/containerize/GUIDE.md)
