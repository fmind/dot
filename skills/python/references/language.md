---
name: language
description: "Apply Python 3.15+ idioms, strict ty typing, exception chaining, subprocess bounds, and atomic file I/O."
---

# Python Language, Typing, & Boundaries

High-impact Python `3.15+` idioms and runtime safety boundaries. [craft](craft/GUIDE.md) owns style, privacy, and library floors, [foundation](foundation/GUIDE.md) owns packaging and tooling, and [async](async.md) owns concurrency.

## Strict Typing (`ty`)

- **Narrow parameter contracts**: Accept `Sequence[T]`, `Mapping[K, V]`, `Iterable[T]`, or small consumer-side `Protocol` interfaces instead of mutable `list`/`dict`.
- **Modern generics & values**: Use PEP 695 (`def first[T](items: Sequence[T]) -> T:`, `type JsonDict = dict[str, object]`), `@dataclass(slots=True, frozen=True)` + `frozendict`, `@override` (PEP 698), discriminated unions with `typing.assert_never(...)`, and `typing.TypeIs[T]` over `TypeGuard`.
- **Context managers & deprecations**: Annotate `@contextmanager` as `-> Generator[T]` (`ty` warns on `-> Iterator[T]`), and mark retiring APIs with `@warnings.deprecated(...)` (PEP 702).
- **Zero unexamined escapes**: Avoid `Any`, `cast()`, and blanket ignores; ship `py.typed` and validate untrusted wire data at boundaries ([pydantic](pydantic.md)).

## Python 3.15 Idioms (and `< 3.15` Notes)

Default greenfield apps, CLIs, services, and scripts to `requires-python = ">=3.15"` (`>=3.14` only for public PyPI libraries needing `n - 1` consumers):

- **Immutable dicts & sentinels (`3.15+`)**: Use built-in `frozendict` (PEP 814) over `MappingProxyType`, and `MISSING = sentinel("MISSING")` (PEP 661) typed directly as `int | MISSING` (not `type(MISSING)` or `Literal[MISSING]`).
- **Comprehension unpacking & typing (`3.15+`)**: Use PEP 798 unpacking (`[*chunk for chunk in chunks]`, `{**d for d in dicts}`), PEP 728 `TypedDict(extra_items=...)`, and PEP 747 `TypeForm` when earned.
- **UTF-8 default (PEP 686) & lazy imports (PEP 810)**: Python `3.15+` defaults to UTF-8 (`PLW1514` respects `py315`; keep `encoding="utf-8"` on `< 3.15`). Use `lazy import mod` only on heavy deps or cold CLI subcommands (prefer `lazy import mod` over `lazy from mod import fn` when tests monkeypatch `mod.fn`), never ~1 ms stdlib imports or eagerly evaluated `__init__` deps (keep `__lazy_modules__` for `3.14`/`3.15` compatibility, and pass `--target-version py315` when linting PEP 723 scripts).
- **3.14+ baseline**: Drop `from __future__ import annotations` on `3.14+` repos (PEP 649 fixes closure-scoped FastAPI/Pydantic DI). Use `compression.zstd`, `InterpreterPoolExecutor` for pure-Python CPU isolation, PEP 758 bracketless `except ValueError, KeyError:` (keep parens with `as err`), and PEP 750 `t"..."` templates for safe SQL/HTML/shell formatters.
- **Free-threading (`3.15t`)**: Keep standard GIL `3.15` default until prod C extensions (`cryptography`, `psycopg-binary`, `grpcio`) ship `cp315t` wheels; inspect `sys._is_gil_enabled()` and avoid shared mutable globals when opting in.

## Exceptions, Subprocesses, & Filesystem I/O

- **Chain & preserve cancellation**: Catch narrow types, raise `TypeError` on invalid types (`TRY004`), write direct `raise ValueError("...")`, never swallow `asyncio.CancelledError` or `KeyboardInterrupt`, chain `raise DomainError(...) from err` (use `from None` only to hide sensitive internals), and never use `assert` for runtime validation (`python -O` strips it).
- **Bound subprocesses**: Call `subprocess.run([cmd, ...], check=True, timeout=..., stdin=subprocess.DEVNULL)` with list argv (never `shell=True` on untrusted input). For child-spawning tools, use `Popen(..., start_new_session=True)` with `os.killpg` `SIGTERM -> SIGKILL` cleanup on timeout or `BaseException`; drain `stderr` with a byte cap, close `stdout` on early return, and signal the process group rather than closing reader pipes from a timer thread.
- **Bounded stdlib HTTP reads**: After checking `len(body) > limit` on `HTTPResponse.read(limit + 1)`, verify `isinstance(rem := getattr(resp, "length", None), int) and rem > 0` so premature TCP EOF fails closed, and bypass raw `HTTPSConnection` pools when `urllib.request.getproxies()` is non-empty.
- **Resources, paths, & timezones**: Use `pathlib.Path`, `strict=True` on `zip(...)`, `datetime.now(UTC)` (`DTZ`), `contextlib.closing(sqlite3.connect(...))`, and `ExitStack` for dynamic resources.
- **Atomic writes & path trust**: Refuse symlinks (`path.is_symlink()`), write to a `0600` same-dir `tempfile.mkstemp(dir=target.parent)`, `os.fchmod`, `os.fsync`, `os.replace(...)`, fsync parent, and unlink on `BaseException`. Verify write/delete targets with `resolved.is_relative_to(allowed_root)` and `resolved != allowed_root`, walking symlink hops and re-statting the resolved leaf.

## Documentation

- [Python 3.15 What's New](https://docs.python.org/3.15/whatsnew/3.15.html)
- [PEP 661](https://peps.python.org/pep-0661/)
- [PEP 686](https://peps.python.org/pep-0686/)
- [PEP 695](https://peps.python.org/pep-0695/)
- [PEP 750](https://peps.python.org/pep-0750/)
- [PEP 810](https://peps.python.org/pep-0810/)
- [PEP 814](https://peps.python.org/pep-0814/)
- [typing](https://docs.python.org/3/library/typing.html)
- Companion skills: [craft](craft/GUIDE.md), [foundation](foundation/GUIDE.md), [async](async.md), [pydantic](pydantic.md), [testing](testing/GUIDE.md).
