---
name: release
description: "Release Go binaries and modules with GoReleaser, checksums, actions/attest, and SemVer tags."
---

# Go Releases (GoReleaser & Modules)

Build, archive, checksum, attest, and publish static Go binaries from [goreleaser.yaml](../templates/goreleaser.yaml) on `v*` tags, and publish libraries via SemVer Git tags.

[git-delivery](../../git-delivery/references/release.md) owns versioning, signed tags, and verification, while [containerize](../../infra/references/containerize.md) owns container images.

## Workflow

### 1. Configure minimal `.goreleaser.yaml`

- Copy [goreleaser.yaml](../templates/goreleaser.yaml) for static cross-OS archives and `-ldflags` version injection.
- Pre-generate static `bash`, `zsh`, and `fish` completions only when shipping `nfpms` or static Homebrew tap casks, using flat `before.hooks` entries (`rm -rf tmp/completions`, `mkdir -p tmp/completions`, and one `sh -c 'go run ./cmd/<slug> completion <sh> > tmp/completions/<slug>.<sh>'` per shell, avoiding `dist/` because GoReleaser requires it empty after `before.hooks`).
- For multi-binary modules, inject via `{{ .ModulePath }}/internal/buildinfo.Version={{ .Version }}` (`gomod.dir` sets `.ModulePath`).
- Keep GoReleaser's default `git` changelog so direct commits appear alongside PRs, noting `goreleaser check` expects an `origin` remote unless `release.disable: true`.

### 2. Validate and dry-run locally

```bash
goreleaser check
goreleaser release --snapshot --clean
goreleaser build --single-target --snapshot --clean -o dist/<slug>
```

### 3. Automate tag releases in CI

- Copy [cd-goreleaser.yml](../../github/templates/workflows/cd-goreleaser.yml) to `.github/workflows/cd.yml` for CI-gated `v*` releases, `actions/attest` provenance, and `proxy.golang.org` warming.
- Pin `goreleaser` in `mise.toml` (CD uses the runner's preinstalled `gh`).
- Keep Homebrew and Scoop manifest rendering in the receiving tap repos triggered via `workflow_dispatch` per [github/ci-cd](../../github/references/ci-cd.md#continuous-delivery-patterns), not inside `.goreleaser.yaml`.
- For pure Go libraries, skip GoReleaser and publish with `gh release create --verify-tag --notes-from-tag` plus `go list -m` proxy warming.
- Verify published GoReleaser or pure Go library releases (auto-skipping checksums and taps when absent) via [git-delivery/release](../../git-delivery/references/release.md#5-verify-published-release-read-only).

## Gotchas

- **Dirty tree and missing tag**: `goreleaser release` requires a clean tree and tag, so always pass `--snapshot` locally.
- **Immutable Go proxy tags**: Once fetched by `proxy.golang.org`, a published module tag stays cached permanently, so keep rapid iterations on `v0.*` and cut a forward patch or minor instead of retagging.
- **Avoid CGO in cross-builds**: Keep pure-Go drivers such as `modernc.org/sqlite` because CGO requires per-OS C toolchains.
