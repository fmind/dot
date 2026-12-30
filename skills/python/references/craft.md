---
name: craft
description: "Python tool-choice matrix, modern Python idioms (lazy import, frozendict, ty, asyncio, Pydantic), and safe I/O."
---

# Python Craft, Idioms & Tool Choice

Apply [engineering/craft](../../engineering/references/craft.md) for shared readability, Tier A/B floors, and library maintenance rules.

## Stdlib-First Decision Matrix

| Concern      | Stdlib Default                           | Proven External (When Earned)                                          | Avoid / Watch Out                          |
| :----------- | :--------------------------------------- | :--------------------------------------------------------------------- | :----------------------------------------- |
| **CLI**      | `argparse`                               | `click` or `typer` for deep trees                                      | `pydantic-settings` in CLIs (slow startup) |
| **HTTP**     | `urllib.request` (1-2 sync script calls) | `httpx2` or repo `httpx`                                               | Switching `httpx` repos needlessly         |
| **Validate** | `dataclasses`, `frozendict`, `tomllib`   | `pydantic` (wire/OpenAPI/AI), `msgspec` (hot paths)                    | Pydantic inside tight pure internal loops  |
| **Web/ASGI** | `http.server` (local tests only)         | `fastapi` + `granian[uvloop]` (or existing `uvicorn`)                  | `granian[reload]` in prod                  |
| **DB/Jobs**  | `sqlite3` (WAL + `closing`, `to_thread`) | `psycopg[binary,pool]`, `sqlalchemy[asyncio]` + `alembic`, Cloud Tasks | Unbounded pools or unclosed cursors        |
| **Logs**     | `logging` (`NullHandler` in libraries)   | `structlog`, opt-in `fastapi[opentelemetry]`                           | `loguru`, logging secrets or locals        |
| **Auth/IO**  | `hmac`, `secrets`, `hashlib`             | `pyjwt[crypto]`, `argon2-cffi`, `authlib`, `obstore`                   | Unmaintained `passlib`                     |

## Modern Python Idioms & Strict Typing

- **Modern syntax**: Target latest stable Python features (`lazy from`/`lazy import` for heavy/cold imports, builtin `frozendict`, `T | None`).
- **Modern typing syntax**: Use `type Alias = ...`, `def f[T](...)`, `Self`, `override`, and `StrEnum`, omitting `from __future__ import annotations`.
- **Immutables**: Use `@dataclass(slots=True, frozen=True)` + `frozendict` and declare `__all__` on public modules.
- **Flat layout**: Inject clocks behind narrow `Protocol`s and write one-line Google docstrings.
- **Explicit typing**: Annotate public signatures and boundaries and prefer `collections.abc` (`Sequence`, `Mapping`).
- **Narrowing & `Any`**: Narrow unions with `TypeIs`/`isinstance` and keep `Any` strictly at wire edges.
- **Exceptions & file I/O**: Chain exceptions (`raise DomainError(...) from err`) and pass `encoding="utf-8"` on `Path`.
- **Atomic & safe parsing**: Write atomically via temp file + `os.replace`, and never use `yaml.load` or `pickle` on untrusted data.
- **Subprocess safety**: Pass `subprocess.run` argv lists with `timeout=` and `check=True` (never `shell=True`).

## Asyncio & Pydantic Boundaries

- **Structured concurrency**: Use `asyncio.TaskGroup()` + `asyncio.timeout(...)` and bound fan-out with `asyncio.Semaphore`.
- **Blocking & cancellation**: Offload blocking I/O via `asyncio.to_thread` and never swallow `asyncio.CancelledError`.
- **Pydantic models**: Use `ConfigDict(extra="forbid", frozen=True)` on inbound models and `SecretStr` for credentials.
- **Collections & settings**: Use `TypeAdapter(list[Item]).validate_json(...)` for collections.
- **CLI settings**: Keep `BaseSettings` out of CLIs (watch silent env typos under `extra="ignore"`).
