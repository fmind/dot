---
name: litestar
description: "Build opt-in Litestar ASGI apps when msgspec throughput or built-in HTMX/CSRF plugins earn their keep."
---

# Litestar (Opt-In)

Opt-in ASGI framework when `msgspec`-native JSON throughput (~2x FastAPI on JSON CRUD) or built-in HTMX, CSRF, and rate-limiting plugins outweigh its heavier runtime graph (`faker`, `polyfactory`, `rich-click`, and legacy `httpx` ship in base `litestar`).

New APIs default to [fastapi](../fastapi/GUIDE.md) plus Granian.

## Workflow

### 1. Bootstrap lean

- Follow [bootstrap](references/bootstrap.md) for dependencies, telemetry, and conventions, adding database or OpenTelemetry extras only when needed.

### 2. Inspect via CLI and lock OpenAPI contract

- Pass `--app` explicitly because `src/<package>/__init__.py` is not autodiscovered.
- Check in `openapi.json` (from `app.openapi_schema.to_schema()`) and assert equality in an offline pytest test so route and schema drift surface in PR diffs.

```bash
uv run --locked litestar --app <package>:create_default_app info
uv run --locked litestar --app <package>:create_default_app routes
uv run --locked litestar --app <package>:create_default_app schema openapi
```

### 3. Consult installed references and compile styles

- Read installed `litestar`, `litestar-htmx`, and `litestar-testing` skills when present, or inspect `.venv/` source directly.
- Preserve existing asset pipelines or compile standalone Tailwind per [tailwind](../../../web-frontend/references/tailwind.md).

## Gotchas

### Parameters, typing, and dependencies

- **Silent `FromQuery` / `Parameter` validation bypass (`2.25.0`)**: Always put `Parameter` inside `FromQuery` (`FromQuery[Annotated[int, Parameter(ge=1, le=50)]]`), because wrapping `Annotated[FromQuery[int], Parameter(ge=1, le=50)]` or `FromQuery[Annotated[int, Field(ge=1, le=50)]]` silently drops all bounds with zero warning (`limit=999` returns `200`).
- **Explicit handler markers (`2.22`-`2.25`, required in `3.0`)**: Annotate `FromPath[T]`, `FromQuery[T]`, `FromHeader[T]`, `FromCookie[T]` (`litestar.params`), `NamedDependency[T]` (`litestar.di`), explicit body markers (`JSONBody[T]`, `URLEncodedBody[T]`, `MultipartBody[T]`, `RawBody`), and reserved args (`Request`, `Headers`, `QueryParams`, `RequestCookies`) so inferred params, DI, and bodies do not emit `LitestarDeprecationWarning` (failing `filterwarnings = ["error"]`).
- **Keep Pydantic and avoid redundant direct deps**: Litestar ships `msgspec` and `polyfactory` transitively, so declare them only if imported directly and use `msgspec.Struct` on measured hot paths.

### Wire boundaries and streaming

- **SSE and LLM streaming**: Return `ServerSentEvent` yielding `ServerSentEventMessage` (`litestar.response.sse`), propagate `asyncio.CancelledError` in `finally` to cancel upstream streams, and enforce hard token and time bounds.
- **Wire boundaries and headers**: Handle `ValidationException` explicitly to keep field errors in RFC 9457 `application/problem+json` ([api-design](../../../engineering/references/api-design.md)), attach baseline security headers via `ASGIMiddleware` (not `after_request` closures), bound payloads via `request_max_body_size`, and enforce `RateLimitConfig` or gateway limits ([security-and-auth](../security-and-auth.md)).

### SSR, HTMX, and static assets

- **HTMX partials**: Store fragments in `templates/partials/<feature>-<part>.html`, use `{% include %}` in pages, return via `HTMXTemplate` (`litestar.plugins.htmx`), import macros `with context` from macros-only files, and avoid `jinja2-fragments`.
- **Static assets**: Serve content-hashed assets via `create_static_files_router(..., cache_control=CacheControlHeader(max_age=31_536_000, immutable=True, public=True))` plus standalone [tailwind](../../../web-frontend/references/tailwind.md), linking assets via `url_for("static", file_path=...)`.
- **SSR and Jinja (`3.0`-safe)**: Import `HTMXPlugin` and `HTMXRequest` (`litestar.plugins.htmx`) and `JinjaTemplateEngine` (`litestar.plugins.jinja`, since `litestar.contrib.jinja` is removed in `3.0`), configure `TemplateConfig(instance=JinjaTemplateEngine.from_environment(Environment(loader=..., autoescape=True, undefined=StrictUndefined)))`, and render `{{ csrf_input | safe }}`.

## Documentation

- [Litestar](https://docs.litestar.dev/latest/)
- [Litestar release notes](https://docs.litestar.dev/latest/release-notes/)
- [Litestar GitHub releases](https://github.com/litestar-org/litestar/releases)
- Upstream official skills: [litestar-org/litestar-skills](https://github.com/litestar-org/litestar-skills) ([vendor-skills](../../../agent-harnesses/references/vendor-skills.md#workflow))
