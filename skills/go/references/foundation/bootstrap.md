# Go Project Bootstrap

Scaffold a Go repo matching [github/bootstrap](../../../github/references/bootstrap.md) using Lean (default for private solo repos) or Standard (public CLIs, libraries, services).

## Workflow

### 1. Initialize module and pick placeholders

Pick `<slug>`, `<owner>`, `<import_path>` (`github.com/<owner>/<slug>`), `<package>`, and `<description>`.

Keep `go <major>.<minor>` minor-only on libraries so downstream toolchains stay flexible.

```bash
git init -b main
go mod init <import_path>
go mod edit -go="$(go env GOVERSION | sed -E 's/^go([0-9]+\.[0-9]+).*/\1/')"
```

### 2. Copy project files by tier

**Lean / Solo tier** (private tools, scripts, small CLIs):

| Target              | Source                                                                                   |
| :------------------ | :--------------------------------------------------------------------------------------- |
| `mise.toml`         | [repo-core.toml](../../../mise/templates/repo-core.toml) + Go delta (drop CI/hook tasks) |
| `.golangci.yml`     | [golangci.yml](../../templates/golangci.yml)                                             |
| `.betterleaks.toml` | [betterleaks.toml](../../../code-security/templates/betterleaks.toml)                    |
| `.gitignore`        | [gitignore](../../templates/gitignore)                                                   |
| `README.md`         | [README standard](../../../docs/references/repository/docs.md#readme-standard)           |
| `LICENSE`           | [bootstrap licenses](../../../github/references/bootstrap.md#licenses)                   |

**Standard tier** (keep all [repo-core.toml](../../../mise/templates/repo-core.toml) tasks + Go delta below, and add):

| Target         | Template                                                                                                                                                                                                                                         |
| :------------- | :----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `lefthook.yml` | [lefthook.yml](../../../git-delivery/templates/lefthook.yml) + [Go delta](../../../git-delivery/references/lefthook.md#stack-formatter-deltas)                                                                                                   |
| `dprint.jsonc` | [dprint.jsonc.template](../../../mise/templates/dprint.jsonc.template)                                                                                                                                                                           |
| `lychee.toml`  | [lychee.toml](../../../mise/templates/lychee.toml)                                                                                                                                                                                               |
| `.ignore`      | [ignore](../../templates/ignore)                                                                                                                                                                                                                 |
| `AGENTS.md`    | [AGENTS.md.template](../../../agent-harnesses/templates/AGENTS.md.template)                                                                                                                                                                      |
| `.github/`     | [ci-go.yml](../../../github/templates/workflows/ci-go.yml), [security.yml](../../../github/templates/workflows/security.yml), [arbitre.yaml](../../../github/templates/arbitre.yaml), [dependabot.yml](../../../github/templates/dependabot.yml) |

Go delta on top of [repo-core.toml](../../../mise/templates/repo-core.toml) (add `goreleaser` and `gh` when shipping released binaries, and `golangci-lint fmt` / `go mod tidy -diff` / `go mod verify` / `golangci-lint` steps into `format` and `check`):

```toml
[env]
GOTOOLCHAIN = "local"

[tools]
go = "latest"
golangci-lint = "latest"

[tasks.all]
depends = ["check", "test"]
run = [{ task = "build" }]

[tasks.build]
env = { CGO_ENABLED = "0" }
run = "go build -trimpath ./..."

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

### 3. Implement app-profile entrypoints

- **Library**: Export focused types in the root package with table-driven tests (public libs add `doc.go` and `Example*` tests).
- **CLI**: Follow [cli](../cli.md) (`cmd/<slug>/main.go` and black-box `main_test.go`).
- **HTTP API**: Follow [http-api](../http-api.md) (`server.go` exporting `NewHandler` + `cmd/<slug>/main.go`).
- **Web UI (GOTH)**: Follow [web-ui](../web-ui.md) (`templates/*.templ`, `assets/styles.css`, `server.go`).
- **Worker / Job**: Follow [database-and-jobs](../database-and-jobs.md) (`--once` or polling worker with graceful drain).
- **MCP / ADK / Release**: Follow [mcp](../../../agent-frameworks/references/mcp.md), [google-adk](../../../agent-frameworks/references/google-adk.md), or [release](../release.md).

### 4. Pin, lock, and verify

On Standard repos, populate `dprint` plugin checksums and freeze GitHub Action SHAs before running `mise run all`.

Uncomment `[tool_config] locked = true` after `mise lock`.

```bash
mise trust -y
mise lock
mise install
go mod tidy
# Standard tier only:
dprint config add --checksum --minimum-dependency-age P2D npm:dprint-plugin-yaml npm:@dprint/json npm:@dprint/markdown npm:@dprint/toml
arbitre update --apply
mise run install
mise run all
```
