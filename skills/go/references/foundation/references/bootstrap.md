# Go Project Bootstrap

Scaffold a Go repository matching the tiers in [github/bootstrap](../../../../github/references/bootstrap.md).

## Workflow

### 1. Initialize the module

- Choose `slug`, `module` (`github.com/<owner>/<slug>`), `package` (short lowercase identifier), `holder`, and `year`.
- Keep the `go <major>.<minor>` directive minor-only matching `mise.toml` on libraries without a patch or `toolchain` directive ([go.mod.template](../templates/go.mod.template)).

```bash
go mod init <module>
```

### 2. Copy shared project files

| Target                                    | Template                                                                                                                                                                                                                                                                               |
| :---------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `mise.toml`                               | [mise.toml](../templates/mise.toml) (pin exact versions before locking, add `goreleaser` for binaries)                                                                                                                                                                                 |
| `.golangci.yml`                           | [golangci.yml](../templates/golangci.yml) (replace `<import_path>`)                                                                                                                                                                                                                    |
| `lefthook.yml`                            | [lefthook.yml](../templates/lefthook.yml)                                                                                                                                                                                                                                              |
| `dprint.jsonc`                            | [mise/dprint.jsonc](../../../../mise/templates/dprint.jsonc)                                                                                                                                                                                                                           |
| `.betterleaks.toml`                       | [betterleaks.toml](../../../../code-security/templates/betterleaks.toml)                                                                                                                                                                                                               |
| `.gitignore`, `.ignore`, `.gitattributes` | [gitignore](../templates/gitignore), [ignore](../templates/ignore), [gitattributes](../templates/gitattributes)                                                                                                                                                                        |
| `AGENTS.md`, `LICENSE`                    | [AGENTS.md.template](../templates/AGENTS.md.template), [project-license](../../../../github/references/project-license/GUIDE.md)                                                                                                                                                       |
| `.github/` workflows                      | [ci-go.yml](../../../../github/references/ci-cd/templates/ci-go.yml), [security-go.yml](../../../../github/references/ci-cd/templates/security-go.yml), [arbitre.yaml](../../../../github/templates/arbitre.yaml), [dependabot-go.yml](../../../../github/templates/dependabot-go.yml) |

### 3. Copy profile sources

- **Library**: Copy [lib.go.template](../templates/lib.go.template) and [lib_test.go.template](../templates/lib_test.go.template) with zero runtime deps and `google/go-cmp` for tests.
- **Public library hardening**: Add `doc.go` and runnable `Example*` tests.
- **CLI**: Copy `cmd/<slug>/main.go` and `main_test.go` from [cli](../../cli/GUIDE.md) with a concise `// Command <slug>` doc comment.
- **HTTP API or Web UI**: Copy HTTP API sources from [http-api](../../http-api/GUIDE.md) or GOTH templates and `.air.toml` from [web-ui](../../web-ui/GUIDE.md).
- **MCP, ADK, or Release**: Add server/agent sources from [mcp](../../../../agent-frameworks/references/mcp/GUIDE.md) or [google-adk](../../../../agent-frameworks/references/google-adk.md), and copy [cd-go-lib.yml](../../../../github/references/ci-cd/templates/cd-go-lib.yml) or [release](../../release/GUIDE.md).

### 4. Lock and verify

```bash
git init -b main
mise trust -y
mise lock
mise run install
mise run all
```
