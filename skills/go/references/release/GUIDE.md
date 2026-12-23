---
name: release
description: "Release Go binaries and modules with GoReleaser v2 (CGO_ENABLED=0, checksums, actions/attest), ko images, and SemVer tags."
---

# Go Releases (GoReleaser v2 & Modules)

Build, archive, checksum, sign, and publish static Go binaries from [goreleaser.yaml](templates/goreleaser.yaml) when a `v*` tag lands, and publish libraries via SemVer Git tags.

[git-delivery](../../../git-delivery/SKILL.md) owns versioning and tags, [containerize](../../../infra/references/containerize/GUIDE.md) owns ko and Docker images, and [cosign](../../../infra/references/cosign.md) owns optional signatures beyond `actions/attest`.

## Workflow

### 1. Configure minimal `.goreleaser.yaml`

- Copy [goreleaser.yaml](templates/goreleaser.yaml), which pins `CGO_ENABLED=0`, `-trimpath`, reproducible metadata, platform archives, and `main.version` ldflags.
- For multi-binary modules or a shared version package, inject via `{{ .ModulePath }}/internal/buildinfo.Version={{ .Version }}` (`gomod.dir` sets `.ModulePath`).
- Keep GoReleaser's default `git` changelog so direct commits appear alongside merged PRs, and note `goreleaser check` expects an `origin` remote unless `release.disable: true`.

### 2. Validate and dry-run locally

```bash
goreleaser check
goreleaser release --snapshot --clean
# current host only:
goreleaser build --single-target --snapshot --clean -o dist/<slug>
```

### 3. Automate tag releases in CI

- Copy [cd-goreleaser.yml](../../../github/references/ci-cd/templates/cd-goreleaser.yml) to `.github/workflows/cd.yml` to gate every `v*` tag on `ci.yml` before uploading draft archives and `checksums.txt`.
- It attests `dist/checksums.txt` via `actions/attest`, publishes with `gh release edit --draft=false --verify-tag`, and warms `proxy.golang.org`.
- Keep `fetch-depth: 0`, `cache: false`, and the minimal `contents`, `id-token`, `attestations`, and `artifact-metadata` write permissions.

### 4. Package managers, `ko` images, and libraries

- **Homebrew and Scoop**: Configure `homebrew_casks:` and `scoops:` with `skip_upload: true` and no inline token so GoReleaser renders manifests locally for [cd-packages](../../../github/references/ci-cd/references/cd-packages.md#go-library-and-goreleaser-pipelines) to publish.
- **Container images**: Add `kos:` (`repositories`, `platforms`) for multi-arch distroless server images without a Dockerfile.
- **Libraries**: Skip GoReleaser, tag `vX.Y.Z` (or `v2.0.0` with `/v2` suffix), and copy [cd-go-lib.yml](../../../github/references/ci-cd/templates/cd-go-lib.yml) to warm `proxy.golang.org` and `pkg.go.dev`.

### 5. Optional Linux packages (`nfpms`)

- Omit `nfpms:` from user-space-only CLIs such as `fmind/dot`.
- GoReleaser embeds nFPM in pure Go, and `checksums.txt` plus `actions/attest` cover its outputs automatically.
- When `EnableShellCompletion: true` is set in `urfave/cli/v3`, probe `<cli> completion --help` and bundle generated scripts (`vendor-completions` for `deb`, `site-functions` for `rpm`/`apk`/`archlinux`).

```yaml
nfpms:
  - package_name: <slug>
    file_name_template: "{{ .ProjectName }}_{{ .Version }}_{{ .Os }}_{{ .Arch }}"
    formats: [apk, archlinux, deb, rpm]
    maintainer: "<name> <<email>>"
    homepage: "https://github.com/<owner>/<slug>"
    description: "<description>"
    license: MIT
    mtime: "{{ .CommitDate }}"
```

## Gotchas

- **Use v2 keys**: Configure `archives.formats`, `homebrew_casks`, and `kos.repositories` instead of v1 keys.
- **Dirty tree and missing tag**: `goreleaser release` requires a clean tree and tag, so always use `--snapshot` locally.
- **Avoid CGO in cross-builds**: Keep pure-Go drivers such as `modernc.org/sqlite` because CGO requires per-OS C toolchains.

## Documentation

- [GoReleaser](https://goreleaser.com/)
- [GoReleaser GitHub Actions](https://goreleaser.com/ci/actions/)
- [Publishing Go modules](https://go.dev/doc/modules/publishing)
- [foundation](../foundation/GUIDE.md)
- [github/ci-cd](../../../github/references/ci-cd/GUIDE.md)
- [infra/containerize](../../../infra/references/containerize/GUIDE.md)
