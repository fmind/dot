---
name: language
description: "Apply modern Python idioms, strict ty typing, exception chaining, subprocess bounds, and atomic file I/O."
---

# Python Language, Typing, & Boundaries

High-impact modern Python idioms and runtime safety boundaries.

See [craft](craft/GUIDE.md) for style, [foundation](foundation/GUIDE.md) for tooling, and [async](async.md) for concurrency.

## Strict Typing (`ty`)

- **Narrow inputs**: Accept `Sequence[T]`, `Mapping[K, V]`, `Iterable[T]`, or small `Protocol` interfaces over `list` or `dict`.
- **Modern types**: Use PEP 695 generics and `type` aliases, `@dataclass(slots=True, frozen=True)` with `frozendict`, `@override`, `assert_never(...)`, and `TypeIs[T]` over `TypeGuard`.
- **Context and deprecations**: Type `@contextmanager` as `-> Generator[T]` for ty and mark retiring APIs with `@warnings.deprecated(...)`.
- **No escapes**: Avoid `Any`, `cast()`, and blanket ignores, ship `py.typed`, and validate wire data with [pydantic](pydantic.md).

## Modern Python Idioms

Default `requires-python` to the current Python minor in `mise.toml`, using `n - 1` only for public PyPI libraries needing broader consumers.

### Modern stdlib and syntax

- **Immutables and sentinels**: Use `frozendict` (PEP 814) over `MappingProxyType`, and `MISSING = sentinel("MISSING")` (PEP 661) typed as `int | MISSING`.
- **Unpacking and typing**: Use PEP 798 comprehension unpacking (`[*c for c in cs]`, `{**d for d in ds}`), PEP 728 `TypedDict(extra_items=...)`, and PEP 747 `TypeForm`.
- **UTF-8 default (PEP 686)**: Current Python defaults to UTF-8, while older repos still need explicit `encoding="utf-8"`.
- **Lazy imports (PEP 810)**: Use `lazy import mod` only for heavy deps or cold CLI branches, avoiding stdlib or eager `__init__` deps.
- **Lazy caveats**: Prefer `lazy import mod` over `from` when monkeypatching, keep `__lazy_modules__` for older repos, and see [script](script/GUIDE.md#python-syntax-and-repo-layout) for PEP 723 Ruff flags.

### Compatibility and free-threading

- **Drop future imports**: Omit `from __future__ import annotations` on modern Python since PEP 649 fixes closure-scoped DI.
- **Stdlib additions**: Use `compression.zstd`, `InterpreterPoolExecutor`, bracketless `except ValueError, KeyError:`, and PEP 750 `t"..."` templates.
- **Free-threading (`t` builds)**: Keep default GIL builds until native deps (`cryptography`, `psycopg-binary`, `grpcio`) ship free-threaded wheels.
- **Opting in**: Check `sys._is_gil_enabled()` and remove shared mutable globals before enabling free-threaded builds.

## Exceptions, Subprocesses, & Filesystem I/O

### Exceptions and resources

- **Chain and cancel**: Raise `TypeError` on invalid types (`TRY004`), chain `from err` (`from None` only to hide internals), and never swallow `CancelledError` or `KeyboardInterrupt`.
- **No runtime `assert`**: Never use `assert` for validation since `python -O` strips it.
- **Resources**: Use `pathlib.Path`, `zip(..., strict=True)`, `datetime.now(UTC)` (`DTZ`), `contextlib.closing(sqlite3.connect(...))`, and `ExitStack`.

### Subprocesses and filesystem I/O

- **Simple subprocesses**: Call `subprocess.run([...], check=True, timeout=..., stdin=subprocess.DEVNULL)` with list argv and never `shell=True` on untrusted input.
- **Process groups**: Use `Popen(..., start_new_session=True)` with `os.killpg` `SIGTERM` then `SIGKILL` on timeout or `BaseException`.
- **Pipe safety**: Cap `stderr` reads, close `stdout` on early return, and signal the group instead of closing pipes from timers.
- **Bounded HTTP reads**: After `len(body) > limit` on `HTTPResponse.read(limit + 1)`, check `isinstance(rem := getattr(resp, "length", None), int) and rem > 0`, bypassing raw `HTTPSConnection` when `getproxies()` is non-empty.
- **Atomic writes**: Refuse `path.is_symlink()`, write via `0600` same-dir `mkstemp`, `fchmod`, `fsync`, `os.replace`, parent fsync, and unlink on `BaseException`.
- **Path trust**: Verify `resolved.is_relative_to(allowed_root)` and `resolved != allowed_root`, walking symlink hops and re-statting the leaf.

## Documentation

- [Python What's New](https://docs.python.org/3/whatsnew/)
- [PEP 661](https://peps.python.org/pep-0661/)
- [PEP 686](https://peps.python.org/pep-0686/)
- [PEP 695](https://peps.python.org/pep-0695/)
- [PEP 750](https://peps.python.org/pep-0750/)
- [PEP 810](https://peps.python.org/pep-0810/)
- [PEP 814](https://peps.python.org/pep-0814/)
- [typing](https://docs.python.org/3/library/typing.html)
- [craft](craft/GUIDE.md)
- [foundation](foundation/GUIDE.md)
- [async](async.md)
- [pydantic](pydantic.md)
- [testing](testing/GUIDE.md)
