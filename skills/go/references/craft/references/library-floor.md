# Library Adoption Floor & Decision Matrix

Prefer the Go standard library whenever it solves the problem cleanly in 30 lines or fewer without crypto, parser, or protocol risk.

Shared Tier A/B criteria live in [engineering/craft](../../../../engineering/references/craft.md#library-adoption-floor), with Go-specific static-build and tooling bars below.

## Selection Criteria

1. **Proven adoption and maintenance**: Default to stdlib, then multi-maintainer orgs. Accept a single-maintainer library only when it is a widely adopted Go de facto standard with a stable API and clear exit path.
2. **Real value over custom code**: Adopt a dependency only when it eliminates non-trivial, error-prone, or protocol/parser/crypto code instead of wrapping trivial stdlib helpers.
3. **Static builds and verifiable supply chain**: Require pure Go (`CGO_ENABLED=0` unless CGO is explicitly justified), minimal transitive deps, a permissive OSI license, clean `govulncheck`, and verified checksums (`mise.lock` or `sum.golang.org` with a 48h cooldown).
4. **One canonical tool proven by usage**: Keep one canonical pick per concern with no duplicate opt-ins, and promote tools into default templates only after active use in a real repository.
5. **Stdlib interfaces and easy exit**: Prefer packages composing over standard interfaces (`http.Handler`, `io.Reader`, `fs.FS`, `database/sql`, `log/slog`) to avoid lock-in and minimize agent drift.

## Go-Specific Floor

| Criterion              | Tier A: Production Runtime                                   | Tier B: Dev / Test Only                                     |
| :--------------------- | :----------------------------------------------------------- | :---------------------------------------------------------- |
| **Static builds**      | Pure Go (`CGO_ENABLED=0`) unless CGO is explicitly justified | Cross-platform Go without native C toolchains               |
| **Verification**       | Official SDK or multi-maintainer org, clean `govulncheck`    | Passes `golangci-lint` v2, Go `-race`, and 48h cooldown     |
| **Dependency hygiene** | Minimal transitive deps, avoid heavy ORMs for basics         | Keep CLI and codegen tools out of runtime `go.mod` requires |

## Stdlib-First Decision Matrix

| Concern              | Default (Stdlib First)                              | Proven External (When Earned)                                          | Avoid / Watch Out                                                    |
| :------------------- | :-------------------------------------------------- | :--------------------------------------------------------------------- | :------------------------------------------------------------------- |
| **CLI / Env**        | `os.Args` / `flag` (tiny single-verb tools)         | `urfave/cli/v3` (0 runtime deps, `Sources: cli.EnvVars`)               | Mixing `flag` + `caarlos0/env` + `cobra` in new repos                |
| **HTTP / API**       | `net/http` `ServeMux` (method/path patterns)        | `danielgtaylor/huma/v2` via `humago` (OpenAPI 3.1, RFC 9457)           | Proprietary-context frameworks (`gin`, `echo`), `http.DefaultClient` |
| **Web UI**           | `html/template` (tiny static forms)                 | `a-h/templ` + vendored HTMX + Tailwind v4 (`embed.FS`, zero custom JS) | `esbuild`/Node pipelines when hypermedia suffices                    |
| **JSON / UUID**      | `encoding/json/v2`, `uuid` (stdlib)                 | `google/jsonschema-go`, `santhosh-tekuri/jsonschema/v6`                | Legacy `github.com/google/uuid` on greenfield modules                |
| **YAML / TOML / MD** | Stdlib text/bufio when trivial                      | `go.yaml.in/yaml/v4`, `pelletier/go-toml/v2`, `yuin/goldmark`          | Unmaintained `gopkg.in/yaml.v2`, `blackfriday`                       |
| **Syntax / HTML**    | `html/template` escaping                            | `alecthomas/chroma/v2` (syntax highlighting)                           | Rendering untrusted raw HTML without escaping or strict sanitization |
| **Compression**      | `compress/gzip` (stdlib)                            | `andybalholm/brotli`, `klauspost/compress` (zstd/gzip)                 | Unbounded decompression without `io.LimitReader`                     |
| **CLI / Media / RL** | Stdlib `os`, `image`, `time`                        | `golang.org/x/term`, `golang.org/x/image`, `golang.org/x/time/rate`    | Heavy UI/image toolchains when pure Go suffices                      |
| **SQL / Jobs**       | `database/sql` + explicit SQL                       | `jackc/pgx/v5` + `sqlc`, `modernc.org/sqlite`, `goose/v3`, `river`     | `mattn/go-sqlite3` (CGO), heavy ORMs (`gorm`), open-core             |
| **Logs / OTel**      | `log/slog` (`TextHandler` dev, `JSONHandler` prod)  | Opt-in `go.opentelemetry.io/otel` + `otelhttp`                         | Global mutable logger singletons (`zap.L()`), noisy PII              |
| **Auth / Crypto**    | `crypto/*`, `crypto/mldsa`, `CrossOriginProtection` | `coreos/go-oidc/v3`, `golang-jwt/jwt/v5`, `golang.org/x/crypto/argon2` | Hand-rolled crypto/JWT parsing, static CSRF tokens                   |
| **Testing**          | `testing`, `testing/synctest`, `httptest`, fuzzing  | `google/go-cmp`, `gotestsum`, `testcontainers-go`                      | `stretchr/testify` in public libraries (opt-in apps only)            |
