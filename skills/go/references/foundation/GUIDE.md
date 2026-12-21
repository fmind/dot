---
name: foundation
description: "Configure Go 1.27+ module layout, mise tasks, golangci-lint v2, Lefthook, govulncheck, and project scaffolding."
---

# Go Stack Standard

Shared Go `1.27+` module layout, `mise` pins, `golangci-lint` v2 formatting and linting, and `gotestsum` testing defaults.

Preserve existing conventions on legacy repos and route specialists to their dedicated guides.

## Defaults

### Toolchain and module layout

- **Pin toolchain in `mise.toml` and `go.mod`**: Use minor-only `go 1.27` (no patch or `toolchain` line) in library `go.mod` files, and pin exact `1.27.x` with `GOTOOLCHAIN = "local"`, `golangci-lint`, and `gotestsum` in `mise.toml` ([mise](../../../mise/SKILL.md)).
- **Prefer precompiled linters over `go tool golangci-lint`**: Running `golangci-lint` from `mise` avoids polluting `go.mod` with linter dependencies and eliminates slow cold recompiles.
- **Keep `govulncheck` out of offline `check`**: `govulncheck` queries `https://vuln.go.dev` online, so run the pinned `govulncheck@v1.11.0` via `mise run vuln` (reused by PR CI runs and weekly `security.yml` in [ci-cd](../../../github/references/ci-cd/GUIDE.md)).
- **Keep `install`, `check`, and `test` honest**: `mise run install` runs `go mod download` (never mutating `go.mod`), `check` verifies `go mod tidy -diff` and `go mod verify`, and `test` runs `-race -count=1 -shuffle=on`.
- **Separate tool deps cleanly on libraries**: On zero-dependency libraries, run `go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...` (or `-modfile=tools.mod`) instead of adding `tool` directives into the shipped `go.mod`; apps can pin `go get -tool github.com/a-h/templ/cmd/templ` directly.

### Formatting, linting, and static checks

- **Single formatter owner**: `golangci-lint fmt` v2 runs both `gofumpt` (with `extra.group-params`, `extra.clothe-returns`, and `extra.balance-calls`, replacing deprecated `extra-rules`) and `goimports` using `local-prefixes` from [golangci.yml](templates/golangci.yml).
- **Curated v2 lint gate**: Enable `asasalint`, `bidichk`, `bodyclose`, `canonicalheader`, `containedctx`, `contextcheck`, `copyloopvar`, `dupword`, `durationcheck`, `errchkjson`, `errname`, `errorlint`, `exhaustive` (`default-signifies-exhaustive: true`, ignoring `^reflect\.Kind$`), `exptostd`, `fatcontext`, `gocheckcompilerdirectives`, `gochecknoinits`, `gocognit` (limit 30, prod-only), `gocritic` (excluding `ifElseChain`), `godoclint`, `gomoddirectives`, `goprintffuncname`, `gosec`, `intrange`, `iotamixing`, `loggercheck`, `makezero`, `mirror`, `misspell`, `modernize`, `musttag`, `nilerr`, `nilnesserr`, `noctx`, `nolintlint` (`allow-unused: false`), `nosprintfhostport`, `perfsprint`, `prealloc`, `predeclared`, `reassign`, `recvcheck`, `revive` (`enable-default-rules: true`, enforcing `exported` and `package-comments` outside `internal/`), `rowserrcheck`, `sloglint` (`context: scope`), `sqlclosecheck`, `spancheck`, `testableexamples`, `thelper`, `tparallel`, `unconvert`, `unparam`, `unqueryvet`, `usestdlibvars`, `usetesting`, `wastedassign`, and `whitespace` on `default: standard` with `generated: strict`, `warn-unused: true`, `run.allow-parallel-runners: true`, and `govet` disabling `fieldalignment` and `shadow`. Add `forbidigo` (excluding `cmd/` and `_test.go`, blocking `fmt.Print*`, `os.Stdout`/`os.Stderr`, `os.Exit`, `log.*`, and `slog.Default`) and optional `depguard` on zero-dependency public libraries.
- **Single-file pre-commit safety**: `golangci-lint fmt -- {staged_files}` rewrites only the passed files and leaves unrelated `.go` files untouched ([lefthook.yml](templates/lefthook.yml)).
- **Shared telemetry starter**: Copy [telemetry.go.template](templates/telemetry.go.template) only when a service opts into OpenTelemetry ([observability](../observability.md)).

## Workflow

### 1. Bootstrap the project tier

- Follow [bootstrap](references/bootstrap.md) (`Lean / Solo` for tiny tools, `Standard / Published` or `Complex / Team` for shared repos).

### 2. Validate locally before delivery

- Run `mise run format`, `mise run all`, and `mise run vuln` (when network access is enabled) before reporting done. Preview local HTML package docs with `go doc -http`.

```bash
mise run format
mise run all
# network vulnerability check (mirrors uv audit):
mise run vuln
```

## Documentation

- [Go documentation](https://go.dev/doc/)
- [Go modules reference](https://go.dev/ref/mod)
- [golangci-lint v2](https://golangci-lint.run/)
- [govulncheck](https://go.dev/doc/security/vuln/)
- Companion guides: [bootstrap](references/bootstrap.md), [craft](../craft/GUIDE.md), [language](../language.md), [testing](../testing/GUIDE.md), [release](../release/GUIDE.md).
