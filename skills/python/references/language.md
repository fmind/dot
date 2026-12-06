---
name: language
description: "Apply Python 3.14+ idioms, strict ty typing, exception chaining, subprocess bounds, and atomic file I/O."
---

# Python Language, Typing, & Boundaries

High-impact Python `3.14+` idioms and runtime safety boundaries. [craft](craft/GUIDE.md) owns style and stdlib-vs-external decisions, [foundation](foundation/GUIDE.md) owns packaging and tooling, and [async](async.md) owns concurrency.

## Strict Typing (`ty`)

- **Narrow parameter contracts**: accept read-only `Sequence[T]`, `Mapping[K, V]`, `Iterable[T]`, or small consumer-side `Protocol` interfaces instead of concrete `list`/`dict` when callers do not mutate.
- **Modern generics & value objects**: use PEP 695 syntax (`def first[T](items: Sequence[T]) -> T:`, `type JsonDict = dict[str, object]`), `@dataclass(slots=True, frozen=True)` for domain values, discriminated unions + `typing.assert_never(...)` on `match` branches, and `typing.TypeIs[T]` over `TypeGuard` when narrowing both branches.
- **Context managers & deprecations**: annotate `@contextmanager` functions `-> Generator[T]` (`ty 0.0.112+` warns on deprecated `-> Iterator[T]`), and mark retiring library APIs with `@warnings.deprecated(...)` (PEP 702).
- **Zero unexamined escapes**: avoid `Any`, `cast()`, and blanket ignores. Mark typed libraries with `py.typed` and validate untrusted wire data at boundaries ([pydantic](pydantic.md)).

## Python 3.14 / 3.15 Deltas

Apply these only when the repo's `requires-python` targets `3.14+` or `3.15+`. Preserve existing `3.12`/`3.13` syntax and compatibility on older targets.

- **Deferred annotations (PEP 649, `3.14+`)**: keep `from __future__ import annotations` on `< 3.14` targets (and use `typing.Self` for self-returning methods to avoid `F821` or runtime `NameError`). Drop `from __future__ import annotations` only on `3.14+`-only repos where closure-scoped FastAPI/Pydantic dependency annotations need PEP 649.
- **Stdlib replacements (`3.14+`-only)**: use `compression.zstd` instead of `zstandard`, `concurrent.interpreters` / `InterpreterPoolExecutor` for pure-Python CPU isolation, PEP 758 bracketless `except ValueError, KeyError:` (keep parentheses when binding `as err`), and PEP 750 template strings (`t"..."`, `string.templatelib.Template`) for safe SQL/HTML/shell formatters.
- **Lazy CLI imports (`3.15+`)**: prefer `__lazy_modules__ = ["heavy_mod"]` for 3.14/3.15 compatibility (lazy on `3.15+`, ~7x faster script startup, passes Ruff with zero extra flags). PEP 810 `lazy import heavy_mod` is `3.15+`-only and requires `ruff check --target-version py315` on PEP 723 scripts.
- **Free-threaded builds (`3.14t` / `3.15t`)**: inspect `sys._is_gil_enabled()`, avoid unsynchronized shared mutable globals, and verify C-extension wheels before enabling free-threaded runtimes.

## Exceptions, Subprocesses, & Filesystem I/O

- **Chain and preserve cancellation**: catch narrow exception types, never swallow `asyncio.CancelledError` or `KeyboardInterrupt`, always chain `raise DomainError(...) from err` (or explicit `from None` when hiding internals), and never use `assert` for runtime validation (`python -O` strips it).
- **Bound `subprocess.run` & process groups**: invoke `subprocess.run([cmd, ...], check=True, timeout=..., stdin=subprocess.DEVNULL)` with explicit list argv (never `shell=True` on untrusted input) and check exit codes when `check=False`. For child-spawning tools, use `subprocess.Popen(..., start_new_session=True)` with `os.killpg` `SIGTERM -> SIGKILL` cleanup on timeout or `BaseException`.
- **Streaming subprocess pipes**: drain `stderr` concurrently with a byte cap, close `stdout` immediately on early return, and never close reader-owned pipes from a timer thread (signal the process group only so the reader unblocks via EOF).
- **Stdlib `http.client` / `urllib` bounded reads**: `HTTPResponse.read(limit + 1)` silently returns a truncated prefix on premature TCP EOF. After rejecting `len(body) > limit`, verify `isinstance(rem := getattr(resp, "length", None), int) and rem > 0` so truncated reads fail closed instead of poisoning checksums. Bypass raw `HTTPSConnection` pools when `urllib.request.getproxies()` is non-empty.
- **Resources, encoding, & timezones**: pass `encoding="utf-8"` on `open()` / `Path.read_text()` / `Path.write_text()`, `strict=True` on parallel `zip(...)`, and `datetime.now(UTC)`. Wrap `sqlite3.connect(...)` in `contextlib.closing(...)` (`with conn:` commits only and leaks FDs -> `ResourceWarning`), and use `contextlib.ExitStack` for dynamic resource sets.
- **Atomic writes & path trust**: refuse symlink targets (`if path.is_symlink(): raise OSError(...)`), create a `0600` same-directory temp file via `tempfile.mkstemp(dir=target.parent)`, `os.fchmod`, `os.fsync`, swap via `os.replace(...)`, fsync `target.parent`, and unlink on `BaseException`. Verify derived write/delete paths with `resolved.is_relative_to(allowed_root)` and `resolved != allowed_root`, walking every symlink hop and re-statting the resolved leaf.

## Documentation

- [Python 3.14 What's New](https://docs.python.org/3/whatsnew/3.14.html) · [PEP 649](https://peps.python.org/pep-0649/) · [PEP 695](https://peps.python.org/pep-0695/) · [PEP 702](https://peps.python.org/pep-0702/) · [PEP 750](https://peps.python.org/pep-0750/) · [typing](https://docs.python.org/3/library/typing.html)
- Companions: [craft](craft/GUIDE.md), [foundation](foundation/GUIDE.md), [async](async.md), [pydantic](pydantic.md), [testing](testing/GUIDE.md).
