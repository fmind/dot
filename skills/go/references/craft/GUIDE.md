---
name: craft
description: "Go craft, modern stdlib (json/v2, uuid, os.Root, go fix), concurrency lifecycle, and library floor."
---

# Go Craft & Language Idioms

Write simple, fast, idiomatic Go that compiles into static binaries (`CGO_ENABLED=0`).

Apply [engineering/craft](../../../engineering/references/craft.md) for shared structure, Tier A/B floors, and library maintenance standards.

## Structure and Types

- **Flat domain layout**: Keep core types in the root package (or `internal/<domain>`), with thin entry points under `cmd/<slug>/main.go` and files near `~750` LOC.
- **No speculative layering**: Skip `pkg/`, empty `interfaces/`, and DI containers, accepting narrow consumer interfaces at I/O boundaries and returning concrete structs.
- **Avoid untyped maps**: Use typed structs with `jsontext.Value` or `yaml.Node` for known schemas, avoiding `map[K]any`, `[]any`, and `reflect`.
- **Zero-value and validated types**: Prefer useful zero values, or hide fields behind a validating `New*` constructor and plain `Config`/`Options` structs.
- **No stutter or panics**: Omit package/type words from names and pass `ctx` first (never in structs).
- **Sealed variants**: Annotate sealed variant interfaces with `//sumtype:decl` for `gochecksumtype`.

## Modern Stdlib and Safe I/O

- **`encoding/json/v2`**: Default JSON engine (`Marshal`, `Unmarshal`, `MarshalWrite`, `UnmarshalRead`).
- **JSON v2 semantics**: Nil slices/maps encode as `[]`/`{}`, keys match case-sensitively, and `time.Duration` needs explicit formatting.
- **JSON v2 options**: Pass `json.Deterministic(true)` or `json.RejectUnknownMembers(true)` as needed.
- **JSON v2 tags**: Pick `omitzero` for zero-value structs/booleans and `omitempty` for empty collections.
- **Stdlib `uuid` and `new(expr)`**: Use `import "uuid"` (RFC 9562) over `github.com/google/uuid`, and `new("x")` instead of `ptr[T]` helpers.
- **Generics and iterators**: Attach type params to concrete methods (interfaces forbid them), using `iter.Seq`, `strings.SplitSeq`, and `slices`/`maps`.
- **Modernize with `go fix`**: Preview stdlib modernizers during upgrades with `go fix -diff ./...` alongside `modernize` in lint.
- **Confine filesystem (`os.Root`)**: Open workspace trees via `os.OpenRoot(dir)` and `defer root.Close()` to block traversal, symlink escapes, and `gosec` `G304` noise.
- **Atomic writes and `io/fs`**: Write temp file, `chmod`, `Sync()`, `Close()`, and rename inside the root (removing on error), using `fs.FS` and `//go:embed` for assets.
- **Bounded subprocesses**: Call `exec.CommandContext(ctx, bin, args...)` with separate argv, cap stdout/stderr, and filter secrets out of `os.Environ()`.

## Concurrency and Lifecycle

- **Structured fan-out (`errgroup`)**: Use `errgroup.WithContext(ctx)` with `g.SetLimit(n)` to bound concurrency, cancel siblings on error, and wait.
- **Concurrency limits**: Size `g.SetLimit(n)` to `runtime.GOMAXPROCS(0)` for CPU work or `8` to `32` for I/O work.
- **Plain `sync.WaitGroup`**: Use `wg.Go(func() { ... })` when no error is returned so zero goroutines outlive their owner.
- **Synchronization and memory**: Deduplicate refreshes with `x/sync/singleflight`, never hold a mutex across I/O, and set `GOMEMLIMIT` near ~80-85% of container RAM.
- **Channels and deadlines**: Use unbuffered or small bounded channels, check `ctx.Done()` in blocking `select`, and `defer cancel()` on `context.WithTimeout`.
- **Shutdown signals**: Wrap servers and workers with `signal.NotifyContext(..., os.Interrupt, syscall.SIGTERM)` and `defer stop()` (use [cli](../cli.md) for `130`/`143`).

## Errors and Library Hygiene

- **Clean error wrapping**: Keep errors lowercase without punctuation, wrapping via `fmt.Errorf("doing x: %w", err)`, using `errors.New` and `errors.Join` for cleanups.
- **Inspect with generics**: Check errors via `errors.Is` and `errors.AsType[T](err)`, never exact string matching across packages.
- **Public API lifecycle**: Keep `init()` side-effect-free, document via `doc.go`, check breaks with `golang.org/x/exp/cmd/apidiff`, and add `/v2` on breaking majors.

## References

- [library-floor](library-floor.md): Go-specific Tier A/B floor and canonical stdlib-first package matrix.
