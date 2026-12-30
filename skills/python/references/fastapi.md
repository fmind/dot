---
name: fastapi
description: "Build FastAPI ASGI services with Granian/uvicorn, RFC 9457 errors, auth libs, structured logs, and OTel."
---

# FastAPI

Default framework for Python web APIs with `granian[uvloop]` (preserve `uvicorn` on existing customer repos) layered on [foundation](foundation/GUIDE.md).

## Bootstrap & Layout

- Install `fastapi` directly instead of `fastapi[standard*]` bundles, keeping `granian[reload]` in `--dev` only so `watchfiles` never ships in production.
- Declare direct imports (`pydantic`, `starlette`, `structlog`) explicitly in `pyproject.toml`.
- Wire `<slug> = "<package>:main"` with `create_app(config: Settings)` + `create_default_app()` factory in `src/<package>/__init__.py`, optional async SQLAlchemy lifespan + `/ready` (`503`) in `src/<package>/db.py`, and optional [compose.yaml](../../infra/templates/compose.yaml) for local Postgres.
- Add a `[tasks.dev]` reload task (`uv run --locked granian --interface asgi --factory --reload <package>:create_default_app`), a 3-line `__main__.py` calling `main()`, and `.env.example` listing variable names only (`HOST`, `PORT`, `ENVIRONMENT`, `DATABASE_URL`).

```bash
uv add fastapi 'granian[uvloop]' pydantic pydantic-settings starlette structlog
uv add --dev 'granian[reload]' httpx2 anyio
uv add --optional telemetry 'fastapi[opentelemetry]'  # only when exporting OTLP
```

## Contracts, Security, Logs & SSE

- **Security headers**: Attach headers in pure ASGI middleware AND directly on `500` handlers (`ServerErrorMiddleware` sits outside user middleware).
- **RFC 9457 errors**: Return `application/problem+json` errors per [api-design](../../engineering/references/api-design.md).
- **Auth libraries**: Apply [engineering/web-security](../../engineering/references/web-security.md) using `pyjwt[crypto]` (pinned algorithms) and `authlib` (OIDC/OAuth2).
- **Cloud & password auth**: Use `google-auth` (`google.oauth2.id_token` for Cloud Run/Tasks) and `argon2-cffi` (passwords).
- **Structured logs**: Configure `structlog` JSON on stdout without raw exception locals/secrets, and propagate `_granian` in `log_dictconfig`.
- **Opt-in OTel**: Enable `FASTAPI_OTEL_AUTO_CONFIGURE=true` over `http/protobuf` with `"logs": False` only when exporting traces.
- **Health & OpenAPI**: Keep `/health` dependency-free, bound `/ready` (`SELECT 1`) under one `5s` timeout, and test `app.openapi()` offline with `TestClient` + `httpx2`.
- **Native SSE**: Use `fastapi.sse` (`EventSourceResponse`, `ServerSentEvent`) with `await request.is_disconnected()`.
- **SSE headers**: Set `Cache-Control: no-cache` and `X-Accel-Buffering: no`.
- **Database opt-in**: Add `'sqlalchemy[postgresql-asyncpg]'` (or `psycopg`) + `alembic` per [database-and-jobs](database-and-jobs.md).
- **Integration DB tests**: Gate Docker `testcontainers` runs behind `-m integration --force-enable-socket`.
- **No `from __future__ import annotations`**: Stringized annotations break closure-scoped `Annotated[Dep, Depends(...)]` in `create_app()`.
- **HTML SSR**: Use `jinja2` (`autoescape=True, undefined=StrictUndefined`), per-request nonce CSP, and [tailwind](../../web-frontend/references/tailwind.md).

Pure-ASGI security header middleware (never buffers streaming responses, paired with the same headers on the `500` handler):

```python
class SecurityHeadersMiddleware:
    def __init__(self, app: ASGIApp, *, headers: Mapping[str, str]) -> None:
        self._app = app
        self._headers = tuple((k.encode("ascii"), v.encode("ascii")) for k, v in headers.items())

    async def __call__(self, scope: Scope, receive: Receive, send: Send) -> None:
        if scope["type"] != "http":
            await self._app(scope, receive, send)
            return

        async def send_with_headers(message: Message) -> None:
            if message["type"] == "http.response.start":
                raw = list(message.get("headers", []))
                present = {k.lower() for k, _ in raw}
                raw.extend((k, v) for k, v in self._headers if k not in present)
                await send({**message, "headers": raw})
                return
            await send(message)

        await self._app(scope, receive, send_with_headers)
```
