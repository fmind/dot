---
name: release
description: "Release Go binaries and modules with GoReleaser v2 (CGO_ENABLED=0, checksums, actions/attest), ko images, and SemVer tags."
---

# Go Releases (GoReleaser v2 & Modules)

Build, archive, checksum, sign, and publish static Go binaries from [goreleaser.yaml](templates/goreleaser.yaml) on `v*` tags, and publish libraries via SemVer Git tags.

[git-delivery](../../../git-delivery/SKILL.md) owns versioning and tags, [containerize](../../../infra/references/containerize/GUIDE.md) owns `ko` and Docker images, and [cosign](../../../infra/references/cosign.md) owns optional signatures beyond `actions/attest`.

## Workflow

### 1. Configure minimal `.goreleaser.yaml`

- Copy [goreleaser.yaml](templates/goreleaser.yaml) (`CGO_ENABLED=0`, `-trimpath`, reproducible metadata, platform archives, `main.version` ldflags).
- For multi-binary modules, inject via `{{ .ModulePath }}/internal/buildinfo.Version={{ .Version }}` (`gomod.dir` sets `.ModulePath`).
- Keep GoReleaser's default `git` changelog so direct commits appear alongside PRs, noting `goreleaser check` expects an `origin` remote unless `release.disable: true`.

### 2. Validate and dry-run locally

```bash
goreleaser check
goreleaser release --snapshot --clean
goreleaser build --single-target --snapshot --clean -o dist/<slug>
```

### 3. Automate tag releases in CI

- Copy [cd-goreleaser.yml](../../../github/references/ci-cd/templates/cd-goreleaser.yml) to `.github/workflows/cd.yml` to gate every `v*` tag on `ci.yml` before uploading draft archives and `checksums.txt`.
- The workflow attests `dist/checksums.txt` via `actions/attest`, publishes with `gh release edit --draft=false --verify-tag`, and warms `proxy.golang.org`.
- Keep `fetch-depth: 0`, `cache: false`, and minimal `contents`, `id-token`, `attestations`, and `artifact-metadata` write permissions.

### 4. Package managers, `ko` images, and libraries

- **Homebrew and Scoop**: Render manifests inside `homebrew-tap` and `scoop-bucket`, triggered via [cd](../../../github/references/ci-cd/cd.md#go-library-and-goreleaser-pipelines).
- Keep `homebrew_casks:` and `scoops:` blocks out of `.goreleaser.yaml`.
- **Container images**: Add `kos:` (`repositories`, `platforms`) for multi-arch distroless server images without a Dockerfile.
- **Libraries**: Skip GoReleaser, tag `vX.Y.Z` (or `v2.0.0` with `/v2` suffix), and copy [cd-go-lib.yml](../../../github/references/ci-cd/templates/cd-go-lib.yml) to warm `proxy.golang.org` and `pkg.go.dev`.

### 5. Optional Linux packages (`nfpms`)

- Omit `nfpms:` from user-space-only CLIs such as `fmind/dot`. GoReleaser embeds nFPM in pure Go, covering outputs with `checksums.txt` and `actions/attest`.
- With `EnableShellCompletion: true`, probe `<cli> completion --help` and bundle scripts (`vendor-completions` for `deb`, `site-functions` for `rpm`/`apk`/`archlinux`).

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

- **Use v2 keys**: Use `archives.formats` and `kos.repositories` instead of v1 keys.
- **Dirty tree and missing tag**: `goreleaser release` requires a clean tree and tag, so always use `--snapshot` locally.
- **Avoid CGO in cross-builds**: Keep pure-Go drivers such as `modernc.org/sqlite` because CGO requires per-OS C toolchains.
