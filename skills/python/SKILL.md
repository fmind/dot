---
name: python
description: "Python packages, CLIs, APIs, PEP 723 scripts: uv, Ruff, ty, pytest, Pydantic, FastAPI, OTel."
---

# Python Engineering

Maintain lean, strictly typed Python packages, CLIs, web services, and PEP 723 scripts using stdlib first and proven libraries when earned.

## Routing

- **Routine work**: Skip loading guides for small bugfixes or plain stdlib edits while honoring defaults below.
- **Craft vs language**: Use [engineering/craft](../engineering/references/craft.md) for shared floors, [craft](references/craft.md) for Python deltas, and [language](references/language.md) for idioms and boundaries.
- **Domain defaults**: Use [mlops](../mlops/SKILL.md) for dataframes and ML, [marimo](../mlops/references/marimo.md) for notebooks, [argparse](references/argparse/GUIDE.md) with [cli-contracts](../engineering/references/cli-contracts.md) for CLIs, and [fastapi](references/fastapi/GUIDE.md) plus Granian for APIs.

## Task guides

<!-- guides:start -->

- [api-client](references/api-client.md): Build typed Python HTTPX2 clients with bounded pagination and stdlib retries.
- [argparse](references/argparse/GUIDE.md): Design CLI contracts (streams, exits, JSON) and build stdlib argparse CLIs with Fish completions.
- [async](references/async.md): Build asyncio/AnyIO concurrency with TaskGroup cancellation, loop_factory, bounded pools, and SIGTERM drain.
- [craft](references/craft.md): Apply Python craft deltas, flat layout, immutables, Google docstrings, and stdlib-first Tier A/B library floor.
- [database-and-jobs](references/database-and-jobs.md): Configure PostgreSQL pools, SQLite WAL concurrency, async Alembic migrations, Postgres queues, Cloud Tasks, and obstore.
- [fastapi](references/fastapi/GUIDE.md): Build FastAPI ASGI services with Granian, RFC 9457 errors, native SSE, opt-in OTel, and httpx2 testing.
- [foundation](references/foundation/GUIDE.md): Configure Python package layout, uv/Ruff/ty tooling, supply-chain hardening, workspaces, and library releases.
- [language](references/language.md): Apply modern Python idioms, strict ty typing, exception chaining, subprocess bounds, and atomic file I/O.
- [observability](references/observability.md): Instrument Python services with structlog JSON, locals-free stack frames, and opt-in OpenTelemetry OTLP.
- [performance](references/performance.md): Profile Python CPU/memory and benchmark CLIs/HTTP with hyperfine, oha, Locust, and stdlib profiling.sampling.
- [pydantic](references/pydantic.md): Typed validation, serialization, and settings boundaries with Pydantic and msgspec.
- [script](references/script/GUIDE.md): Build standalone PEP 723 single-file Python scripts run via uv run.
- [security-and-auth](references/security-and-auth.md): Implement OIDC/OAuth2, JWT, Argon2id, webhook HMAC, CSRF, and HTTP security headers.
- [testing](references/testing/GUIDE.md): Write Python tests with pytest, Hypothesis profiles, Schemathesis, mutation probes, and acceptance specs.

<!-- guides:end -->

## Documentation

- [engineering](../engineering/SKILL.md)
- [go](../go/SKILL.md)
- [mlops](../mlops/SKILL.md)
- [agent-frameworks](../agent-frameworks/SKILL.md)
- [web-frontend](../web-frontend/SKILL.md)
- [mise](../mise/SKILL.md)
- [bootstrap](../github/references/bootstrap.md)
- [fmind-repositories](../fmind-repositories/SKILL.md)
- [sql](../sql/SKILL.md)
