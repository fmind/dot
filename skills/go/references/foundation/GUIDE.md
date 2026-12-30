---
name: foundation
description: "Configure Go module layout, Lean/Standard mise tasks, golangci-lint, Lefthook, govulncheck, and bootstrap."
---

# Go Stack Standard

Shared Go module layout, self-contained `mise` templates, `golangci-lint` config, and `go test` defaults.

Preserve existing conventions on existing repos and route specialists to their dedicated guides.

## Defaults

### Toolchain and cross-OS locks

- **Latest Go release**: Use the latest stable Go minor in `go.mod` (`go <major>.<minor>`, minor-only with no `toolchain` line).
- **Locked toolchain**: Lock exact Go versions in `mise.lock` with `GOTOOLCHAIN = "local"`.
- **Declarative `mise.toml`**: Layer Go tools and tasks from [bootstrap](bootstrap.md) onto [repo-core.toml](../../../mise/templates/repo-core.toml), dropping CI and hook tasks for private Lean repos.
- **Cross-OS lockfiles**: Add `"windows-x64"` to `lockfile_platforms` only when CI runs Windows tests, scoping Unix-only linters with `os = ["linux", "macos"]`.
- **Precompiled linters**: Run `golangci-lint` from `mise` instead of `go tool golangci-lint` to keep `go.mod` clean and avoid cold recompiles.

### Module and task hygiene

- **Three-tier Go tool isolation**: Pin precompiled CLIs in `mise.toml` and heavy Go tools (`govulncheck`) in `tools/<tool>.mod`.
- **Root `go.mod` tools**: Add `tool` directives to root `go.mod` only for zero-dep or imported modules.
- **Isolate `govulncheck`**: Pin `govulncheck` in `tools/govulncheck.mod` and run it via `mise run vuln` (used by weekly `security.yml`).
- **Scan tool mods**: Ensure `trivy.yaml` scans `tools/*.mod` per [trivy](../../../code-security/references/trivy.md).
- **Never tidy tool mods from root**: Running `go mod tidy -modfile=tools/*.mod` scans parent repo `.go` files and fails.
- **Exclude non-Go dirs from `./...`**: Add `ignore` directives in `go.mod` (for example `static/`, `tmp/`) so `go list ./...` skips non-Go trees.

### Formatting and linting

- **Single lint and format owner**: [golangci.yml](../../templates/golangci.yml) owns Go formatting (`gci`, `gofumpt`), import ordering, modern stdlib bans, and security/correctness checks.
- **Modernize and reachability**: Rely on `modernize` in `check`, run `go fix -diff ./...` during Go upgrades, and run `deadcode` after major refactors.
- **Single-file pre-commit safety**: `golangci-lint fmt -- {staged_files}` rewrites only staged Go files ([lefthook delta](../../../git-delivery/references/lefthook.md#stack-formatter-deltas)).

## Workflow

### 1. Bootstrap the project tier

- Follow [bootstrap](bootstrap.md) and the canonical tiers in [github/bootstrap](../../../github/references/bootstrap.md).

### 2. Validate locally before delivery

```bash
mise run format
mise run all
# network vulnerability check:
mise run vuln
# preview local HTML package docs:
go doc -http
```

## References

- [bootstrap](bootstrap.md): Step-by-step Go repository scaffolding for Lean and Standard tiers.
