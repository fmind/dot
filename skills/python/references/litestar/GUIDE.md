---
name: litestar
description: "Build opt-in Litestar ASGI apps when msgspec throughput or built-in HTMX/CSRF plugins earn their keep."
---

# Litestar (Opt-In)

Opt-in ASGI framework when `msgspec`-native JSON throughput (~2x FastAPI on JSON CRUD) or built-in HTMX, CSRF, and rate-limiting plugins outweigh its heavier runtime graph (`faker`, `polyfactory`, `rich-click`, and legacy `httpx` ship in base `litestar`). New APIs default to [fastapi](../fastapi/GUIDE.md) + Granian.

## Workflow

1. **Bootstrap**: follow [bootstrap](references/bootstrap.md) (deps, telemetry, conventions), adding DB or OTel extras only when needed.
1. **Inspect via CLI & lock OpenAPI contract**: run `uv run --locked litestar --app <package>:create_default_app info|routes|schema openapi` (pass `--app` explicitly since `src/<package>/__init__.py` is not autodiscovered). Check in `openapi.json` (from `app.openapi_schema.to_schema()`) and assert equality in an offline pytest test so route and schema drift surface in PR diffs.
1. **Use installed references**: consult `litestar`, `litestar-htmx`, and `litestar-testing` skills when installed, else read `.venv/` source.
1. **Styles**: preserve existing pipelines or compile standalone Tailwind per [tailwind](../../../web-frontend/references/tailwind.md).

## Gotchas

- **Silent `FromQuery` / `Parameter` validation bypass (`2.25.0`)**: wrapping `Annotated[FromQuery[int], Parameter(ge=1, le=50)]` or `FromQuery[Annotated[int, Field(ge=1, le=50)]]` **silently drops all bounds** with zero warning (`limit=999` returns `200`). Always put `Parameter` inside `FromQuery`: `FromQuery[Annotated[int, Parameter(ge=1, le=50)]]`.
- **Explicit handler markers (`2.22-2.25`, required in `3.0`)**: inferred params/DI/bodies emit `LitestarDeprecationWarning` (failing `filterwarnings = ["error"]`). Annotate `FromPath[T]`, `FromQuery[T]`, `FromHeader[T]`, `FromCookie[T]` (`litestar.params`), `NamedDependency[T]` (`litestar.di`), explicit body markers (`JSONBody[T]`, `URLEncodedBody[T]`, `MultipartBody[T]`, `RawBody`), and reserved args (`Request`, `Headers`, `QueryParams`, `RequestCookies`).
- **Keep Pydantic and avoid redundant direct deps**: Litestar ships `msgspec` and `polyfactory` transitively. Declare them only if imported directly, and use `msgspec.Struct` on measured hot paths.
- **HTMX partials**: store fragments in `templates/partials/<feature>-<part>.html`, `{% include %}` in pages, and return via `HTMXTemplate` (`litestar.plugins.htmx`). Import macros `with context` from macros-only files, and avoid `jinja2-fragments`.
- **SSE & LLM streaming**: return `ServerSentEvent` yielding `ServerSentEventMessage` (`litestar.response.sse`), propagate `asyncio.CancelledError` in `finally` to cancel upstream streams, and enforce hard token/time bounds.
- **Wire boundaries & headers**: handle `ValidationException` explicitly to keep field errors in RFC 9457 `application/problem+json` ([api-design](../api-design.md)), attach baseline security headers via `ASGIMiddleware` (not `after_request` closures), bound payloads via `request_max_body_size`, and enforce `RateLimitConfig` or gateway limits ([security-and-auth](../security-and-auth.md)).
- **Static & SSR**: serve content-hashed assets via `create_static_files_router(..., cache_control=CacheControlHeader(max_age=31_536_000, immutable=True, public=True))` + standalone [tailwind](../../../web-frontend/references/tailwind.md). Import `HTMXPlugin`/`HTMXRequest` (`litestar.plugins.htmx`) and `JinjaTemplateEngine` (`litestar.plugins.jinja`, since `litestar.contrib.jinja` is removed in `3.0`). Configure `TemplateConfig(instance=JinjaTemplateEngine.from_environment(Environment(loader=..., autoescape=True, undefined=StrictUndefined)))`, render `{{ csrf_input | safe }}`, and link assets via `url_for("static", file_path=...)`.

## Official Skills & Docs

Upstream: [litestar-org/litestar-skills](https://github.com/litestar-org/litestar-skills) (per [vendor-skills](../../../agent-harnesses/references/vendor-skills.md#workflow)). Docs: [Litestar](https://docs.litestar.dev/latest/) · [release notes](https://docs.litestar.dev/latest/release-notes/) · [GitHub releases](https://github.com/litestar-org/litestar/releases).
