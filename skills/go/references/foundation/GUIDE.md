---
name: foundation
description: "Configure Go module layout, mise tasks, golangci-lint v2, Lefthook, govulncheck, and project scaffolding."
---

# Go Stack Standard

Shared Go module layout, mise pins, golangci-lint v2 formatting and linting, and gotestsum testing defaults.

Preserve existing conventions on legacy repos and route specialists to their dedicated guides.

## Defaults

### Toolchain and module layout

- **Pin toolchain in `mise.toml` and `go.mod`**: Use minor-only `go <major>.<minor>` matching `mise.toml` in library `go.mod` files (no patch or `toolchain` line), and pin exact versions with `GOTOOLCHAIN = "local"` in [mise.toml](templates/mise.toml) ([mise](../../../mise/SKILL.md)). Include `windows-x64` in `lockfile_platforms` for cross-OS `go`/`gotestsum` CI matrices while scoping Unix-only linters to `["linux", "macos"]`.
- **Prefer precompiled linters**: Run golangci-lint from mise instead of `go tool golangci-lint` to keep `go.mod` clean and avoid cold recompiles.
- **Keep `govulncheck` out of offline `check`**: Run the version pinned in [mise.toml](templates/mise.toml) via `mise run vuln` since it queries `https://vuln.go.dev` online (reused by weekly `security.yml` in [ci-cd](../../../github/references/ci-cd/GUIDE.md)).
- **Keep `install`, `check`, and `test` honest**: `mise run install` runs `go mod download`, `check` runs `go mod tidy -diff` and `go mod verify`, and `test` runs `-race -count=1 -shuffle=on`.
- **Isolate tool deps on libraries**: Run `govulncheck` via `go run` or `-modfile=tools.mod` on zero-dep libraries rather than adding `tool` directives to `go.mod`. Apps and hybrid CLI-plus-library repos such as `supagents` may declare zero-dep `tool` directives like `go-claims` via `go get -tool`.
- **Exclude non-Go dirs with `ignore`**: Add `ignore` directives in `go.mod` (for example `static/`, `tmp/`, `claims/`) so `go list ./...` and module archives skip non-Go assets.
- **Internal task CLIs (`cmd/<repo>-ops`)**: Replace growing Python or Bash maintenance scripts (such as diff audits or deploy checks) with a small internal Go CLI like `cmd/<repo>-ops` or `dot-tasks`.

### Formatting, linting, and static checks

- **Single formatter owner**: `golangci-lint fmt` v2 runs `gofumpt` (extra rules `group-params`, `clothe-returns`, `balance-calls`), `goimports`, and `gci` (`localmodule`) from [golangci.yml](templates/golangci.yml) with no hardcoded module path.
- **Curated v2 lint gate**: [golangci.yml](templates/golangci.yml) owns the full linter set (including `nilnil`, `nestif`, `funcorder`, `godoclint`, `godox`, `gomoddirectives`, `paralleltest`, `perfsprint`, `prealloc`, `iface`, `interfacebloat`, `iotamixing`, `embeddedstructfieldcheck`, and `dogsled`), `errcheck`/`errorlint`/`misspell`/`nolintlint` settings, and `issues` config. SQL linters (`rowserrcheck`, `sqlclosecheck`, `unqueryvet`) stay opt-in per [database-and-jobs](../database-and-jobs.md), and `depguard`/`forbidigo` stay opt-in to avoid heavy per-repo config.
- **Modernizer and reachability checks**: Rely on golangci-lint's `modernize` analyzer in `check` (avoiding duplicate `go fix -diff ./...` runs), run `go fix ./...` manually during Go upgrades, and run `golang.org/x/tools/cmd/deadcode` after migrations to prune unreachable functions.
- **Single-file pre-commit safety**: `golangci-lint fmt -- {staged_files}` rewrites only staged Go files ([lefthook.yml](templates/lefthook.yml)).
- **Shared telemetry starter**: Copy [telemetry.go.template](templates/telemetry.go.template) only when a service opts into OpenTelemetry ([observability](../observability.md)).

## Workflow

### 1. Bootstrap the project tier

- Follow [bootstrap](references/bootstrap.md) (`Lean / Solo` for tiny tools, `Standard / Published` or `Complex / Team` for shared repos).

### 2. Validate locally before delivery

- Run formatting, the offline gate, and network vulnerability checks when online, and preview package docs locally with `go doc -http`.

```bash
mise run format
mise run all
# network vulnerability check (mirrors uv audit):
mise run vuln
# preview local HTML package docs:
go doc -http
```

## Documentation

- [Go documentation](https://go.dev/doc/)
- [Go modules reference](https://go.dev/ref/mod)
- [golangci-lint v2](https://golangci-lint.run/)
- [govulncheck](https://go.dev/doc/security/vuln/)
- [bootstrap](references/bootstrap.md)
- [craft](../craft/GUIDE.md)
- [language](../language.md)
- [testing](../testing/GUIDE.md)
- [release](../release/GUIDE.md)
