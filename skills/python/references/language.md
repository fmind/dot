---
name: language
description: "Apply modern Python idioms, strict ty typing, exception chaining, subprocess bounds, and atomic file I/O."
---

# Python Language, Typing, & Boundaries

Modern Python idioms and runtime safety boundaries. See [craft](craft.md) for style, [foundation](foundation/GUIDE.md) for tooling and `requires-python`, and [async](async.md) for concurrency.

## Strict Typing (`ty`)

- **Narrow inputs**: Accept `Sequence[T]`, `Mapping[K, V]`, `Iterable[T]`, or small `Protocol` interfaces over `list` or `dict`.
- **Modern types**: Use PEP 695 generics and `type` aliases, `@dataclass(slots=True, frozen=True)` with `frozendict`, `@override`, and `assert_never(...)`.
- Prefer `TypeIs[T]` over `TypeGuard`.
- **Context and deprecations**: Type `@contextmanager` as `-> Generator[T]` for `ty`, and mark retiring APIs with `@warnings.deprecated(...)`.
- **No escapes**: Avoid `Any`, `cast()`, and blanket ignores, ship `py.typed`, and validate wire data with [pydantic](pydantic.md).

## Modern Python Idioms

### Modern stdlib and syntax

- **Immutables and sentinels**: Use `frozendict` (PEP 814) over `MappingProxyType`, and `MISSING = sentinel("MISSING")` (PEP 661) typed as `int | MISSING`.
- **Unpacking and typing**: Use PEP 798 comprehension unpacking (`[*c for c in cs]`, `{**d for d in ds}`), PEP 728 `TypedDict(extra_items=...)`, and PEP 747 `TypeForm`.
- **UTF-8 default (PEP 686)**: Current Python defaults to UTF-8, while older repos still need explicit `encoding="utf-8"`.
- **Lazy imports (PEP 810)**: Use `lazy import mod` only for heavy deps or cold CLI branches, avoiding stdlib or eager `__init__` deps.
- Prefer `lazy import mod` over `from` when monkeypatching, and keep `__lazy_modules__` on older minors.

### Compatibility and free-threading

- **Drop future imports**: Omit `from __future__ import annotations` on modern Python since PEP 649 fixes closure-scoped DI.
- **Stdlib additions**: Use `compression.zstd`, `InterpreterPoolExecutor`, bracketless `except ValueError, KeyError:`, and PEP 750 `t"..."` templates.
- **Free-threading (`t` builds)**: Keep default GIL builds until native deps (`cryptography`, `psycopg-binary`, `grpcio`) ship free-threaded wheels.
- Check `sys._is_gil_enabled()` and remove shared mutable globals before opting in.

## Exceptions, Subprocesses, & Filesystem I/O

### Exceptions and resources

- **Chain and cancel**: Raise `TypeError` on invalid types (`TRY004`) and chain `from err` (`from None` only to hide internals).
- Never swallow `CancelledError` or `KeyboardInterrupt`.
- **No runtime `assert`**: Never use `assert` for validation since `python -O` strips it.
- **Resources**: Use `pathlib.Path`, `zip(..., strict=True)`, `datetime.now(UTC)` (`DTZ`), `contextlib.closing(sqlite3.connect(...))`, and `ExitStack`.

### Subprocesses and filesystem I/O

- **Simple subprocesses**: Call `subprocess.run([...], check=True, timeout=..., stdin=subprocess.DEVNULL)` with list argv and never `shell=True` on untrusted input.
- **Process groups**: Use `Popen(..., start_new_session=True)` with `os.killpg` `SIGTERM` then `SIGKILL` on timeout or `BaseException`.
- **Pipe safety**: Cap `stderr` reads, close `stdout` on early return, and signal the group instead of closing pipes from timers.
- **Bounded HTTP reads**: After `len(body) > limit` on `HTTPResponse.read(limit + 1)`, check `isinstance(rem := getattr(resp, "length", None), int) and rem > 0`.
- Bypass raw `HTTPSConnection` when `getproxies()` is non-empty.
- **Atomic writes**: Refuse `path.is_symlink()`, write via `0600` same-dir `mkstemp`, `fchmod`, `fsync`, `os.replace`, parent fsync, and unlink on `BaseException`.
- **Path trust**: Verify `resolved.is_relative_to(allowed_root)` and `resolved != allowed_root`, walking symlink hops and re-statting the leaf.
