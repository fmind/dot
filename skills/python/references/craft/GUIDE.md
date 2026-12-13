---
name: craft
description: "Apply maintainable Python 3.15+ craft, disciplined privacy, token-efficient docs, library floors, and two-boundary error logging."
---

# Python Craft & Library Standards

Write maintainable, 80-20 fast, strictly typed (`ruff` + `ty`) Python that humans and agents navigate easily. Default new apps, CLIs, services, and scripts to Python `3.15+` (`3.14+` only for public PyPI libraries needing `n - 1` consumers), preferring stdlib first and proven packages clearing the floor below.

## Core Principles

- **Maintainability & discoverability**: Group flat domain modules (`models.py`, `signing.py`, `store.py`, `cli.py`) mirrored 1:1 in `tests/test_<module>.py`. Declare explicit `__all__` in `__init__.py` and public modules, require keyword-only booleans, and skip speculative `services/`/`repositories/`/`interfaces/` layers or hidden DI containers (`dishka`).
- **Match ceremony to blast radius**: Keep `< 150` LOC scripts flat with zero custom frameworks or XDG boilerplate unless asked. Keep modules cohesive (`~500` LOC, Ruff `C901 <= 12`, small branch/argument counts), reserving `Protocol` seams, middleware, and RFC 9457 for public or untrusted boundaries.
- **Functional core, imperative shell**: Put pure logic on `@dataclass(slots=True, frozen=True)` values and built-in `frozendict`, pushing HTTP, SQL, env, filesystem, and clocks (`Callable[[], datetime]`, `time.monotonic`) to thin boundaries behind narrow consumer-side `Protocol` interfaces only when earned.
- **Disciplined `_` usage**: Leave cohesive domain helpers un-prefixed so they read naturally and test directly without `SLF001` ignores. Reserve `_` strictly for private class state (`self._conn`, `self._lock`) and tiny non-domain plumbing (`_write_tx`, `_row_to_record`); never export plumbing into `__all__` just to test it.
- **Token-efficient docs & comments**: Put a crisp one-line Google-style docstring on every module, class, method, and function. Omit `Args:`/`Returns:` when obvious; add multi-line notes only for non-obvious contracts, units, or edge cases. Comment only _why_, and write direct `raise ValueError("...")` instead of ceremonial `msg = ...`.
- **80-20 speed**: Use `slots=True`, `frozendict`, `frozenset`/dict indexing, `deque`, SQLite WAL + partial indexes, and `asyncio` strictly for concurrent I/O. Use PEP 810 `lazy import` only on heavy deps or cold CLI subcommands, never ~1 ms stdlib imports or eagerly called `__init__` deps.
- **Two-boundary error logging**: Redact external surfaces (HTTP `500` RFC 9457 with `instance` and `trace_id`, or safe CLI hints with zero tracebacks or secrets). In private stdout JSON logs (`structlog`), emit `error_type`, `trace_id`/`span_id`, safe fields, and locals-free frames (`dir/file.py:line:func`, never `show_locals=True` or raw exception text).

## Library Adoption Floor

Check whether stdlib solves the problem in <= 30 lines without crypto, parser, or protocol risk before adding any dependency.

- **Tier A (Production Runtime)**: Active <= 12 mo, `3.15` wheel (`pure`/`abi3`/`cp315`), >= 2M DL/mo (or official vendor SDK), org or >= 3 contributors, <= 10 transitive deps, typed, permissive OSI license, clean `uv audit`.
- **Tier B (Dev / Test Only)**: Active <= 18 mo, clean under `pytest 9+` + `filterwarnings = ["error"]`, >= 1M DL/mo (or official ecosystem plugin), <= 10 direct deps, ~0 ms unused pytest startup overhead, permissive license.

## Progressive Guides

- **Library floor & decision matrix** (Tier A/B criteria, proven picks, rejected tools): [library-floor](references/library-floor.md)
- **Golden idioms** (Before/After pairs): [examples](references/examples.md)
- **Maintaining libraries** (`__all__`, PEP 702, `lowest-direct`, zero import side effects): [library-maintenance](references/library-maintenance.md)

## Documentation

- [Google Python Style Guide](https://google.github.io/styleguide/pyguide.html)
- [PEP Index](https://peps.python.org/)
- Companion skills: [language](../language.md), [foundation](../foundation/GUIDE.md), [testing](../testing/GUIDE.md), [observability](../observability.md).
