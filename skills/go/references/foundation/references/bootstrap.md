# Go Project Bootstrap

Scaffold a Go 1.27+ repository matching the tiers in [github/bootstrap](../../../../github/references/bootstrap.md).

## Steps

1. **Gather basics**: Choose `slug`, `module` (`github.com/<owner>/<slug>`), `package` (short lowercase identifier), `holder`, and `year`.
1. **Initialize module**: Run `go mod init <module>` so `go.mod` records `go 1.27` (minor only on libraries, without a patch or `toolchain` directive; [go.mod.template](../templates/go.mod.template)).
1. **Copy shared layer**:
   - `mise.toml` from [mise.toml](../templates/mise.toml) (pin exact tool versions before locking, add `goreleaser` for distributed binaries).
   - `.golangci.yml` from [golangci.yml](../templates/golangci.yml) (replace `<import_path>`).
   - `lefthook.yml` from [lefthook.yml](../templates/lefthook.yml).
   - `dprint.jsonc` from [mise/dprint.jsonc](../../../../mise/templates/dprint.jsonc).
   - `.betterleaks.toml` from [betterleaks.toml](../templates/betterleaks.toml).
   - `.gitignore` from [gitignore](../templates/gitignore), `.ignore` from [ignore](../templates/ignore), `.gitattributes` from [gitattributes](../templates/gitattributes).
   - `AGENTS.md` from [AGENTS.md.template](../templates/AGENTS.md.template), `LICENSE` from [project-license](../../../../github/references/project-license/GUIDE.md).
   - CI/security workflows from [ci-go.yml](../../../../github/references/ci-cd/templates/ci-go.yml), [security-go.yml](../../../../github/references/ci-cd/templates/security-go.yml), [arbitre.yaml](../../../../github/templates/arbitre.yaml), and [dependabot-go.yml](../../../../github/templates/dependabot-go.yml).
1. **Copy profile sources**:
   - **Library**: `<package>.go` from [lib.go.template](../templates/lib.go.template) and `<package>_test.go` from [lib_test.go.template](../templates/lib_test.go.template) (zero runtime deps; `google/go-cmp` test dep). Add `doc.go`, runnable `Example*` tests, and uncomment `forbidigo` (excluding `cmd/` and `_test.go`) plus `depguard` in `.golangci.yml` on zero-dependency public libraries.
   - **CLI**: add `cmd/<slug>/main.go` and `cmd/<slug>/main_test.go` from [cli](../../cli/GUIDE.md) (`urfave/cli/v3`), with a concise `// Command <slug> ...` doc comment (usage, commands, flags, exit codes) for `pkg.go.dev`.
   - **HTTP API**: add `cmd/<slug>/main.go`, `server.go`, `server_test.go`, and `.env.example` from [http-api](../../http-api/GUIDE.md) (`chi/v5` + `huma/v2` + `urfave/cli/v3`).
   - **Web UI (GOTH)**: add templates, `styles.css`, `server.go`, `server_test.go`, and `.air.toml` from [web-ui](../../web-ui/GUIDE.md) (`templ` + HTMX + Tailwind v4).
   - **MCP / ADK**: add server or agent sources from [agent-frameworks/mcp](../../../../agent-frameworks/references/mcp/GUIDE.md) or [google-adk](../../../../agent-frameworks/references/google-adk.md).
   - **Release (optional)**: copy [cd-go-lib.yml](../../../../github/references/ci-cd/templates/cd-go-lib.yml) for pure Go libraries, or add `.goreleaser.yaml` from [release](../../release/GUIDE.md) and `cd-goreleaser.yml` from [ci-cd](../../../../github/references/ci-cd/GUIDE.md) for binaries.
1. **Lock and verify**:

```bash
git init -b main
mise trust -y
mise lock
mise run install
mise run all
```
