---
name: python
description: "Python packages, CLIs, APIs, PEP 723 scripts: uv, Ruff, ty, pytest, Pydantic, FastAPI, Django, Litestar, OTel."
---

# Python Engineering

Maintain lean, strictly typed Python packages, CLIs, web services, and PEP 723 scripts using stdlib first, mainstream well-maintained libraries when earned, and existing repo conventions.

## Routing

### Loading guides

- **Routine work**: Skip loading guides for small bugfixes or plain stdlib scripts.
- **New services or strict contracts**: Load only the needed guides below (`craft`, `language`, `testing`, plus the matching domain guide) for non-obvious Python or library work.

### Stack defaults

- **Data and ML**: Use [mlops](../mlops/SKILL.md) for dataframes and machine learning workflows.
- **CLIs**: Follow [cli-contracts](../engineering/references/cli-contracts.md) with [argparse](references/argparse/GUIDE.md) for command-line tools.
- **Web APIs and UIs**: Default to [fastapi](references/fastapi/GUIDE.md) plus Granian for APIs, [django](references/django/GUIDE.md) for ORM monoliths, [litestar](references/litestar.md) for opt-in `msgspec` or HTMX, and [ui](references/ui.md) for Gradio or NiceGUI.

## Task guides

<!-- guides:start -->

- [api-client](references/api-client.md): Build typed Python HTTPX2 clients with bounded pagination and stdlib retries.
- [argparse](references/argparse/GUIDE.md): Design CLI contracts (streams, exits, JSON) and build stdlib argparse CLIs.
- [async](references/async.md): Build asyncio/AnyIO concurrency with TaskGroup cancellation, loop_factory, bounded pools, and SIGTERM drain.
- [craft](references/craft/GUIDE.md): Apply maintainable Python craft, disciplined privacy, token-efficient docs, library floors, and two-boundary error logging.
- [database](references/database.md): Configure PostgreSQL pools, SQLite WAL concurrency, and async Alembic migrations.
- [django](references/django/GUIDE.md): Build Django applications with ORM, admin, authentication, Granian serving, and native testing.
- [fastapi](references/fastapi/GUIDE.md): Build FastAPI ASGI services with Granian, RFC 9457 errors, native SSE, opt-in OTel, and httpx2 testing.
- [foundation](references/foundation/GUIDE.md): Configure Python package layout, PyPI metadata, uv/Ruff/ty tooling, workspaces, and project scaffolding.
- [jobs-and-storage](references/jobs-and-storage.md): Configure Python Postgres queues, Procrastinate, Cloud Tasks, and obstore object storage.
- [language](references/language.md): Apply modern Python idioms, strict ty typing, exception chaining, subprocess bounds, and atomic file I/O.
- [litestar](references/litestar.md): Build opt-in Litestar ASGI apps when msgspec throughput or built-in HTMX/CSRF plugins earn their keep.
- [observability](references/observability.md): Instrument Python services with structlog JSON, locals-free stack frames, and opt-in OpenTelemetry OTLP.
- [performance](references/performance.md): Profile Python CPU/memory and benchmark CLIs/HTTP with hyperfine, oha, Locust, and stdlib profiling.sampling.
- [pydantic](references/pydantic.md): Typed validation, serialization, and settings boundaries with Pydantic and msgspec.
- [script](references/script/GUIDE.md): Build standalone PEP 723 single-file Python scripts run via uv run.
- [security-and-auth](references/security-and-auth.md): Implement OIDC/OAuth2, JWT, Argon2id, webhook HMAC, CSRF, and HTTP security headers.
- [testing](references/testing/GUIDE.md): Write Python tests with pytest, fixtures, property, mutation, and black-box acceptance specs.
- [ui](references/ui.md): Build Gradio model demos and NiceGUI dashboards or browser utilities.

<!-- guides:end -->

## Documentation

- [engineering](../engineering/SKILL.md)
- [go](../go/SKILL.md)
- [mlops](../mlops/SKILL.md)
- [agent-frameworks](../agent-frameworks/SKILL.md)
- [web-frontend](../web-frontend/SKILL.md)
- [mise](../mise/SKILL.md)
- [bootstrap](../github/references/bootstrap.md)
- [sql](../sql/SKILL.md)
