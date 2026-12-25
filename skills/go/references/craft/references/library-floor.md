# Library Adoption Floor & Decision Matrix

Prefer the Go stdlib whenever it solves the problem cleanly in 30 lines or fewer without crypto, parser, or protocol risk.

Shared Tier A/B criteria live in [engineering/craft](../../../../engineering/references/craft.md#library-adoption-floor).

- **One canonical pick**: Keep one proven library per concern, accepting single-maintainer deps only when widely adopted with a stable API and clear exit path.
- **Stdlib interfaces**: Prefer packages composing over `http.Handler`, `io.Reader`, `fs.FS`, `database/sql`, and `log/slog`.

## Go-Specific Floor

| Criterion              | Tier A: Production Runtime                            | Tier B: Dev / Test Only                        |
| :--------------------- | :---------------------------------------------------- | :--------------------------------------------- |
| **Static builds**      | Pure Go (`CGO_ENABLED=0`) unless CGO is justified     | Cross-platform Go without C toolchains         |
| **Verification**       | Official SDK or multi-maintainer, clean `govulncheck` | `golangci-lint` v2, `-race`, and 48h cooldown  |
| **Dependency hygiene** | Minimal transitive deps, no heavy ORMs                | Keep CLI/codegen tools out of runtime `go.mod` |

## Stdlib-First Decision Matrix

| Concern                  | Default (Stdlib First)                       | Proven External (When Earned)                                                                         | Avoid / Watch Out                        |
| :----------------------- | :------------------------------------------- | :---------------------------------------------------------------------------------------------------- | :--------------------------------------- |
| **CLI / Env**            | `os.Args` / `flag`                           | `urfave/cli/v3` (0 deps, `cli.EnvVars`)                                                               | Mixing `flag` + `caarlos0/env` + `cobra` |
| **Interactive TUI**      | `text/tabwriter` / line I/O                  | `charm.land/bubbletea/v2`, `lipgloss/v2`, `bubbles/v2`                                                | v1 `charmbracelet/*`, unguarded TTY      |
| **HTTP / API**           | `net/http` `ServeMux`                        | `danielgtaylor/huma/v2` (OpenAPI 3.1, RFC 9457)                                                       | `gin`, `echo`, `http.DefaultClient`      |
| **Web UI**               | `html/template`                              | `a-h/templ` + HTMX + Tailwind v4 (`embed.FS`)                                                         | `esbuild`/Node when hypermedia suffices  |
| **Desktop GUI**          | Local browser via GOTH                       | `wailsapp/wails/v3` (CGO, `AssetOptions.Handler`)                                                     | Global `wails3`, Node/Vite               |
| **JSON / JSONC / UUID**  | `encoding/json/v2`, `uuid`                   | `tailscale/hujson`, `google/jsonschema-go`, `jsonschema/v6`                                           | `github.com/google/uuid` on greenfield   |
| **Exact Decimal**        | `int64` minor units, `math/big.Rat`          | `cockroachdb/apd/v3` (IEEE-754 decimal, `Sqrt`, overflow traps)                                       | `float64` for money, silent overflow     |
| **YAML / TOML / MD**     | Stdlib text/bufio                            | `go.yaml.in/yaml/v4`, `pelletier/go-toml/v2`, `yuin/goldmark`                                         | `gopkg.in/yaml.v2`, `blackfriday`        |
| **Syntax / HTML**        | `html/template` escaping                     | `alecthomas/chroma/v2`, `golang.org/x/net/html`, `PuerkitoBio/goquery`                                | Unescaped raw HTML, stale `bluemonday`   |
| **Compression**          | `compress/gzip`                              | `andybalholm/brotli`, `klauspost/compress`                                                            | Reads without `io.LimitReader`           |
| **Sync / Retry / Cache** | `sync`, `time`                               | `x/sync/errgroup`, `x/time/rate`, `golang-lru/v2`, `cenkalti/backoff/v7`                              | Unbounded maps, linear no-jitter loops   |
| **CLI / Media**          | `os`, `image`, `time`                        | `golang.org/x/term`, `x/image`                                                                        | Heavy UI/image toolchains                |
| **SQL / Jobs**           | `database/sql` + explicit SQL                | `pgx/v5` + `sqlc`, `modernc.org/sqlite`, `goose/v3`, `river`                                          | `mattn/go-sqlite3`, `gorm`, open-core    |
| **Embedded OLAP**        | `duckdb` CLI, `parquet-go`                   | `duckdb/duckdb-go/v2` (CGO, Parquet/OLAP)                                                             | Archived `marcboeker/go-duckdb`          |
| **Logs / OTel**          | `log/slog`                                   | `go.opentelemetry.io/otel` + `otelhttp`                                                               | Global `zap.L()`, noisy PII              |
| **Policy / Rules**       | Stdlib Go predicates                         | `google/cel-go` (non-Turing-complete RBAC or guardrail expressions)                                   | `eval` or scripting runtimes on inputs   |
| **Auth / Crypto**        | `crypto/*`, `mldsa`, `CrossOriginProtection` | `go-oidc/v3`, `golang-jwt/jwt/v5`, `x/crypto/argon2`, `tink-crypto/tink-go` (KMS envelope encryption) | Hand-rolled crypto/JWT, static CSRF      |
| **Testing**              | `testing`, `synctest`, `httptest`, fuzzing   | `google/go-cmp`, `gotestsum`, `testcontainers-go`                                                     | `stretchr/testify` in public libraries   |
