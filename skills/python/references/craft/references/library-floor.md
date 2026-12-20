# Library Adoption Floor & Decision Matrix

Prefer Python stdlib first whenever it solves the problem cleanly in `<= 30` lines without crypto, parser, or protocol risk. Shared Tier A/B criteria live in [engineering/craft](../../../../engineering/references/craft.md#library-adoption-floor), with Python-specific wheel and adoption bars below.

## Python-Specific Floor

| Criterion              | Tier A: Production Runtime                                                             | Tier B: Dev / Test Only                                                       |
| :--------------------- | :------------------------------------------------------------------------------------- | :---------------------------------------------------------------------------- |
| **Python `n` wheels**  | Pure Python, `abi3`, or native `cp315` wheel (`no-build` ready)                        | Compatible with Python `3.15` without broken C builds                         |
| **Adoption**           | `>= 2M` PyPI DL/mo (or official vendor/cloud SDK)                                      | `>= 1M` PyPI DL/mo (or `pytest-dev`, `astral-sh`, `pydantic`, `litestar-org`) |
| **Hygiene and typing** | `<= 10` transitive deps (or justified), `< 100 ms` CLI start, typed (`py.typed`/stubs) | `<= 10` direct deps, `~0 ms` unused pytest startup overhead                   |

## Stdlib-First Decision Matrix

| Concern         | Default (Stdlib First)                            | Proven External (When Earned)                                                                           | Avoid / Watch Out                                                                        |
| :-------------- | :------------------------------------------------ | :------------------------------------------------------------------------------------------------------ | :--------------------------------------------------------------------------------------- |
| **CLI**         | `argparse` (0 deps, ~40 ms)                       | `click` (0 deps) or `typer` for deep trees                                                              | Solo `cyclopts` (485 ms), `pydantic-settings` in CLIs (215 ms)                           |
| **HTTP**        | `urllib.request` (1-2 sync script calls)          | `httpx2` (`truststore`, SSE, `MockTransport`) or repo `httpx` + stdlib retry                            | Switching `httpx` repos needlessly, `stamina` (logs args at `WARNING`)                   |
| **Validation**  | `dataclasses`, `frozendict`, `tomllib` (11 ms)    | `msgspec` (0 deps, 18 ms) for hot paths, `pydantic` for wire/OpenAPI/AI schemas                         | Pydantic inside pure internal loops                                                      |
| **Utilities**   | `itertools`, `functools`, `datetime` + `zoneinfo` | `more-itertools` (0 deps), `cachetools` (0 deps), `whenever` (DST-heavy), `polyfactory` (dev)           | `dishka` (hidden DI), `returns`, `deal`, `result` (stale), `diskcache` (stale), `skylos` |
| **Web / ASGI**  | `http.server` (local tests only)                  | `fastapi` + `granian[uvloop]`, `django` + `granian`, `litestar` (opt-in)                                | `granian[reload]` in prod, Litestar prod `faker`/`httpx`                                 |
| **DB / Jobs**   | `sqlite3` (WAL + `closing`, `to_thread`)          | `psycopg[binary,pool]` (`SKIP LOCKED`), `sqlalchemy[asyncio]` + `alembic`, `procrastinate`, Cloud Tasks | Direct `aiosqlite`, solo `pgqueuer` (22 deps / 37 MiB)                                   |
| **Logs / OTel** | `logging` (`NullHandler` in libraries)            | `structlog` (0 deps on 3.11+), opt-in `fastapi[opentelemetry]` / OTLP extra                             | `loguru` (global singleton), mandatory OTLP HTTP in starters (13 deps)                   |
| **Auth / Blob** | `hmac`, `secrets`, `hashlib`                      | `pyjwt[crypto]`, `argon2-cffi`, `authlib` (OIDC/OAuth2), `obstore`                                      | `passlib`, or `pwdlib` unless migrating legacy bcrypt                                    |
