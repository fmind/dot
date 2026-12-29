---
name: craft
description: "Apply Python craft deltas, flat layout, immutables, Google docstrings, and stdlib-first Tier A/B library floor."
---

# Python Craft & Library Floor

Apply [engineering/craft](../../engineering/references/craft.md) for shared readability, token efficiency, library floors, and maintenance rules.

See [language](language.md) for idioms and typing, [foundation](foundation/GUIDE.md) for tooling, and [observability](observability.md) for two-boundary error logging.

## Python Craft Deltas

- **Flat modules**: Group domain files (`models.py`, `signing.py`, `store.py`, `cli.py`) mirrored in `tests/test_<module>.py`, targeting `~500` LOC and Ruff `C901 <= 10`.
- **Lean scripts**: Keep `< 150` LOC scripts flat without custom frameworks or XDG boilerplate.
- **Public surface**: Declare `__all__` on public modules, require keyword-only booleans, and skip `dishka`-style DI containers.
- **Immutables and seams**: Use `@dataclass(slots=True, frozen=True)` with `frozendict`.
- Inject clocks via `Callable[[], datetime]` or `time.monotonic` behind narrow `Protocol`s.
- **Disciplined `_` and raises**: Reserve `_` for private state and tiny local plumbing, and write `raise ValueError("...")` directly instead of `msg = ...` variables.
- **Google docstrings**: Write one-line docstrings without obvious `Args:` or `Returns:`, expanding only for contracts, units, or edge cases.
- **80-20 speed**: Favor `slots=True`, `frozendict`, `frozenset`/dict indexing, `deque`, SQLite WAL partial indexes, and `asyncio` only for concurrent I/O.
- Defer heavy imports selectively via [lazy import](language.md#modern-stdlib-and-syntax).

## Python Tier A/B Floor Deltas

Check whether stdlib solves the problem in `<= 30` lines without crypto, parser, or protocol risk first. Shared criteria live in [engineering/craft](../../engineering/references/craft.md#library-adoption-floor).

| Criterion       | Tier A: Production Runtime                                                     | Tier B: Dev / Test Only                                       |
| :-------------- | :----------------------------------------------------------------------------- | :------------------------------------------------------------ |
| **Wheels**      | Pure Python, `abi3`, or native current-minor wheel (`no-build` ready)          | Compatible with target Python minor without broken C builds   |
| **Adoption**    | `>= 2M` PyPI DL/mo (or official vendor/cloud SDK)                              | `>= 1M` PyPI DL/mo (or `pytest-dev`, `astral-sh`, `pydantic`) |
| **Hygiene/API** | `<= 10` transitive deps (or justified), `< 100 ms` CLI start, `py.typed`/stubs | `<= 10` direct deps, `~0 ms` unused pytest startup overhead   |

## Stdlib-First Decision Matrix

| Concern      | Stdlib Default                           | Proven External (When Earned)                                                           | Avoid / Watch Out                                                  |
| :----------- | :--------------------------------------- | :-------------------------------------------------------------------------------------- | :----------------------------------------------------------------- |
| **CLI**      | `argparse`                               | `click` or `typer` for deep trees                                                       | Solo `cyclopts`, `pydantic-settings` in CLIs (slow start)          |
| **HTTP**     | `urllib.request` (1-2 sync script calls) | `httpx2` or repo `httpx` + stdlib retry                                                 | Switching `httpx` repos needlessly, `stamina` (`WARNING` arg leak) |
| **Validate** | `dataclasses`, `frozendict`, `tomllib`   | `msgspec` (hot paths), `pydantic` (wire/OpenAPI/AI)                                     | Pydantic inside pure internal loops                                |
| **Utils**    | `itertools`, `functools`, `zoneinfo`     | `more-itertools`, `cachetools`, `whenever`, `polyfactory`                               | `dishka`, `returns`, `deal`, `result`, `diskcache`, `skylos`       |
| **Web/ASGI** | `http.server` (local tests only)         | `fastapi` + `granian[uvloop]`                                                           | `granian[reload]` in prod                                          |
| **DB/Jobs**  | `sqlite3` (WAL + `closing`, `to_thread`) | `psycopg[binary,pool]`, `sqlalchemy[asyncio]` + `alembic`, `procrastinate`, Cloud Tasks | Direct `aiosqlite`, solo `pgqueuer` (heavy deps)                   |
| **Logs**     | `logging` (`NullHandler` in libraries)   | `structlog`, opt-in `fastapi[opentelemetry]` / OTLP                                     | `loguru`, mandatory OTLP HTTP in starters                          |
| **Auth/IO**  | `hmac`, `secrets`, `hashlib`             | `pyjwt[crypto]`, `argon2-cffi`, `authlib`, `obstore`                                    | `passlib`, or `pwdlib` unless migrating legacy bcrypt              |
