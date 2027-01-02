---
name: python
description: "Python packages, CLIs, FastAPI APIs, PEP 723 scripts: uv, Ruff, ty, pytest, Pydantic, Granian."
---

# Python Engineering

Maintain lean, strictly typed Python packages, CLIs, FastAPI services, and PEP 723 scripts targeting the latest stable Python release.

Prefer stdlib first, and add proven libraries when earned.

## Routing

- **When to pick Python**: Use Python for client-mandated stacks, existing repos, ML/data, or Python-only ecosystems.
- **Personal `fmind` default**: Default personal `fmind` CLIs and APIs to [go](../go/SKILL.md) per [github/bootstrap](../github/references/bootstrap.md#stack-defaults--scale-compass).
- **Routine work**: Skip loading guides for small bugfixes or plain stdlib edits while honoring defaults below.
- **Latest Python default**: Target the latest stable Python release on greenfield repos (adapting only when a customer pins an older runtime).
- **Code-first docs and specs**: Put API docs in PEP 257 docstrings with strict type hints (`python -m pydoc <pkg>`) and behavioral specs in `tests/claims/` via `pytest-claims` instead of sidecar docs sites.
- **Domain defaults**: Use [mlops](../mlops/SKILL.md) for Polars/ML/notebooks, [argparse](references/argparse.md) for CLIs, [script](references/script.md) for PEP 723 tools, and [fastapi](references/fastapi.md) plus Granian for APIs.

## Task guides

<!-- guides:start -->

- [argparse](references/argparse.md): Build stdlib argparse CLIs (plus click/typer deltas) honoring shared CLI contracts.
- [craft](references/craft.md): Apply Python tool-choice matrix, modern Python idioms (lazy import, frozendict, ty, asyncio, Pydantic), HTTP clients, and safe I/O.
- [database-and-jobs](references/database-and-jobs.md): Configure PostgreSQL pools, SQLite WAL concurrency, async Alembic migrations, jobs, and obstore.
- [fastapi](references/fastapi.md): Build FastAPI ASGI services with Granian/uvicorn, RFC 9457 errors, auth libs, structured logs, and OTel.
- [foundation](references/foundation.md): Configure Python layout, uv/Ruff/ty tooling, supply-chain hardening, workspaces, and bootstrap.
- [script](references/script.md): Build standalone PEP 723 single-file Python scripts run via uv run.
- [testing](references/testing.md): Write fast, offline Python tests with pytest, pytest-socket, anyio, and Hypothesis.

<!-- guides:end -->

## Documentation

- [engineering](../engineering/SKILL.md)
- [go](../go/SKILL.md)
- [mlops](../mlops/SKILL.md)
- [agent-frameworks](../agent-frameworks/SKILL.md)
- [web-frontend](../web-frontend/SKILL.md)
- [mise](../mise/SKILL.md)
- [github/bootstrap](../github/references/bootstrap.md)
- [sql](../sql/SKILL.md)
