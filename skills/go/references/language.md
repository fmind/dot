---
name: language
description: "Apply modern Go idioms: encoding/json/v2, stdlib uuid, new(expr), generic methods, os.Root, bounded exec, and go fix."
---

# Go Language Idioms

Use modern Go standard library features instead of legacy helpers or avoidable dependencies.

## Language & Stdlib

### Modern stdlib additions

- **`encoding/json/v2`**: Default JSON engine (`Marshal`, `Unmarshal`, `MarshalWrite`, `UnmarshalRead`), choosing `omitzero` vs `omitempty` deliberately against the wire contract.
- **Stdlib `uuid`**: Use `import "uuid"` (`uuid.New()`, `uuid.NewV7()`, `uuid.Parse()`) per RFC 9562 instead of `github.com/google/uuid` on greenfield modules.
- **`new(expr)`**: Construct pointers to initialized values directly (such as `new("hello")` or `new(42)`) instead of writing `ptr[T]` helpers.
- **Generic methods and promoted selectors**: Attach type parameters directly to methods on concrete types when natural (interface methods still forbid them) and use promoted field selectors in composite literals.
- **Iterators and collection helpers**: Prefer `iter.Seq`, `strings.SplitSeq`, and `slices`/`maps` helpers over manual slice allocation loops.

### Modernize with `go fix`

- Apply official stdlib modernizers during upgrades alongside golangci-lint's `modernize` analyzer.

```bash
go fix -diff ./...
```

### Safe I/O and subprocesses

- **Confine filesystem access with `os.Root`**: Open untrusted or workspace-relative trees with `os.OpenRoot(dir)` and `defer root.Close()` to block `..` traversal and symlink escapes.
- **Root-relative operations**: Pass relative paths only inside the root, handle symlinked workspace roots explicitly, and fail closed on escaping symlinks.
- **Atomic writes inside root**: Perform temp-file write plus rename inside the root to prevent TOCTOU races.
- **Read-only assets via `io/fs`**: Accept `fs.FS` in libraries and embed generated assets with `//go:embed`.
- **Atomic file writes**: Write to a temp file in the destination directory, `chmod`, `Sync()`, `Close()`, and `os.Rename()` (removing the temp file on error).
- **Bounded subprocesses**: Always call `exec.CommandContext(ctx, bin, args...)` with separate argv elements, bound stdout/stderr size, and never leak secrets through `os.Environ()`.

### Errors and zero values

- **Sentinel and wrapped errors**: Declare sentinels with `errors.New`, wrap context with `fmt.Errorf("doing x: %w", err)`, and aggregate cleanups with `errors.Join`.
- **Type and sentinel inspection**: Inspect errors with `errors.Is` and generic `errors.AsType[T](err)` matching `go fix`'s `errorsastype`.
- **Tight error checks**: Handle errors immediately, avoid bare `_` on durable `Close` or `Write` calls, and avoid panicking outside package-level `Must*` helpers.

## Documentation

- [Go release notes](https://go.dev/doc/devel/release)
- [encoding/json/v2](https://pkg.go.dev/encoding/json/v2)
- [os.Root](https://pkg.go.dev/os#Root)
- [craft](craft/GUIDE.md)
- [concurrency](concurrency.md)
- [security-and-auth](security-and-auth.md)
