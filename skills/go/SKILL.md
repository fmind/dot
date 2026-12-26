---
name: go
description: "Go packages, CLIs, ServeMux/Huma APIs, GOTH UIs, MCP/ADK, databases, testing, releases: golangci-lint v2, gotestsum, GoReleaser."
---

# Go Engineering

Build lean, static, idiomatic Go libraries, CLIs, APIs, hypermedia web UIs, MCP servers, and ADK agents using stdlib first and proven packages clearing the adoption floor.

## Routing

### Loading guides

- **Routine work**: Skip loading guides for small bugfixes or plain stdlib edits, while still honoring the stack defaults below.
- **New services or strict contracts**: Load only the needed guides below (`craft`, `foundation`, `language`, `testing`, plus the matching domain guide).

### Stack defaults

- **Modern stdlib**: Prefer `encoding/json/v2`, stdlib `uuid`, `math/rand/v2`, `new(expr)`, `iter.Seq`, `os.Root`, and `go fix` per [language](references/language.md) over legacy `encoding/json` or `google/uuid`.
- **CLI and config**: Use [cli](references/cli/GUIDE.md) with `urfave/cli/v3` and `Sources: cli.EnvVars(...)` for zero-transitive-dep entrypoints.
- **Web and APIs**: Use [http-api](references/http-api/GUIDE.md) (`ServeMux`, adding `huma/v2` via `humago` for OpenAPI 3.1/RFC 9457) for JSON APIs and [web-ui](references/web-ui/GUIDE.md) (stripped-down GOTH) for server-rendered UIs.
- **Persistence and SQLite**: Use `pgx/v5`, `sqlc`, `goose/v3`, and `river` for Postgres, or `modernc.org/sqlite` for CGO-free SQLite.
- **Testing and releases**: Use stdlib `testing` and `go-cmp` via `gotestsum`, and ship via [release](references/release/GUIDE.md) with GoReleaser v2 and `ko`.
- **Docs and API reference**: Keep simple repos on `README.md` plus `pkg.go.dev` (`doc.go` and runnable `Example` tests per [craft](references/craft/GUIDE.md)), growing into plain `docs/*.md` and avoiding Zensical by default.

## Task guides

<!-- guides:start -->

- [api-client](references/api-client.md): Build hardened Go net/http clients with explicit transport timeouts, bounded reads, retries, pagination, and httptest mocks.
- [cli](references/cli/GUIDE.md): Build Go CLIs and unified server/MCP entrypoints with urfave/cli/v3, env sources, exit contracts, and optional Charm v2 TUIs.
- [concurrency](references/concurrency.md): Build safe Go concurrency with context propagation, errgroup, signal.NotifyContext drain, testing/synctest, and leak checks.
- [craft](references/craft/GUIDE.md): Apply maintainable Go craft, stdlib-first library floors, flat package layout, and explicit error boundaries.
- [database-and-jobs](references/database-and-jobs.md): Configure Go persistence and jobs: pgx/v5, sqlc, CGO-free modernc.org/sqlite, opt-in duckdb-go/v2, pressly/goose/v3, river, and Cloud Tasks.
- [foundation](references/foundation/GUIDE.md): Configure Go module layout, mise tasks, golangci-lint v2, Lefthook, govulncheck, and project scaffolding.
- [http-api](references/http-api/GUIDE.md): Build Go HTTP APIs with net/http ServeMux, huma/v2 (humago) OpenAPI 3.1/RFC 9457, root urfave/cli/v3 wiring, and graceful drain.
- [language](references/language.md): Apply modern Go idioms: encoding/json/v2, stdlib uuid, new(expr), generic methods, os.Root, bounded exec, and go fix.
- [observability](references/observability.md): Instrument Go services with log/slog (text dev, JSON prod) and opt-in OpenTelemetry OTLP tracing via otelhttp.
- [performance](references/performance.md): Profile and benchmark Go code with testing.B Loop, benchstat, pprof (including goroutineleak), FlightRecorder, and oha.
- [release](references/release/GUIDE.md): Release Go binaries and modules with GoReleaser v2 (CGO_ENABLED=0, checksums, actions/attest), ko images, and SemVer tags.
- [security-and-auth](references/security-and-auth.md): Harden Go services with CrossOriginProtection, os.Root, crypto/mldsa, Argon2id, go-oidc, JWT v5, HMAC, and govulncheck.
- [testing](references/testing/GUIDE.md): Write Go tests with testing stdlib, go-cmp, gotestsum, -race, testing/synctest, fuzzing, and black-box acceptance suites.
- [web-ui](references/web-ui/GUIDE.md): Build server-rendered Go web UIs with stripped-down GOTH (templ, vendored HTMX, Tailwind v4, embed.FS, zero custom JS).

<!-- guides:end -->

## Documentation

- [engineering](../engineering/SKILL.md)
- [python](../python/SKILL.md)
- [agent-frameworks](../agent-frameworks/SKILL.md)
- [infra/containerize](../infra/references/containerize/GUIDE.md)
- [github/ci-cd](../github/references/ci-cd/GUIDE.md)
- [mise](../mise/SKILL.md)
