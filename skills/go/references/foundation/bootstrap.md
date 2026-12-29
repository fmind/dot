# Go Project Bootstrap

Scaffold a Go repo matching [github/bootstrap](../../../github/references/bootstrap.md).

## Workflow

### 1. Initialize module

Pick `slug`, `module` (`github.com/<owner>/<slug>`), `package`, `holder`, and `year`. Keep `go <major>.<minor>` minor-only on libraries ([go.mod.template](templates/go.mod.template)).

```bash
go mod init <module>
```

### 2. Copy shared project files

| Target                                    | Template                                                                                                                                                                                                                                                       |
| :---------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `mise.toml`                               | [mise.toml](templates/mise.toml)                                                                                                                                                                                                                               |
| `.golangci.yml`                           | [golangci.yml](templates/golangci.yml)                                                                                                                                                                                                                         |
| `lefthook.yml`                            | [lefthook.yml](templates/lefthook.yml)                                                                                                                                                                                                                         |
| `dprint.jsonc`                            | [mise/dprint.jsonc](../../../mise/templates/dprint.jsonc)                                                                                                                                                                                                      |
| `.betterleaks.toml`                       | [betterleaks.toml](../../../code-security/templates/betterleaks.toml)                                                                                                                                                                                          |
| `.gitignore`, `.ignore`, `.gitattributes` | [gitignore](templates/gitignore), [ignore](templates/ignore), [gitattributes](templates/gitattributes)                                                                                                                                                         |
| `AGENTS.md`, `LICENSE`                    | [AGENTS.md.template](templates/AGENTS.md.template), [project-license](../../../github/references/project-license/GUIDE.md)                                                                                                                                     |
| `.github/`                                | [ci-go.yml](../../../github/references/ci-cd/templates/ci-go.yml), [security.yml](../../../github/references/ci-cd/templates/security.yml), [arbitre.yaml](../../../github/templates/arbitre.yaml), [dependabot.yml](../../../github/templates/dependabot.yml) |

Pin exact versions in `mise.toml`, swap `uv` to `gomod` in `dependabot.yml`, and uncomment `[tool_config] locked = true` after locking. Add `goreleaser` for binaries.

Create isolated Go tool modfiles for `vuln` and `caps` (required by `mise run secure` and `dot check repo`):

```bash
mkdir -p tools
go -C tools mod init <module>/tools/govulncheck && mv tools/go.mod tools/govulncheck.mod
go -C tools mod init <module>/tools/capslock && mv tools/go.mod tools/capslock.mod
go get -modfile=tools/govulncheck.mod -tool golang.org/x/vuln/cmd/govulncheck
go get -modfile=tools/capslock.mod -tool github.com/google/capslock/cmd/capslock
```

### 3. Copy profile sources

- **Library**: [lib.go.template](templates/lib.go.template), [lib_test.go.template](templates/lib_test.go.template) (zero runtime or test dependencies). Public libraries add `doc.go` and `Example*` tests.
- **CLI / API / UI**: [cli](../cli/GUIDE.md), [http-api](../http-api/GUIDE.md), or [web-ui](../web-ui/GUIDE.md).
- **MCP / ADK / Release**: [mcp](../../../agent-frameworks/references/mcp/GUIDE.md), [google-adk](../../../agent-frameworks/references/google-adk/GUIDE.md), [cd-go-lib.yml](../../../github/references/ci-cd/templates/cd-go-lib.yml), or [release](../release/GUIDE.md).

### 4. Lock and verify

```bash
git init -b main
mise trust -y
mise lock
mise run install
mise run all
```
