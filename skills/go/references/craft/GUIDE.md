---
name: craft
description: "Apply maintainable Go 1.27+ craft, stdlib-first library floors, flat package layout, and explicit error boundaries."
---

# Go Craft & Library Standards

Write simple, fast, idiomatic Go 1.27+ that humans and agents read cleanly and compile into static binaries (`CGO_ENABLED=0`).

Apply [engineering/craft](../../../engineering/references/craft.md) for shared readability, token-efficiency, Tier A/B floor, and library maintenance standards.

## Core Principles

### Structure and boundaries

- **Flat domain layout**: Put core types and domain logic in the root package (or cohesive `internal/<domain>` packages once it grows), and keep entry points thin under `cmd/<slug>/main.go`.
- **No speculative layering**: Skip `pkg/`, empty `interfaces/`, and DI containers; accept small consumer-side interfaces at real I/O boundaries and return concrete structs.
- **Zero-value usability**: Design structs so the zero value works sensibly where possible (`sync.Mutex`, `bytes.Buffer`).
- **Cohesive files**: Keep files around `~750` LOC or split by responsibility, mirror `<file>.go` with `<file>_test.go` (`package <pkg>_test` for public behavior), and keep receiver types consistent across every method of a type.

### Errors, naming, and docs

- **Explicit error wrapping**: Return errors with `fmt.Errorf("doing x: %w", err)` or `errors.New(...)` (no panic control flow), and inspect via `errors.Is` and `errors.AsType[T](err)`.
- **Two-boundary logging**: Return safe redacted errors externally (RFC 9457 `application/problem+json` on HTTP or crisp stderr hints on CLIs), and log structured `log/slog` records internally with zero secrets or PII (on public libraries, consider `forbidigo` to block `fmt.Print`, `os.Stdout`, `os.Stderr`, `os.Exit`, `log.*`, and `slog.Default`).
- **Token-efficient Go**: Keep packages flat, write crisp one-line Godocs omitting obvious parameter and return repetition, prefer compact table tests, and return `errors.New` or `fmt.Errorf("%w")` directly without ceremonial wrappers.
- **Go library maintenance**: Keep `init()` side-effect-free, uncomment the `forbidigo` block in `.golangci.yml` (excluding `cmd/` and `_test.go`) to block `fmt.Print`, `os.Stdout`, `os.Stderr`, `os.Exit`, `log.*`, and `slog.Default`, document packages with `doc.go` and `[Type.Method]` doc links (preview with `go doc -http`), mark retirements with `// Deprecated: Use X instead.`, check breaks via `golang.org/x/exp/cmd/apidiff`, use `/v2` module suffixes for breaking majors, and keep dev tools out of runtime `go.mod`.

## Library Adoption Floor

Check stdlib first, then require any dependency to clear the Tier A (production) or Tier B (dev/test) bar in [library-floor](references/library-floor.md).

## Progressive Guides

- **Library floor & decision matrix**: [library-floor](references/library-floor.md)
- **Golden idioms** (Before/After pairs): [examples](references/examples.md)

## Documentation

- [Effective Go](https://go.dev/doc/effective_go)
- [Google Go Style Guide](https://google.github.io/styleguide/go/)
- [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments)
- Companion guides: [engineering/craft](../../../engineering/references/craft.md), [language](../language.md), [foundation](../foundation/GUIDE.md), [testing](../testing/GUIDE.md), [observability](../observability.md).
