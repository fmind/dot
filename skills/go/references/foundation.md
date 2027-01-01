---
name: foundation
description: "Configure Go module layout, Lean/Standard mise tasks, golangci-lint, Lefthook, govulncheck, and bootstrap."
---

# Go Stack Standard & Bootstrap

Shared Go module layout, `mise` task deltas, `golangci-lint` config, `govulncheck` isolation, and project bootstrap.

Preserve existing conventions on existing repos. [github/bootstrap](../../github/references/bootstrap.md) owns repository tiers, licenses, and shared repo files.

## Defaults

### Toolchain and cross-OS locks

- **Latest Go release**: Use the latest stable Go minor in `go.mod` (`go <major>.<minor>`, minor-only with no `toolchain` line so downstream toolchains stay flexible).
- **Locked toolchain**: Lock exact Go versions in `mise.lock` with `GOTOOLCHAIN = "local"`.
- **Cross-OS lockfiles**: Add `"windows-x64"` to `lockfile_platforms` and copy [gitattributes](../../github/templates/gitattributes) (`* text=auto eol=lf`) when CI runs Windows tests, scoping `os = ["linux", "macos"]` only on tools lacking Windows assets.
- **Precompiled linters**: Run `golangci-lint` from `mise` instead of `go tool golangci-lint` to keep `go.mod` clean and avoid cold recompiles.

### Module and task hygiene

- **Three-tier Go tool isolation**: Pin precompiled CLIs in `mise.toml` and heavy Go tools (`govulncheck`) in `tools/<tool>.mod`.
- **Root `go.mod` tools**: Add `tool` directives to root `go.mod` only for zero-dep or imported modules (for example `go-claims`), omitting `go.sum` from `ci.yml` cache `hashFiles(...)` on zero-dependency libraries.
- **Isolate `govulncheck`**: Pin `govulncheck` in `tools/govulncheck.mod` and run it via `mise run vuln` (used by weekly `security.yml`).
- **Scan tool mods**: Ensure `trivy.yaml` scans `tools/*.mod` per [trivy](../../code-security/references/trivy.md).
- **Never tidy tool mods from root**: Running `go mod tidy -modfile=tools/*.mod` scans parent repo `.go` files and fails.
- **Exclude non-Go dirs from `./...`**: Add `ignore` directives in `go.mod` only for pure non-Go trees (for example `./dist`, `./tmp`), never directories containing helper `.go` tools that `go build ./...` and `golangci-lint` should check.

### Formatting and linting

- **Single lint and format owner**: [golangci.yml](../templates/golangci.yml) owns Go formatting (`gci`, `gofumpt`), import ordering, modern stdlib bans, and security/correctness checks.
- **Modernize and reachability**: Rely on `modernize` in `check`, run `go fix -diff ./...` during Go upgrades, and run `deadcode` after major refactors.
- **Single-file pre-commit safety**: `golangci-lint fmt -- {staged_files}` rewrites only staged Go files ([lefthook delta](../../git-delivery/references/lefthook.md#stack-formatter-deltas)).

## Bootstrap

### 1. Initialize module

```bash
git init -b main
go mod init <import_path>
go mod edit -go="$(go env GOVERSION | sed -E 's/^go([0-9]+\.[0-9]+).*/\1/')"
```

### 2. Layer Go files onto shared tier templates

Copy shared tier files per [github/bootstrap](../../github/references/bootstrap.md) (`repo-core.toml`, `.betterleaks.toml`, `README.md`, `LICENSE`, plus Standard `lefthook.yml`, `dprint.jsonc`, `lychee.toml`, `AGENTS.md`, and `.github/` with [ci-go.yml](../../github/templates/workflows/ci-go.yml)).

Add the Go-specific files and task deltas:

- Copy [golangci.yml](../templates/golangci.yml) -> `.golangci.yml`, [gitignore](../templates/gitignore) -> `.gitignore`, and [ignore](../templates/ignore) -> `.ignore` (Standard).
- Layer the Go delta below onto [repo-core.toml](../../mise/templates/repo-core.toml), dropping CI/hook tasks on Lean repos and adding `goreleaser` for released binaries.
- Add `golangci-lint fmt` to `format`, add `golangci-lint config verify`, `golangci-lint fmt --diff`, `golangci-lint run ./...` (with `--build-tags=<tags>` when tagged tests exist), `go mod tidy -diff`, `go mod verify` (plus `go mod verify -modfile=tools/govulncheck.mod` when isolated tools exist), and `goreleaser check` (when `.goreleaser.yaml` exists) to `check`, add `[tasks.claims]` (`env.TZ = "UTC"`, `go tool go-claims generate -race ./...`) and use `go tool go-claims check -race ./... -- -shuffle=on -cover` in `test` when `claims/` exists, include `go get -u tool` in `upgrade` when root `go.mod` declares tools, and wire `depends = ["vuln"]` on `[tasks.secure]`:

```toml
[env]
GOTOOLCHAIN = "local"

[tools]
go = "1.27"
golangci-lint = "latest"

[tasks.all]
depends = ["check", "test"]
run = [{ task = "build" }]

[tasks.build]
env.CGO_ENABLED = "0"
run = "go build -trimpath ./..."

[tasks.clean]
run = "rm -rf bin dist tmp coverage.out"

[tasks.secure]
depends = ["vuln"]

[tasks.test]
env.TZ = "UTC"
run = "go test -race -count=1 -shuffle=on -cover ./..."

[tasks.vuln]
run = "go tool -modfile=tools/govulncheck.mod govulncheck ./..."
```

Create the isolated `govulncheck` tool module on Standard repos:

```bash
mkdir -p tools
go -C tools mod init <import_path>/tools/govulncheck && mv tools/go.mod tools/govulncheck.mod
go get -modfile=tools/govulncheck.mod -tool golang.org/x/vuln/cmd/govulncheck
```

### 3. Lock and validate locally

Lock pins per [github/bootstrap](../../github/references/bootstrap.md#2-validate-locally-and-publish-when-authorized) (`mise trust -y && mise lock && mise install && go mod tidy`, uncommenting `[tool_config] locked = true` after locking, plus `dprint config add` and `arbitre update --apply` on Standard repos), then validate:

```bash
mise run format
mise run all
# network vulnerability check:
mise run vuln
# preview local HTML package docs:
go doc -http
```
