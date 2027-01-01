---
name: craft
description: "Apply Go craft, modern stdlib (json/v2, uuid, os.Root, go fix), concurrency lifecycle, and library floor."
---

# Go Craft & Language Idioms

Write simple, fast, idiomatic Go that compiles into static binaries (`CGO_ENABLED=0`).

Apply [engineering/craft](../../engineering/references/craft.md) for shared readability, Tier A/B floors, and library maintenance standards.

## Structure and types

- **Flat domain layout**: Keep core types in the root package (or `internal/<domain>`), with thin entry points under `cmd/<slug>/main.go` and files near `~750` LOC.
- **No speculative layering**: Skip `pkg/`, empty `interfaces/`, and DI containers, accepting narrow consumer interfaces at I/O boundaries and returning concrete structs.
- **Avoid untyped maps**: Use typed structs with `jsontext.Value` or `yaml.Node` for known schemas, avoiding `map[K]any`, `[]any`, and `reflect`.
- **Zero-value and validated types**: Prefer useful zero values, or hide fields behind a validating `New*` constructor and plain `Config`/`Options` structs.
- **No stutter or panics**: Omit package/type words from names and pass `ctx` first (never in structs).
- **Sealed variants**: Annotate sealed variant interfaces with `//sumtype:decl` for `gochecksumtype`.

## Modern stdlib and safe I/O

Honor the target repo's `go.mod` version (using Go 1.27+ APIs such as `encoding/json/v2` and stdlib `uuid` on greenfield or Go 1.27+ repos only):

- **`encoding/json/v2` (Go 1.27+)**: Default JSON engine (`Marshal`, `Unmarshal`, `MarshalWrite`, `UnmarshalRead`).
- **JSON v2 semantics**: Nil slices/maps encode as `[]`/`{}`, keys match case-sensitively, and `time.Duration` needs explicit formatting.
- **JSON v2 options**: Pass `json.Deterministic(true)`, `jsontext.ReorderRawObjects(true)`, `json.RejectUnknownMembers(true)`, or `json.WithUnmarshalers(...)` for single-pass strict validation alongside `json:",embed"` `map[string]jsontext.Value` pass-through fields.
- **JSON v2 tags**: Pick `omitzero` for zero-value structs/booleans and `omitempty` for empty collections.
- **Stdlib `uuid` and `new(expr)`**: Use `import "uuid"` (Go 1.27+, RFC 9562) over `github.com/google/uuid`, and `new("x")` (Go 1.26+) instead of `ptr[T]` helpers.
- **Generics and iterators**: Attach type params to concrete methods (interfaces forbid them), using `iter.Seq`, `strings.SplitSeq`, and `slices`/`maps`.
- **Modernize with `go fix`**: Preview stdlib modernizers during upgrades with `go fix -diff ./...` alongside `modernize` in lint.
- **Confine filesystem (`os.Root`)**: Open workspace trees via `os.OpenRoot(dir)` and `defer root.Close()` to block traversal, symlink escapes, and `gosec` `G304` noise.
- **Atomic writes and `io/fs`**: Write temp file, `chmod`, `Sync()`, `Close()`, and rename inside the root (removing on error), using `fs.FS` and `//go:embed` for assets.
- **Bounded subprocesses**: Call `exec.CommandContext(ctx, bin, args...)` with separate argv, cap stdout/stderr, and filter secrets out of `os.Environ()`.
- **Stdlib proxy resolution**: Wrap `http.ProxyFromEnvironment` with credential redaction and an injectable `proxyFn` test hook instead of reimplementing `HTTP_PROXY`/`NO_PROXY` env parsing.

## Concurrency and lifecycle

