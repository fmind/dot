# Library Adoption Floor & Decision Matrix

Prefer the Go 1.27+ standard library whenever it solves the problem cleanly in `<= 30` lines without crypto, parser, or protocol risk. Shared Tier A/B criteria live in [engineering/craft](../../../../engineering/references/craft.md#library-adoption-floor), with Go-specific static-build and tooling bars below.

## Go-Specific Floor

| Criterion              | Tier A: Production Runtime                                   | Tier B: Dev / Test Only                                      |
| :--------------------- | :----------------------------------------------------------- | :----------------------------------------------------------- |
| **Static builds**      | Pure Go (`CGO_ENABLED=0`) unless CGO is explicitly justified | Cross-platform Go 1.27 without native C toolchains           |
| **Verification**       | Official SDK or multi-maintainer org, clean `govulncheck`    | Passes `golangci-lint` v2, Go 1.27 `-race`, and 48h cooldown |
| **Dependency hygiene** | Minimal transitive deps, avoid heavy ORMs for basics         | Keep CLI and codegen tools out of runtime `go.mod` requires  |

## Stdlib-First Decision Matrix

| Concern              | Default (Stdlib First)                              | Proven External (When Earned)                                                                                       | Avoid / Watch Out                                                    |
| :------------------- | :-------------------------------------------------- | :------------------------------------------------------------------------------------------------------------------ | :------------------------------------------------------------------- |
| **CLI / Env**        | `os.Args` / `flag` (tiny single-verb tools)         | `urfave/cli/v3` (0 runtime deps, `Sources: cli.EnvVars`)                                                            | Mixing `flag` + `caarlos0/env` + `cobra` in new repos                |
| **HTTP / API**       | `net/http` `ServeMux` (Go 1.22+ patterns)           | `go-chi/chi/v5` + `danielgtaylor/huma/v2` (OpenAPI 3.1, RFC 9457)                                                   | Heavy reflective frameworks, `http.DefaultClient`                    |
| **Web UI**           | `html/template` (tiny static forms)                 | `a-h/templ` + vendored HTMX + Tailwind v4 (`embed.FS`, zero custom JS)                                              | `esbuild`/Node pipelines when hypermedia suffices                    |
| **JSON / UUID**      | `encoding/json/v2`, `uuid` (Go 1.27 stdlib)         | `google/jsonschema-go` (when generating JSON Schema)                                                                | Legacy `github.com/google/uuid` on greenfield Go 1.27+               |
| **Formats & Schema** | `encoding/json/v2`, `uuid` (Go 1.27 stdlib)         | `goccy/go-yaml` (or `go.yaml.in/yaml/v4`), `pelletier/go-toml/v2`, `yuin/goldmark`, `santhosh-tekuri/jsonschema/v6` | Legacy `google/uuid`, unmaintained `gopkg.in/yaml.v2`, `blackfriday` |
| **SQL / Jobs**       | `database/sql` + explicit SQL                       | `jackc/pgx/v5` + `sqlc`, `modernc.org/sqlite`, `goose/v3`, `river`                                                  | `mattn/go-sqlite3` (CGO), heavy ORMs (`gorm`), open-core             |
| **Logs / OTel**      | `log/slog` (`TextHandler` dev, `JSONHandler` prod)  | Opt-in `go.opentelemetry.io/otel` + `otelhttp`                                                                      | Global mutable logger singletons (`zap.L()`), noisy PII              |
| **Auth / Cryp**      | `crypto/*`, `crypto/mldsa`, `CrossOriginProtection` | `coreos/go-oidc/v3`, `golang-jwt/jwt/v5`, `golang.org/x/crypto/argon2`                                              | Hand-rolled crypto/JWT parsing, static CSRF tokens                   |
| **Testing**          | `testing`, `testing/synctest`, `httptest`, fuzzing  | `google/go-cmp`, `gotestsum`, `testcontainers-go`                                                                   | `stretchr/testify` in public libraries (opt-in apps only)            |
