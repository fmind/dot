---
name: craft
description: "Apply Google-style Python craft, stdlib-first library choices, two-boundary error logging, and library maintenance."
---

# Python Craft & Library Standards

Keep Python code simple, fast, strictly typed (`ruff` + `ty`), and easy to maintain. Follow the [Google Python Style Guide](https://google.github.io/styleguide/pyguide.html) adapted for modern PEPs (`3.14+`), preferring stdlib first and mainstream, well-maintained libraries only where they clearly pay off.

## Core Principles

- **Match ceremony to blast radius**: Keep internal or standalone scripts (`< 150` LOC) flat and concrete with zero custom frameworks, exception hierarchies, or `NO_COLOR`/XDG boilerplate unless requested. Keep solo CLIs cohesive (`~500` LOC/module guideline, Ruff `C901 <= 12`), and reserve `Protocol` seams, middleware, RFC 9457 envelopes, and custom security parsers for public APIs, multi-caller libraries, or untrusted input boundaries.
- **Flat modules over ceremonial layers**: Group cohesive code by domain (`models.py`, `store.py`, `client.py`, `cli.py`), skipping speculative `services/`, `repositories/`, `interfaces/`, or single-implementation ABC/factory folders until multiple real implementations exist.
- **Functional core, imperative shell**: Isolate pure logic on `@dataclass(slots=True, frozen=True)` values and narrow consumer-side `Protocol` interfaces only when multiple implementations or test doubles earn them, pushing HTTP, SQL, env, filesystem, and clocks (`Callable[[], datetime]`, `time.monotonic`) to thin boundary modules.
- **Google-style clarity**: Write concise one-line docstrings on small helpers and structured Google docstrings (`Args:`, `Returns:`, `Raises:`) on public APIs (renders cleanly in `mkdocstrings-python`). Use explicit imports (never `import *`), short functions (`<= 3` nesting levels), and explicit `__all__` on public modules.
- **Two-boundary error and logging standard**: Redact at external boundaries (HTTP `500` RFC 9457 `"Internal Server Error"` with `instance` and active `trace_id`, or safe CLI recovery hints with zero tracebacks or secrets). In private server logs (`structlog` JSON on stdout), log `error_type`, `trace_id`/`span_id`, safe fields (`path`, `operation`), and bounded locals-free frames (`dir/file.py:line:func` via `traceback.extract_tb`). Never enable `show_locals=True` or log raw untrusted exception text, headers, or credentials.
- **Stdlib first, mainstream external only when earned**: Check stdlib, multi-maintainer health (avoid solo side projects and bloated transitive trees), and cold-start cost before adding any package.

## Stdlib-First Decision Matrix

| Concern         | Default (Stdlib First)                                | Mainstream External (When Earned)                                                                        | Avoid / Watch Out                                                               |
| :-------------- | :---------------------------------------------------- | :------------------------------------------------------------------------------------------------------- | :------------------------------------------------------------------------------ |
| **CLI**         | `argparse` (0 deps, ~40 ms)                           | `click` (0 deps) or `typer` for deep trees                                                               | Solo `cyclopts` (485 ms), `pydantic-settings` in CLIs (215 ms)                  |
| **HTTP**        | `urllib.request` (1-2 sync script calls)              | `httpx2` on new repos (`truststore`, SSE, `MockTransport`) or existing repo's `httpx` + stdlib retry     | Switching existing `httpx` repos needlessly, `stamina` (logs args at `WARNING`) |
| **Validation**  | `dataclasses` + `tomllib` / `os.environ` (11 ms)      | `msgspec` (0 deps, 18 ms) for hot paths, `pydantic` for wire/OpenAPI/AI schemas                          | Pydantic inside pure internal loops                                             |
| **Web / ASGI**  | `http.server` (local tests only)                      | `fastapi` + `granian[uvloop]`, `django` + `granian`, or `litestar` (opt-in)                              | `granian[reload]` in prod. Litestar ships `faker`/`httpx` to prod               |
| **DB / Jobs**   | `sqlite3` (WAL + `closing`, persistent + `to_thread`) | `psycopg[binary,pool]` (`SKIP LOCKED`), `sqlalchemy[asyncio]` + `alembic`, `procrastinate` / Cloud Tasks | Direct `aiosqlite`, solo `pgqueuer` (22 deps / 37 MiB)                          |
| **Logs / OTel** | `logging` (`NullHandler` in libraries)                | `structlog` (0 deps on 3.11+), opt-in `fastapi[opentelemetry]` / OTLP extra                              | Mandatory OTLP HTTP in starters (13 deps incl. `requests`)                      |
| **Auth / Blob** | `hmac`, `secrets`, `hashlib`                          | `pyjwt[crypto]`, `argon2-cffi`, `authlib` (OIDC/OAuth2), `obstore`                                       | `passlib`, or `pwdlib` unless migrating legacy bcrypt                           |

## Progressive Guides

- **Golden idioms and anti-patterns** (Before/After code pairs): [examples](references/examples.md)
- **Authoring and maintaining libraries** (`__all__`, PEP 702 deprecations, `lowest-direct` testing, zero side effects): [library-maintenance](references/library-maintenance.md)

## Documentation

- [Google Python Style Guide](https://google.github.io/styleguide/pyguide.html)
- [PEP Index](https://peps.python.org/)
- Companion skills: [language](../language.md), [foundation](../foundation/GUIDE.md), [testing](../testing/GUIDE.md), [observability](../observability.md).
