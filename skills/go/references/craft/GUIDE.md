---
name: craft
description: "Apply maintainable Go craft, modern stdlib idioms (json/v2, uuid, os.Root, go fix), flat layout, and error boundaries."
---

# Go Craft & Language Idioms

Write simple, fast, idiomatic Go that compiles into static binaries (`CGO_ENABLED=0`).

Apply [engineering/craft](../../../engineering/references/craft.md) for shared readability, token-efficiency, Tier A/B floors, and library maintenance standards.

## Structure and Types

- **Flat domain layout**: Keep core types in the root package (or `internal/<domain>`), with thin entry points under `cmd/<slug>/main.go` and files near `~750` LOC.
- **No speculative layering**: Skip `pkg/`, empty `interfaces/`, and DI containers, accepting narrow consumer interfaces at I/O boundaries and returning concrete structs.
- **Avoid untyped maps**: Use typed structs with `jsontext.Value` or `yaml.Node` for known schemas, avoiding `map[K]any`, `map[K]interface{}`, and named map aliases.
- **Prefer concrete types**: Avoid `[]any`, `any` fields, and `reflect` on known schemas, reserving `any` for generics or formatters and `reflect` for generic utilities.
- **Allow dynamic maps rarely**: Mark only schema-less map boundaries with `//allow:dynamic-map <reason>` (enforced by `dot check repo`).
- **Zero-value and validated types**: Prefer useful zero values, or hide fields behind a validating `New*` constructor and plain `Config`/`Options` structs.
- **No stutter or panics**: Omit package/type words from names, pass `ctx` first (never in structs), and mark retirements `// Deprecated: Use X instead.`.
- **Closed sum types (`//sumtype:decl`)**: Annotate sealed variant interfaces so `gochecksumtype` enforces exhaustive type switches at lint time.

```go
//sumtype:decl
type Event interface{ isEvent() }

type StartEvent struct{}
type StopEvent struct{}

func (StartEvent) isEvent() {}
func (StopEvent) isEvent()  {}
```

## Modern Stdlib and Safe I/O

- **`encoding/json/v2`**: Default JSON engine (`Marshal`, `Unmarshal`, `MarshalWrite`, `UnmarshalRead`). Pick `omitzero` vs `omitempty` deliberately for typed structs.
- **Stdlib `uuid` and `new(expr)`**: Use `import "uuid"` (RFC 9562) over `github.com/google/uuid`, and `new("x")` instead of `ptr[T]` helpers.
- **Generics and iterators**: Attach type params to concrete methods (interfaces forbid them), using `iter.Seq`, `strings.SplitSeq`, and `slices`/`maps`.
- **Modernize with `go fix`**: Preview stdlib modernizers during upgrades with `go fix -diff ./...` alongside `modernize` in lint.
- **Confine filesystem (`os.Root`)**: Open untrusted or workspace trees via `os.OpenRoot(dir)` and `defer root.Close()` to block `..` traversal and symlink escapes.
- **Atomic writes and `io/fs`**: Write temp file, `chmod`, `Sync()`, `Close()`, and rename inside the root (removing on error), using `fs.FS` and `//go:embed` for assets.
- **Bounded subprocesses**: Call `exec.CommandContext(ctx, bin, args...)` with separate argv, cap stdout/stderr, and filter secrets out of `os.Environ()`.

## Errors and Library Hygiene

- **Clean error wrapping**: Keep errors lowercase without punctuation, wrapping via `fmt.Errorf("doing x: %w", err)`, using `errors.New` and `errors.Join` for cleanups.
- **Inspect with generics**: Check errors via `errors.Is` and `errors.AsType[T](err)` (matching `go fix`'s `errorsastype`), never exact string matching across packages.
- **Pure libraries**: Keep `init()` side-effect-free and dev tools out of runtime `go.mod`.
- **Public API lifecycle**: Document via `doc.go`, check breaks with `golang.org/x/exp/cmd/apidiff`, and add `/v2` on breaking majors.

## References

- [library-floor](library-floor.md): Go-specific Tier A/B floor and canonical stdlib-first package matrix.
