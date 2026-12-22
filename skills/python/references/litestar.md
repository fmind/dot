---
name: litestar
description: "Build opt-in Litestar ASGI apps when msgspec throughput or built-in HTMX/CSRF plugins earn their keep."
---

# Litestar (Opt-In)

Opt-in ASGI framework when `msgspec`-native JSON throughput or built-in HTMX, CSRF, and rate-limiting plugins outweigh its heavier dependency graph.

New APIs default to [fastapi](fastapi/GUIDE.md) plus Granian.

## Workflow

### 1. Bootstrap lean

- Reuse [fastapi bootstrap](fastapi/references/bootstrap.md) for shared ASGI, Granian, telemetry, and DB patterns, swapping only Litestar packages below.
- Base `litestar` ships `TestClient`, `msgspec`, and `polyfactory` (add `[jinja]` only for templates, and OTLP export under `--optional telemetry` with `OpenTelemetryConfig().middleware`).
- Wire `logging_config=None`, `_granian` propagation, SQLAlchemy session `Provide` DI, explicit `sync_to_thread` on sync handlers, and `httpx2.AsyncClient` per [api-client](api-client.md).

```bash
uv add litestar 'granian[uvloop]' pydantic pydantic-settings structlog opentelemetry-api
uv add --dev 'granian[reload]' anyio
```

### 2. Inspect via CLI and lock OpenAPI contract

- Pass `--app` explicitly because `src/<package>/__init__.py` is not autodiscovered.
- Commit `openapi.json` from `app.openapi_schema.to_schema()` and assert equality in an offline pytest test so schema drift appears in PR diffs.

```bash
uv run --locked litestar --app <package>:create_default_app info
uv run --locked litestar --app <package>:create_default_app routes
uv run --locked litestar --app <package>:create_default_app schema openapi
```

### 3. Consult installed references and compile styles

- Read installed `litestar`, `litestar-htmx`, and `litestar-testing` skills when present, or inspect `.venv/` source directly.
- Compile standalone Tailwind per [tailwind](../../web-frontend/references/tailwind.md) when no asset pipeline exists.

## Gotchas

### Parameters, typing, and dependencies

- **Silent `FromQuery` validation bypass**: Put `Parameter` inside `FromQuery[Annotated[int, Parameter(ge=1, le=50)]]`.
- **Avoid broken wrappers**: Wrapping `Annotated[FromQuery[int], Parameter(...)]` or using Pydantic `Field(...)` drops bounds silently.
- **Explicit handler markers**: Annotate `FromPath[T]`, `FromQuery[T]`, `FromHeader[T]`, `FromCookie[T]`, and `NamedDependency[T]` to avoid `LitestarDeprecationWarning`.
- **Explicit body and request args**: Mark `JSONBody[T]`, `RawBody`, `Request`, and `Headers` explicitly, and declare `msgspec` or `polyfactory` directly only when imported.

### Wire boundaries and streaming

- **SSE and LLM streaming**: Return `ServerSentEvent` yielding `ServerSentEventMessage`, propagate `asyncio.CancelledError` in `finally`, and enforce hard token and time bounds.
- **Problem details errors**: Handle `ValidationException` to return RFC 9457 `application/problem+json` per [api-design](../../engineering/references/api-design.md).
- **Security headers and limits**: Attach headers via pure `ASGIMiddleware`, cap bodies with `request_max_body_size`, and enforce `RateLimitConfig` per [security-and-auth](security-and-auth.md).

### SSR, HTMX, and static assets

- **HTMX partials**: Store fragments in `templates/partials/<feature>-<part>.html`, return `HTMXTemplate`, import macros `with context`, and avoid `jinja2-fragments`.
- **Static assets**: Serve content-hashed assets via `create_static_files_router` with immutable `CacheControlHeader` and `url_for("static", file_path=...)`.
- **Plugin imports**: Import `HTMXPlugin` and `HTMXRequest` from `litestar.plugins.htmx`, and `JinjaTemplateEngine` from `litestar.plugins.jinja` instead of removed `litestar.contrib.jinja`.
- **Safe Jinja rendering**: Configure `autoescape=True` and `StrictUndefined`, and render `{{ csrf_input | safe }}` in HTML forms.

## Documentation

- [Litestar](https://docs.litestar.dev/latest/)
- [Litestar release notes](https://docs.litestar.dev/latest/release-notes/)
- [Litestar GitHub releases](https://github.com/litestar-org/litestar/releases)
- [litestar-org/litestar-skills](https://github.com/litestar-org/litestar-skills)
- [vendor-skills](../../agent-harnesses/references/vendor-skills.md#workflow)
- [database](database.md)
- [observability](observability.md)
