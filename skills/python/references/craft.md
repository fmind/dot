---
name: craft
description: "Apply Python tool-choice matrix, modern Python idioms (lazy import, frozendict, ty, asyncio, Pydantic), HTTP clients, and safe I/O."
---

# Python Craft, Idioms & Tool Choice

Apply [engineering/craft](../../engineering/references/craft.md) for shared readability, Tier A/B floors, and library maintenance rules.

## Stdlib-first decision matrix

| Concern      | Stdlib Default                           | Proven External (When Earned)                                          | Avoid / Watch Out                          |
| :----------- | :--------------------------------------- | :--------------------------------------------------------------------- | :----------------------------------------- |
| **CLI**      | `argparse`                               | `click` or `typer` for deep trees                                      | `pydantic-settings` in CLIs (slow startup) |
| **HTTP**     | `urllib.request` (1-2 sync script calls) | `httpx2` or repo `httpx`                                               | Switching `httpx` repos needlessly         |
| **Validate** | `dataclasses`, `frozendict`, `tomllib`   | `pydantic` (wire/OpenAPI/AI), `msgspec` (hot paths)                    | Pydantic inside tight pure internal loops  |
| **Web/ASGI** | `http.server` (local tests only)         | `fastapi` + `granian[uvloop]` (or existing `uvicorn`)                  | `granian[reload]` in prod                  |
| **DB/Jobs**  | `sqlite3` (WAL + `closing`, `to_thread`) | `psycopg[binary,pool]`, `sqlalchemy[asyncio]` + `alembic`, Cloud Tasks | Unbounded pools or unclosed cursors        |
| **Logs**     | `logging` (`NullHandler` in libraries)   | `structlog`, opt-in `fastapi[opentelemetry]`                           | `loguru`, logging secrets or locals        |
| **Auth/IO**  | `hmac`, `secrets`, `hashlib`             | `pyjwt[crypto]`, `argon2-cffi`, `authlib`, `obstore`                   | Unmaintained `passlib`                     |

## Modern Python idioms & strict typing

Honor the target repo's `requires-python` version (using Python 3.15+ features only on 3.15+ / greenfield repos):

- **Modern syntax**: Use `T | None`, plus `lazy from`/`lazy import` for heavy/cold imports and builtin `frozendict` on Python 3.15+ (fall back to in-function imports and `types.MappingProxyType` on Python `<= 3.14`).
- **Modern typing syntax**: Use `type Alias = ...`, `def f[T](...)`, `Self`, `override`, and `StrEnum`, omitting `from __future__ import annotations` on Python 3.14+ (PEP 649).
- **Immutables**: Use `@dataclass(slots=True, frozen=True)` + `frozendict` (or `MappingProxyType` on `<= 3.14`) and declare `__all__` on public modules.
- **Flat layout**: Inject clocks behind narrow `Protocol`s and write one-line Google docstrings.
- **Explicit typing**: Annotate public signatures and boundaries and prefer `collections.abc` (`Sequence`, `Mapping`).
- **Narrowing & `Any`**: Narrow unions with `TypeIs`/`isinstance` and keep `Any` strictly at wire edges.
- **Exceptions & file I/O**: Chain exceptions (`raise DomainError(...) from err`) and pass `encoding="utf-8"` on `Path`.
- **Atomic & safe parsing**: Write atomically via temp file + `os.replace`, and never use `yaml.load` or `pickle` on untrusted data.
- **Subprocess safety**: Pass `subprocess.run` argv lists with `timeout=` and `check=True` (never `shell=True`).

## Asyncio, HTTP clients & Pydantic

- **Structured concurrency**: Use `asyncio.TaskGroup()` + `asyncio.timeout(...)` and bound fan-out with `asyncio.Semaphore`.
- **Blocking & cancellation**: Offload blocking I/O via `asyncio.to_thread` and never swallow `asyncio.CancelledError`.
- **HTTP client lifecycle (`httpx2` / `httpx`)**: Own one lifespan `AsyncClient` with explicit `httpx2.Timeout(10.0, connect=5.0)` and `Limits` (or `httpx.*` on existing `httpx` repos).
- **HTTP egress and mocks**: Pass `trust_env=False` and `follow_redirects=False` on untrusted targets per [api-design](../../engineering/references/api-design.md#client-resilience-and-egress) and [web-security](../../engineering/references/web-security.md#ssrf-egress), and test pagination, retries, and fail-closed errors offline via `httpx2.MockTransport`.
- **Pydantic models**: Use `ConfigDict(extra="forbid", frozen=True)` on inbound models, `SecretStr` for credentials, and `TypeAdapter(list[Item]).validate_json(...)` for collections.
- **CLI settings**: Keep `BaseSettings` out of CLIs (watch silent env typos under `extra="ignore"`).
