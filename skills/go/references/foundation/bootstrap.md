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

| Target              | Template                                                               |
| :------------------ | :--------------------------------------------------------------------- |
| `mise.toml`         | [mise-lean.toml](../../templates/mise-lean.toml)                       |
| `.golangci.yml`     | [golangci.yml](../../templates/golangci.yml)                           |
| `.betterleaks.toml` | [betterleaks.toml](../../../code-security/templates/betterleaks.toml)  |
| `.gitignore`        | [gitignore](../../templates/gitignore)                                 |
| `README.md`         | [README.md](../../../docs/templates/README.md)                         |
| `LICENSE`           | [bootstrap licenses](../../../github/references/bootstrap.md#licenses) |

**Standard tier** (replace `mise-lean.toml` with [mise.toml](../../templates/mise.toml) and add):

| Target         | Template                                                                                                                                                                                                                                         |
| :------------- | :----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `lefthook.yml` | [lefthook.yml](../../../git-delivery/templates/lefthook.yml) + [Go delta](../../../git-delivery/references/lefthook.md#stack-formatter-deltas)                                                                                                   |
| `dprint.jsonc` | [dprint.jsonc.template](../../../mise/templates/dprint.jsonc.template)                                                                                                                                                                           |
| `lychee.toml`  | [lychee.toml](../../../mise/templates/lychee.toml)                                                                                                                                                                                               |
| `.ignore`      | [ignore](../../templates/ignore)                                                                                                                                                                                                                 |
| `AGENTS.md`    | [AGENTS.md.template](../../templates/AGENTS.md.template)                                                                                                                                                                                         |
| `.github/`     | [ci-go.yml](../../../github/templates/workflows/ci-go.yml), [security.yml](../../../github/templates/workflows/security.yml), [arbitre.yaml](../../../github/templates/arbitre.yaml), [dependabot.yml](../../../github/templates/dependabot.yml) |

Add `goreleaser` and `gh` to `mise.toml` when shipping released binaries. Create the isolated `govulncheck` tool module on Standard repos:

```bash
mkdir -p tools
go -C tools mod init <import_path>/tools/govulncheck && mv tools/go.mod tools/govulncheck.mod
go get -modfile=tools/govulncheck.mod -tool golang.org/x/vuln/cmd/govulncheck
```

### 3. Copy app-profile sources

- **Library**: [lib.go.template](../../templates/lib.go.template) and [lib_test.go.template](../../templates/lib_test.go.template) (public libs add `doc.go` and `Example*` tests).
- **CLI**: [cli](../cli.md) (`templates/cli/{main.go,main_test.go}.template`).
- **HTTP API**: [http-api](../http-api.md) (`templates/http-api/{main.go,server.go}.template`).
- **Web UI (GOTH)**: [web-ui](../web-ui.md) (`templates/web-ui/*` + `templates/http-api/main.go.template`).
- **Worker / Job**: [database-and-jobs](../database-and-jobs.md) (`templates/worker/main.go.template`).
- **MCP / ADK / Release**: [mcp](../../../agent-frameworks/references/mcp.md), [google-adk](../../../agent-frameworks/references/google-adk.md), or [release](../release.md).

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
