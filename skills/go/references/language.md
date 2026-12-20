---
name: language
description: "Apply Go 1.27+ idioms: encoding/json/v2, stdlib uuid, new(expr), generic methods, os.Root, bounded exec, and go fix."
---

# Go 1.27+ Language Idioms

Use modern Go 1.26 and 1.27 standard features instead of legacy helpers or avoidable dependencies.

## Language & Stdlib

### Go 1.26 and 1.27 additions

- **`encoding/json/v2`**: Default JSON engine in Go 1.27 (`Marshal`, `Unmarshal`, `MarshalWrite`, `UnmarshalRead`); pick `omitzero` vs `omitempty` deliberately against the wire contract because they omit different values.
- **Stdlib `uuid`**: Use `import "uuid"` (`uuid.New()`, `uuid.NewV7()`, `uuid.Parse()`) per RFC 9562 instead of pulling `github.com/google/uuid` on greenfield Go 1.27+ modules.
- **`new(expr)`**: Construct pointers to initialized values directly (e.g., `new("hello")`, `new(42)`) instead of writing `ptr[T]` helper functions.
- **Generic methods, iterators, and type inference**: Attach type parameters directly to methods on concrete types when natural (interface methods still prohibit method type parameters), prefer `iter.Seq` / `strings.SplitSeq` and `slices`/`maps` helpers, and use promoted field selectors in composite literals.
- **Modernize with `go fix`**: Run `go fix -diff ./...` during upgrades to apply official stdlib modernizers cleanly alongside `golangci-lint`'s `modernize` analyzer.

```bash
go fix -diff ./...
```

### Safe I/O and subprocesses

- **Confine filesystem access with `os.Root`**: Open untrusted or workspace-relative directory trees via `os.OpenRoot(dir)` and `defer root.Close()` to block `..` traversal and symlink escapes at the OS boundary.
- **Read-only assets via `io/fs`**: Accept `fs.FS` in libraries and embed generated assets with `//go:embed`.
- **Atomic file writes**: Write to a temp file in the destination directory, `chmod` explicitly, `Sync()`, `Close()`, and `os.Rename()` (cleaning up the temp file on error) instead of overwriting in place.
- **Bounded subprocesses**: Always call `exec.CommandContext(ctx, bin, args...)` with separate argv elements (never `sh -c` with user input), bound stdout/stderr size, and never leak secrets through inherited `os.Environ()`.

### Errors and zero values

- **Sentinel and wrapped errors**: Declare package sentinels with `errors.New`, wrap context with `fmt.Errorf("doing x: %w", err)`, aggregate cleanups with `errors.Join`, and inspect with `errors.Is` and Go 1.26's generic `errors.AsType[T](err)` (matching `go fix`'s `errorsastype`).
- **Keep error checks tight**: Handle errors immediately on the line after the call, avoid bare `_` on I/O `Close` or `Write` calls that affect durability, and avoid panicking outside package-level `Must*` helpers.

## Documentation

- [Go 1.27 release notes](https://go.dev/doc/go1.27)
- [Go 1.26 release notes](https://go.dev/doc/go1.26)
- [encoding/json/v2](https://pkg.go.dev/encoding/json/v2)
- [os.Root](https://pkg.go.dev/os#Root)
- Companion guides: [craft](craft/GUIDE.md), [concurrency](concurrency.md), [security-and-auth](security-and-auth.md).
