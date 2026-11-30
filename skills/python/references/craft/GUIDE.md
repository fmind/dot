---
name: craft
description: "Apply Google-style Python craft, stdlib-first library choices, two-boundary error logging, and library maintenance."
---

# Python Craft & Library Standards

Keep Python code simple, fast, strictly typed (`ruff` + `ty`), and easy to maintain. Follow the [Google Python Style Guide](https://google.github.io/styleguide/pyguide.html) adapted for modern PEPs (`3.14+`), preferring stdlib first and mainstream, well-maintained libraries only where they clearly pay off.

## Core Principles

1. **Match ceremony to blast radius**: keep internal or standalone scripts (`< 150` LOC) flat and concrete with zero custom frameworks, custom exception hierarchies, or `NO_COLOR`/XDG boilerplate unless requested; keep solo CLIs cohesive (`~500` LOC/module guideline without artificial splits, Ruff `C901 <= 12`, `PLR0912 <= 12`, `PLR0915 <= 50`); reserve `Protocol` seams, middleware, RFC 9457 envelopes, and custom security parsers for public APIs, multi-caller libraries, or untrusted input boundaries.
1. **Flat modules over ceremonial layers**: group cohesive code by domain (`models.py`, `store.py`, `client.py`, `cli.py`). Skip speculative `services/`, `repositories/`, `interfaces/`, or single-implementation ABC/factory folders until multiple real implementations exist.
1. **Functional core, imperative shell**: isolate pure logic on `@dataclass(slots=True, frozen=True)` values and narrow consumer-side `Protocol` interfaces only when multiple implementations or test doubles earn them. Push HTTP, SQL, env, filesystem, and clocks (`Callable[[], datetime]`, `time.monotonic`) to thin boundary modules.
1. **Google-style clarity**: write concise one-line docstrings on small helpers and structured Google docstrings (`Args:`, `Returns:`, `Raises:`) on public APIs (renders cleanly in `mkdocstrings-python`). Use explicit imports (never `import *`), short functions (`<= 3` nesting levels), and explicit `__all__` on public modules.
1. **Two-boundary error & logging standard**:
   - **External boundary** (HTTP `500` responses, untrusted CLI stderr): always redact. Return RFC 9457 `"Internal Server Error"` with `instance` (plus `trace_id` when a span is active), or a safe CLI recovery hint with zero tracebacks or secrets.
   - **Private server logs** (`structlog` JSON on stdout): log `error_type`, `trace_id`/`span_id`, safe structured fields (`path`, `operation`), and bounded locals-free stack frames (`dir/file.py:line:func` via `traceback.extract_tb`). Never enable `show_locals=True` and never log raw untrusted exception text, headers, or credentials.
1. **Stdlib first, mainstream external only when earned**: before adding a package, check stdlib, multi-maintainer health (avoid solo side projects and bloated transitive trees), and cold-start cost.

## Stdlib-First Decision Matrix

| Concern         | Default (Stdlib First)                                | Mainstream External (When Earned)                                                                        | Avoid / Watch Out                                                               |
| :-------------- | :---------------------------------------------------- | :------------------------------------------------------------------------------------------------------- | :------------------------------------------------------------------------------ |
| **CLI**         | `argparse` (0 deps, ~40 ms)                           | `click` (0 deps) or `typer` for deep trees                                                               | Solo `cyclopts` (485 ms); `pydantic-settings` in CLIs (215 ms)                  |
| **HTTP**        | `urllib.request` (1-2 sync script calls)              | `httpx2` on new repos (`truststore`, SSE, `MockTransport`) or existing repo's `httpx` + stdlib retry     | Switching existing `httpx` repos needlessly; `stamina` (logs args at `WARNING`) |
| **Validation**  | `dataclasses` + `tomllib` / `os.environ` (11 ms)      | `msgspec` (0 deps, 18 ms) hot paths; `pydantic` wire/OpenAPI/AI schemas                                  | Pydantic inside pure internal loops                                             |
| **Web / ASGI**  | `http.server` (local tests only)                      | `fastapi` + `granian[uvloop]`; `django` + `granian`; `litestar` (opt-in)                                 | `granian[reload]` in prod; Litestar ships `faker`/`httpx` to prod               |
| **DB / Jobs**   | `sqlite3` (WAL + `closing`, persistent + `to_thread`) | `psycopg[binary,pool]` (`SKIP LOCKED`); `sqlalchemy[asyncio]` + `alembic`; `procrastinate` / Cloud Tasks | Direct `aiosqlite`; solo `pgqueuer` (22 deps / 37 MiB)                          |
| **Logs / OTel** | `logging` (`NullHandler` in libraries)                | `structlog` (0 deps on 3.11+); opt-in `fastapi[opentelemetry]` / OTLP extra                              | Mandatory OTLP HTTP in starters (13 deps incl. `requests`)                      |
| **Auth / Blob** | `hmac`, `secrets`, `hashlib`                          | `pyjwt[crypto]`, `argon2-cffi`, `authlib` (OIDC/OAuth2), `obstore`                                       | `passlib`; `pwdlib` unless migrating legacy bcrypt                              |

## Progressive Guides

- **Golden idioms & anti-patterns** (Before/After code pairs): [examples](references/examples.md)
- **Authoring & maintaining libraries** (`__all__`, PEP 702 deprecations, `lowest-direct` testing, zero side effects): [library-maintenance](references/library-maintenance.md)

## Documentation

- [Google Python Style Guide](https://google.github.io/styleguide/pyguide.html) · [PEP Index](https://peps.python.org/) · Companions: [language](../language.md), [foundation](../foundation/GUIDE.md), [testing](../testing/GUIDE.md), [observability](../observability.md).
