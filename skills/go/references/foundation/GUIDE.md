---
name: foundation
description: "Configure Go module layout, mise tasks, golangci-lint v2, Lefthook, govulncheck, and project scaffolding."
---

# Go Stack Standard

Shared Go module layout, mise pins, golangci-lint v2 formatting and linting, and gotestsum testing defaults.

Preserve existing conventions on existing repos and route specialists to their dedicated guides.

## Defaults

### Toolchain and cross-OS locks

- **Pin toolchain in `mise.toml` and `go.mod`**: Use minor-only `go <major>.<minor>` in library `go.mod` files (no patch or `toolchain` line) and pin exact versions with `GOTOOLCHAIN = "local"` in [mise.toml](templates/mise.toml).
- **Cross-OS lockfiles**: Include `windows-x64` in `lockfile_platforms` for `go` and `gotestsum` CI matrices while scoping Unix-only linters to `["linux", "macos"]`.
- **Prefer precompiled linters**: Run `golangci-lint` from mise instead of `go tool golangci-lint` to keep `go.mod` clean and avoid cold recompiles.
- **Keep `govulncheck` online**: Run the pinned version via `mise run vuln` (reused by weekly `security.yml` in [ci-cd](../../../github/references/ci-cd/GUIDE.md)).

### Module and task hygiene

- **Keep `install`, `check`, and `test` honest**: `mise run install` runs `go mod download`, `check` runs `go mod tidy -diff` and `go mod verify`, and `test` runs `-race -count=1 -shuffle=on`.
- **Isolate tool deps in `tools/*.mod`**: Pin `govulncheck` and `capslock` via `go get -modfile=tools/<tool>.mod -tool` and run via `go tool -modfile=tools/<tool>.mod`.
- **Never tidy tool mods from root**: Running `go mod tidy -modfile=tools/*.mod` scans parent repo `.go` files and fails.
- **Exclude non-Go dirs with `ignore`**: Add `ignore` directives in `go.mod` (`static/`, `tmp/`, `claims/`) so `go list ./...` and module archives skip non-Go assets.
- **Internal task CLIs (`cmd/<repo>-ops`)**: Replace growing Python or Bash maintenance scripts with a small internal Go CLI such as `cmd/<repo>-ops` or `cmd/tasks`.

### Formatting, linting, and static checks

- **Single formatter owner**: `golangci-lint fmt` v2 runs `gofumpt`, `goimports`, and `gci` (`localmodule`) from [golangci.yml](templates/golangci.yml) with no hardcoded module path.
- **Curated v2 lint gate**: [golangci.yml](templates/golangci.yml) enables `depguard` (blocking `encoding/json`, `math/rand`, `io/ioutil`, `github.com/google/uuid`), `gochecksumtype`, nil/error guards, and SQL linters with no repo paths.
- **Modernizer and reachability**: Rely on `modernize` in `check`, run `go fix ./...` manually during Go upgrades, and run `deadcode` after migrations.
- **Single-file pre-commit safety**: `golangci-lint fmt -- {staged_files}` rewrites only staged Go files ([lefthook.yml](templates/lefthook.yml)).
- **Shared telemetry starter**: Copy [telemetry.go.template](templates/telemetry.go.template) only when a service opts into OpenTelemetry ([observability](../observability.md)).

## Workflow

### 1. Bootstrap the project tier

- Follow [bootstrap](bootstrap.md) (`Lean / Solo` for tiny tools, `Standard / Published` or `Complex / Team` for shared repos).

### 2. Validate locally before delivery

- Run formatting, the offline gate, and online vulnerability checks, and preview package docs locally with `go doc -http`.

```bash
mise run format
mise run all
# network vulnerability and capability checks (mirrors uv audit):
mise run vuln
mise run caps
# preview local HTML package docs:
go doc -http
```

## Documentation

- [Go documentation](https://go.dev/doc/)
- [Go modules reference](https://go.dev/ref/mod)
- [golangci-lint v2](https://golangci-lint.run/)
- [bootstrap](bootstrap.md)
