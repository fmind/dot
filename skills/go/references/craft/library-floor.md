# Library Adoption Floor & Decision Matrix

Prefer Go stdlib when `<= 50-80` tested lines avoid a heavy or stale module.

Adopt maintained libraries when parsers, protocols, crypto, databases, or rich algorithms earn their keep.

Shared Tier A/B criteria live in [engineering/craft](../../../engineering/references/craft.md#library-adoption-floor).

- **One canonical pick**: Keep one proven library per concern, preferring packages that compose over `http.Handler`, `io.Reader`, `fs.FS`, `database/sql`, and `log/slog`.

## Go-Specific Floor

| Criterion              | Tier A: Production Runtime                            | Tier B: Dev / Test Only                        |
| :--------------------- | :---------------------------------------------------- | :--------------------------------------------- |
| **Static builds**      | Pure Go (`CGO_ENABLED=0`) unless CGO is justified     | Cross-platform Go without C toolchains         |
| **Verification**       | Official SDK or multi-maintainer, clean `govulncheck` | `golangci-lint`, `-race`, and 48h cooldown     |
| **Dependency hygiene** | Minimal transitive deps, no heavy ORMs                | Keep CLI/codegen tools out of runtime `go.mod` |

## Stdlib-First Decision Matrix

| Concern                  | Default (Stdlib First)                      | Proven External (When Earned)                                      | Avoid / Watch Out                       |
| :----------------------- | :------------------------------------------ | :----------------------------------------------------------------- | :-------------------------------------- |
| **CLI / Env**            | `os.Args`, `flag`, `os.LookupEnv`           | `urfave/cli/v3` (0 deps, `cli.EnvVars`)                            | Mixing `flag` + `caarlos0/env`          |
| **HTTP / API**           | `net/http` (`ServeMux`, small REST clients) | `danielgtaylor/huma/v2` (OpenAPI 3.1, RFC 9457)                    | `gin`, `echo`, vendor SDK for 1-2 calls |
| **Web UI**               | `html/template`, GOTH                       | `a-h/templ` + vendored HTMX + standalone Tailwind                  | Node/Vite when hypermedia suffices      |
| **JSON / Schema / UUID** | `encoding/json/v2`, `uuid`                  | `tailscale/hujson`, `google/jsonschema-go`                         | Direct `google/uuid`, legacy `json` v1  |
| **YAML / TOML / MD**     | Stdlib text/bufio                           | `go.yaml.in/yaml/v4`, `pelletier/go-toml/v2`, `goldmark`           | `gopkg.in/yaml.v2`, `blackfriday`       |
| **Sync / Rate**          | `sync`, `time`, stdlib jittered retry       | `x/sync/errgroup`, `x/sync/singleflight`, `x/time/rate`            | Unbounded maps or goroutines            |
| **SQL / Jobs**           | `database/sql` + explicit SQL               | `pgx/v5` + `sqlc`, `modernc.org/sqlite`, `goose/v3`, `river`       | `mattn/go-sqlite3`, `gorm`, open-core   |
| **Logs / OTel**          | `log/slog`                                  | `go.opentelemetry.io/otel` + `otelhttp`                            | Global `zap.L()`, noisy PII             |
| **Auth / Crypto**        | `crypto/*`, `crypto/hkdf`, `crypto/pbkdf2`  | `coreos/go-oidc/v3`, `golang-jwt/jwt/v5`, `x/crypto/argon2`        | Hand-rolled crypto, raw SHA passwords   |
| **AI / MCP**             | `net/http` for simple calls                 | `google.golang.org/genai`, `adk/v2`, `modelcontextprotocol/go-sdk` | Unbounded agent loops                   |
| **Testing**              | `testing`, `synctest`, `httptest`, `slices` | `google/go-cmp` (`_test.go`), `testcontainers-go`                  | `testify` or test deps in public libs   |
