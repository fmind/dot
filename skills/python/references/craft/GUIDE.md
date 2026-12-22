---
name: craft
description: "Apply maintainable Python craft, disciplined privacy, token-efficient docs, library floors, and two-boundary error logging."
---

# Python Craft & Library Standards

Write maintainable, 80-20 fast, strictly typed (`ruff` + `ty`) Python that humans and agents navigate easily.

Default new apps, CLIs, services, and scripts to the current Python minor in `mise.toml` (`n - 1` only for public PyPI libraries), applying [engineering/craft](../../../engineering/references/craft.md) for shared readability, token-efficiency, Tier A/B floors, and library maintenance standards.

## Core Principles

### Structure and boundaries

- **Python domain layout**: Group flat modules (`models.py`, `signing.py`, `store.py`, `cli.py`) mirrored in `tests/test_<module>.py`, declare `__all__` on public modules, require keyword-only booleans, and skip `dishka`-style DI containers.
- **Python complexity bounds**: Keep modules around `~500` LOC with Ruff `C901 <= 10`, and keep `< 150` LOC scripts flat without custom frameworks or XDG boilerplate.
- **Immutable core values**: Model pure state with `@dataclass(slots=True, frozen=True)` and built-in `frozendict`, injecting clocks via `Callable[[], datetime]` or `time.monotonic` behind narrow `Protocol` boundaries when earned.

### Naming, docs, and comments

- **Disciplined `_` usage**: Reserve `_` strictly for private class state like `self._conn` or `self._lock` and tiny local plumbing, never exporting plumbing into `__all__` just to test it.
- **Google-style docstrings**: Write one-line docstrings on public symbols without obvious `Args:` or `Returns:` blocks, expanding only for non-obvious contracts, units, or edge cases.
- **Direct raises**: Write `raise ValueError("...")` directly instead of ceremonial `msg = ...` variables.

### Performance and error logging

- **80-20 speed**: Favor `slots=True`, `frozendict`, `frozenset`/dict indexing, `deque`, SQLite WAL with partial indexes, and `asyncio` strictly for concurrent I/O.
- **Selective lazy imports**: Apply PEP 810 `lazy import` only on heavy deps or cold CLI subcommands, never ~1 ms stdlib imports or eagerly called `__init__` deps.
- **Redacted external errors**: Emit HTTP `500` RFC 9457 bodies with `instance` and `trace_id` or safe CLI hints without tracebacks or secrets.
- **Structured private logs**: Emit `error_type`, `trace_id`/`span_id`, and locals-free frames formatted as `dir/file.py:line:func` in `structlog` JSON logs, never `show_locals=True` or raw exception text.

## Library Adoption Floor

Check whether stdlib solves the problem in `<= 30` lines without crypto, parser, or protocol risk before adding any dependency, then clear the Tier A or Tier B bar in [library-floor](references/library-floor.md).

## Progressive Guides

- **Library floor & decision matrix** (Tier A/B criteria, proven picks, rejected tools): [library-floor](references/library-floor.md)
- **Golden idioms** (reference snippets): [examples](references/examples.md)
- **Maintaining libraries** (`__all__`, PEP 702, `lowest-direct`, zero import side effects): [library-maintenance](references/library-maintenance.md)

## Documentation

- [Google Python Style Guide](https://google.github.io/styleguide/pyguide.html)
- [PEP Index](https://peps.python.org/)
- [engineering/craft](../../../engineering/references/craft.md)
- [language](../language.md)
- [foundation](../foundation/GUIDE.md)
- [testing](../testing/GUIDE.md)
- [observability](../observability.md)