- **Structured fan-out (`errgroup`)**: Use `errgroup.WithContext(ctx)` with `g.SetLimit(n)` to bound concurrency, cancel siblings on error, and wait.
- **Concurrency limits**: Size `g.SetLimit(n)` to `runtime.GOMAXPROCS(0)` for CPU work or `8` to `32` for I/O work.
- **Plain `sync.WaitGroup`**: Use `wg.Go(func() { ... })` when no error is returned so zero goroutines outlive their owner.
- **Synchronization and memory**: Deduplicate refreshes with `x/sync/singleflight`, never hold a mutex across I/O, and set `GOMEMLIMIT` near ~80-85% of container RAM.
- **Channels and deadlines**: Use unbuffered or small bounded channels, check `ctx.Done()` in blocking `select`, and `defer cancel()` on `context.WithTimeout`.
- **Shutdown signals**: Wrap servers and workers with `signal.NotifyContext(..., os.Interrupt, syscall.SIGTERM)` and `defer stop()` (use [cli](cli.md) for `130`/`143`).

## Errors and library hygiene

- **Clean error wrapping**: Keep errors lowercase without punctuation, wrapping via `fmt.Errorf("doing x: %w", err)`, using `errors.New` and `errors.Join` for cleanups.
- **Inspect with generics**: Check errors via `errors.Is` and `errors.AsType[T](err)`, never exact string matching across packages.
- **Public API lifecycle**: Keep `init()` side-effect-free, document via `doc.go`, check breaks with `golang.org/x/exp/cmd/apidiff`, and add `/v2` on breaking majors.

## Stdlib-first decision matrix

Keep one canonical pure-Go (`CGO_ENABLED=0`, clean `govulncheck`) library per concern composing over `http.Handler`, `io.Reader`, `fs.FS`, `database/sql`, and `log/slog`:

| Concern                  | Default (Stdlib First)                      | Proven External (When Earned)                                      | Avoid / Watch Out                         |
| :----------------------- | :------------------------------------------ | :----------------------------------------------------------------- | :---------------------------------------- |
| **CLI / Env**            | `os.Args`, `flag`, `os.LookupEnv`           | `urfave/cli/v3` (0 deps, `cli.EnvVars`)                            | Mixing `flag` + `caarlos0/env`            |
| **HTTP / API**           | `net/http` (`ServeMux`, small REST clients) | `danielgtaylor/huma/v2` (OpenAPI 3.1, RFC 9457)                    | `gin`, `echo`, vendor SDK for 1-2 calls   |
| **Web UI**               | `html/template`, GOTH                       | `a-h/templ` + vendored HTMX + standalone Tailwind                  | Node/Vite when hypermedia suffices        |
| **JSON / Schema / UUID** | `encoding/json/v2`, `uuid` (Go 1.27+)       | `tailscale/hujson`, `google/jsonschema-go`                         | Legacy `json` v1 / `google/uuid` on 1.27+ |
| **YAML / TOML / MD**     | Stdlib text/bufio                           | `go.yaml.in/yaml/v4`, `pelletier/go-toml/v2`, `goldmark`           | `gopkg.in/yaml.v2`, `blackfriday`         |
| **Sync / Rate**          | `sync`, `time`, stdlib jittered retry       | `x/sync/errgroup`, `x/sync/singleflight`, `x/time/rate`            | Unbounded maps or goroutines              |
| **SQL / Jobs**           | `database/sql` + explicit SQL               | `pgx/v5` + `sqlc`, `modernc.org/sqlite`, `goose/v3`, `river`       | `mattn/go-sqlite3`, `gorm`, open-core     |
| **Logs / OTel**          | `log/slog`                                  | `go.opentelemetry.io/otel` + `otelhttp`                            | Global `zap.L()`, noisy PII               |
| **Auth / Crypto**        | `crypto/*`, `crypto/hkdf`, `crypto/pbkdf2`  | `coreos/go-oidc/v3`, `golang-jwt/jwt/v5`, `x/crypto/argon2`        | Hand-rolled crypto, raw SHA passwords     |
| **AI / MCP**             | `net/http` for simple calls                 | `google.golang.org/genai`, `adk/v2`, `modelcontextprotocol/go-sdk` | Unbounded agent loops                     |
| **Testing**              | `testing`, `synctest`, `httptest`, `slices` | `google/go-cmp` (`_test.go`), `testcontainers-go`                  | `testify` or test deps in public libs     |
