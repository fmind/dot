---
name: foundation
description: "Configure Go module layout, mise tasks, golangci-lint v2, Lefthook, govulncheck, and project scaffolding."
---

# Go Stack Standard

Shared Go module layout, mise pins, golangci-lint v2 formatting and linting, and gotestsum testing defaults.

Preserve existing conventions on legacy repos and route specialists to their dedicated guides.

## Defaults

### Toolchain and module layout

- **Pin toolchain in `mise.toml` and `go.mod`**: Use minor-only `go <major>.<minor>` matching `mise.toml` in library `go.mod` files (no patch or `toolchain` line), and pin exact versions with `GOTOOLCHAIN = "local"` in [mise.toml](templates/mise.toml) ([mise](../../../mise/SKILL.md)).
- **Prefer precompiled linters**: Run golangci-lint from mise instead of `go tool golangci-lint` to keep `go.mod` clean and avoid cold recompiles.
- **Keep `govulncheck` out of offline `check`**: Run the version pinned in [mise.toml](templates/mise.toml) via `mise run vuln` since it queries `https://vuln.go.dev` online (reused by PR CI and weekly `security.yml` in [ci-cd](../../../github/references/ci-cd/GUIDE.md)).
- **Keep `install`, `check`, and `test` honest**: `mise run install` runs `go mod download`, `check` runs `go mod tidy -diff` and `go mod verify`, and `test` runs `-race -count=1 -shuffle=on`.
- **Isolate tool deps on libraries**: Run `govulncheck` via `go run` or `-modfile=tools.mod` on zero-dep libraries rather than adding `tool` directives to `go.mod` (apps may use `go get -tool`).

### Formatting, linting, and static checks

- **Single formatter owner**: `golangci-lint fmt` v2 runs `gofumpt` (extra rules `group-params`, `clothe-returns`, `balance-calls`) and `goimports` with `local-prefixes` from [golangci.yml](templates/golangci.yml).
- **Curated v2 lint gate**: [golangci.yml](templates/golangci.yml) owns the full linter set, `errcheck`/`errorlint`/`misspell`/`nolintlint` settings, and `issues` config.
- **Modernizer checks**: Keep `go fix -diff ./...` in `check` alongside golangci-lint's `modernize` analyzer.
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
