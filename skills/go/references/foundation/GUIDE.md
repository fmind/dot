---
name: foundation
description: "Configure Go module layout, mise tasks, golangci-lint v2, Lefthook, govulncheck, and project scaffolding."
---

# Go Stack Standard

Shared Go module layout, `mise` pins, `golangci-lint` v2 config, and `gotestsum` testing defaults.

Preserve existing conventions on existing repos and route specialists to their dedicated guides.

## Defaults

### Toolchain and cross-OS locks

- **Pin toolchain**: Keep minor-only `go <major>.<minor>` in library `go.mod` (no patch or `toolchain` line).
- **Lock local toolchain**: Pin exact versions with `GOTOOLCHAIN = "local"` in [mise.toml](templates/mise.toml).
- **Cross-OS lockfiles**: Include `windows-x64` in `lockfile_platforms` for `go` and `gotestsum` CI matrices while scoping Unix-only linters to `["linux", "macos"]`.
- **Precompiled linters**: Run `golangci-lint` from `mise` instead of `go tool golangci-lint` to keep `go.mod` clean and avoid cold recompiles.
- **Online `govulncheck`**: Run the pinned version via `mise run vuln` (reused by weekly `security.yml` in [ci-cd](../../../github/references/ci-cd/GUIDE.md)).

### Module and task hygiene

- **Honest core tasks**: `mise run install` downloads modules, `check` runs `go mod tidy -diff` and `go mod verify`, and `test` runs `-race -count=1 -shuffle=on`.
- **Three-tier Go tool isolation**: Pin precompiled CLIs in `mise.toml`, heavy Go tools in `tools/<tool>.mod`, and root `tool` only for shared modules.
- **Isolate heavy Go tools**: Pin `govulncheck` in `tools/govulncheck.mod`, run with `go tool -modfile=...`, and scan via `gomod:tools/.*\.mod$` in `trivy.yaml`.
- **Root `go.mod` `tool` only when shared**: Add root `tool` only for zero-dep or imported modules like `go-claims` or `uai` to keep versions lockstepped.
- **Never tidy tool mods from root**: Running `go mod tidy -modfile=tools/*.mod` scans parent repo `.go` files and fails.
- **Exclude non-Go dirs with `ignore`**: Add `ignore` directives in `go.mod` (`static/`, `tmp/`, `claims/`) so `go list ./...` and module archives skip non-Go assets.
- **Task helpers**: Put read-only repo checks in `go test` and multi-step glue in `.mise/tasks/` file tasks before adding a dedicated `cmd/<repo>-ops` CLI.

### Formatting, linting, and static checks

- **Single lint and format owner**: [golangci.yml](templates/golangci.yml) owns formatting (`gofumpt`, `goimports`, `gci` `localmodule`) with no hardcoded module path.
- **Curated v2 lint gate**: The shared config enables `depguard` legacy-stdlib bans, `gochecksumtype`, error, nil, and SQL checks.
- **Modernizer and reachability**: Rely on `modernize` in `check`, run `go fix ./...` during Go upgrades, and run `deadcode` after migrations.
- **Single-file pre-commit safety**: `golangci-lint fmt -- {staged_files}` rewrites only staged Go files ([lefthook.yml](templates/lefthook.yml)).
- **Shared telemetry starter**: Copy [telemetry.go.template](templates/telemetry.go.template) only when a service opts into OpenTelemetry ([observability](../observability.md)).

## Workflow

### 1. Bootstrap the project tier

- Follow [bootstrap](bootstrap.md) (`Lean / Solo` for tiny tools, `Standard / Published` or `Complex / Team` for shared repos).

### 2. Validate locally before delivery

```bash
mise run format
mise run all
# network vulnerability check (mirrors uv audit):
mise run vuln
# preview local HTML package docs:
go doc -http
```

## References

- [bootstrap](bootstrap.md): Step-by-step Go repository scaffolding and template matrix.
