---
name: craft
description: "Apply maintainable Go craft, stdlib-first library floors, flat package layout, and explicit error boundaries."
---

# Go Craft & Library Standards

Write simple, fast, idiomatic Go that humans and agents read cleanly and compile into static binaries (`CGO_ENABLED=0`).

Apply [engineering/craft](../../../engineering/references/craft.md) for shared readability, token-efficiency, Tier A/B floor, and library maintenance standards.

## Core Principles

### Structure and boundaries

- **Flat domain layout**: Put core types and domain logic in the root package (or `internal/<domain>` once it grows), and keep entry points thin under `cmd/<slug>/main.go`.
- **No speculative layering**: Skip `pkg/`, empty `interfaces/`, and DI containers, accepting small consumer-side interfaces at real I/O boundaries and returning concrete structs.
- **Avoid untyped `map[K]any` and `map[K]interface{}`**: Use typed structs with `jsontext.Value` or `yaml.Node` for known schemas, avoiding named map aliases.
- **Allow dynamic maps rarely**: Mark only schema-less boundaries with `//allow:dynamic-map <reason>` (enforced by `dot check repo`).
- **Zero-value usability**: Design structs with useful zero values when valid, and otherwise keep fields unexported behind a validating `New*` constructor so invalid states cannot exist.
- **Closed sum types (`//sumtype:decl`)**: Annotate sealed domain-variant interfaces with `//sumtype:decl` so `gochecksumtype` enforces exhaustive type switches at lint time.
- **Options structs before functional options**: Prefer plain `Config` or `Options` structs with usable zero values over variadic functional options unless extensible hooks earn them.
- **Secure by Construction**: Favor typed safe primitives (`os.Root`, `templ`, `sqlc`, domain types) over raw string interpolation instead of adopting heavy frameworks like `go-safeweb`.
- **Cohesive files**: Keep files around 750 LOC or split by responsibility, mirror `<file>.go` with `<file>_test.go`, and keep receiver types consistent across a type.

### Errors, naming, and docs

- **No stutter in naming**: Omit package, receiver, and type names from identifiers (`yamlconfig.Parse`, not `ParseYAMLConfig`).
- **Context first**: Pass `ctx context.Context` as parameter one (never in structs).
- **Clean error strings**: Keep error strings lowercase without trailing punctuation, and never assert on exact error strings across package boundaries.
- **Explicit error wrapping**: Return `fmt.Errorf("doing x: %w", err)` or `errors.New(...)` without panic control flow, and inspect via `errors.Is` and `errors.AsType[T](err)`.
- **Two-boundary logging**: Return safe redacted errors externally (RFC 9457 on HTTP or crisp stderr hints on CLIs), and log structured `log/slog` records internally with zero secrets or PII.
- **Token-efficient Go**: Keep packages flat, write crisp one-line Godocs, prefer compact table tests, and return errors directly without ceremonial wrappers.

### Library maintenance

- **Keep libraries pure**: Keep `init()` side-effect-free, and keep dev tools out of runtime `go.mod` requires.
- **Document public APIs**: Ship `doc.go` with `[Type.Method]` doc links, preview with `go doc -http`, and mark retirements with `// Deprecated: Use X instead.`.
- **Manage breaking changes**: Check API diffs with `golang.org/x/exp/cmd/apidiff` and add `/v2` module suffixes for breaking majors.

## Progressive Guides

- **Library adoption floor**: Check stdlib first, then require Tier A or Tier B criteria in [library-floor](library-floor.md).
- **Golden idioms**: Review Before/After pairs in [examples](examples.md).

## Documentation

- [Effective Go](https://go.dev/doc/effective_go)
- [Google Go Style Guide](https://google.github.io/styleguide/go/)
- [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments)
- [engineering/craft](../../../engineering/references/craft.md)
- [language](../language.md)
- [foundation](../foundation/GUIDE.md)
- [testing](../testing/GUIDE.md)
- [observability](../observability.md)
