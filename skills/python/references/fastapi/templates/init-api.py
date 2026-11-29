"""<description>."""

import argparse
from collections.abc import Sequence
from http import HTTPStatus
from typing import TYPE_CHECKING, Literal

import structlog
from fastapi import FastAPI, Request
from fastapi.exceptions import RequestValidationError
from fastapi.middleware.cors import CORSMiddleware
from fastapi.responses import JSONResponse
from pydantic import Field
from pydantic_settings import BaseSettings, SettingsConfigDict
from starlette.exceptions import HTTPException as StarletteHTTPException
from starlette.types import ASGIApp, Message, Receive, Scope, Send

from <package>.telemetry import configure_logging, current_trace_id

if TYPE_CHECKING:
    from granian.server import MPServer, MTServer

    __version__: str

logger = structlog.get_logger()


def __getattr__(name: str) -> str:
    """Resolve package version lazily."""
    if name == "__version__":
        from importlib.metadata import version

        return version("<slug>")
    raise AttributeError(f"module {__name__!r} has no attribute {name!r}")


class Settings(BaseSettings):
    """Runtime settings loaded from environment variables and optional .env."""

    model_config = SettingsConfigDict(env_file=".env", env_file_encoding="utf-8", extra="ignore")

    cors_origins: list[str] = Field(default_factory=list)
    environment: Literal["development", "test", "production"] = "production"
    host: str = "127.0.0.1"
    port: int = 8000


class SecurityHeadersMiddleware:
    """Attach baseline HTTP security headers without buffering streaming responses."""

    def __init__(self, app: ASGIApp, *, hsts: bool) -> None:
        self._app = app
        headers: list[tuple[bytes, bytes]] = [
            (b"x-content-type-options", b"nosniff"),
            (b"referrer-policy", b"strict-origin-when-cross-origin"),
            (b"x-frame-options", b"DENY"),
            (b"permissions-policy", b"camera=(), microphone=(), geolocation=()"),
            (b"content-security-policy", b"default-src 'none'; frame-ancestors 'none'; base-uri 'none'"),
        ]
        if hsts:
            headers.append((b"strict-transport-security", b"max-age=31536000; includeSubDomains"))
        self._headers = tuple(headers)

    async def __call__(self, scope: Scope, receive: Receive, send: Send) -> None:
        if scope["type"] != "http":
            await self._app(scope, receive, send)
            return

        async def send_with_headers(message: Message) -> None:
            if message["type"] == "http.response.start":
                raw = list(message.get("headers", []))
                present = {key.lower() for key, _ in raw}
                for key, value in self._headers:
                    if key not in present:
                        raw.append((key, value))
                message["headers"] = raw
            await send(message)

        await self._app(scope, receive, send_with_headers)


def _problem_response(
    request: Request,
    *,
    status_code: int,
    title: str,
    detail: str,
    headers: dict[str, str] | None = None,
    errors: list[dict[str, object]] | None = None,
    trace_id: str | None = None,
) -> JSONResponse:
    body: dict[str, object] = {
        "type": "about:blank",
        "title": title,
        "status": status_code,
        "detail": detail,
        "instance": request.url.path,
    }
    if errors is not None:
        body["errors"] = errors
    if trace_id is not None:
        body["trace_id"] = trace_id
    return JSONResponse(body, status_code=status_code, headers=headers, media_type="application/problem+json")


async def handle_http_error(request: Request, exc: Exception) -> JSONResponse:
    """Return RFC 9457 Problem Details for HTTP errors while redacting 5xx details."""
    assert isinstance(exc, StarletteHTTPException)  # noqa: S101 - narrows FastAPI handler signature
    try:
        title = HTTPStatus(exc.status_code).phrase
    except ValueError:
        title = "HTTP Error"
    detail = str(exc.detail) if exc.status_code < 500 and exc.detail else title
    if exc.status_code >= 500:
        logger.error("Unhandled HTTP server error", status_code=exc.status_code, path=request.url.path)
    headers = dict(exc.headers) if exc.headers else None
    return _problem_response(request, status_code=exc.status_code, title=title, detail=detail, headers=headers)


async def handle_validation_error(request: Request, exc: Exception) -> JSONResponse:
    """Return RFC 9457 Problem Details with safe field locations for 422 validation errors."""
    assert isinstance(exc, RequestValidationError)  # noqa: S101 - narrows FastAPI handler signature
    fields: list[dict[str, object]] = [
        {"loc": [str(part) for part in err.get("loc", ())], "msg": str(err.get("msg", "Invalid value"))}
        for err in exc.errors()
    ]
    return _problem_response(
        request,
        status_code=422,
        title="Unprocessable Content",
        detail="Request validation failed",
        errors=fields,
    )


async def handle_internal_error(request: Request, exc: Exception) -> JSONResponse:
    """Return redacted RFC 9457 500s and log error_type plus locals-free stack frames."""
    logger.error("Unhandled internal error", path=request.url.path, exc_info=exc)
    return _problem_response(
        request,
        status_code=500,
        title="Internal Server Error",
        detail="Internal Server Error",
        trace_id=current_trace_id(),
    )


def create_app(config: Settings) -> FastAPI:
    """Build a stateless ASGI application with redacted JSON logs and baseline headers."""
    configure_logging()
    app = FastAPI(
        title="<slug>",
        version=__getattr__("__version__"),
        max_body_size=1_048_576,
        # Keep native OTel log export off so raw exception messages and tracebacks never leak.
        telemetry={"logs": False},
    )
    app.add_middleware(
        CORSMiddleware,
        allow_origins=config.cors_origins,
        allow_methods=["GET", "POST", "PUT", "PATCH", "DELETE"],
        allow_headers=["Authorization", "Content-Type"],
    )
    app.add_middleware(SecurityHeadersMiddleware, hsts=config.environment == "production")
    app.add_exception_handler(StarletteHTTPException, handle_http_error)
    app.add_exception_handler(RequestValidationError, handle_validation_error)
    app.add_exception_handler(Exception, handle_internal_error)

    @app.get("/health")
    async def health_check() -> dict[str, str]:
        """Report process liveness without touching external dependencies."""
        return {"status": "healthy"}

    return app


def create_default_app() -> FastAPI:
    """Build the ASGI application from runtime environment settings."""
    return create_app(Settings())


# Granian aliases MPServer or MTServer by interpreter build, which type checkers reject as a type.
def create_server(config: Settings) -> MPServer | MTServer:
    """Configure Granian without starting a worker process."""
    from granian import Granian
    from granian.constants import Interfaces

    target = f"{__name__}:create_default_app"
    return Granian(
        target,
        interface=Interfaces.ASGI,
        port=config.port,
        address=config.host,
        reload=config.environment == "development",
        factory=True,
        # Granian's own logger skips the root JSON handler configure_logging() installs unless it propagates.
        log_dictconfig={"loggers": {"_granian": {"handlers": [], "propagate": True}}},
    )


def build_parser() -> argparse.ArgumentParser:
    """Define CLI flags so --help and --version stay free of runtime side effects."""
    parser = argparse.ArgumentParser(
        prog="<slug>", description="<description>.", allow_abbrev=False, suggest_on_error=True
    )
    parser.add_argument("--version", action="version", version=__getattr__("__version__"))
    return parser


def main(argv: Sequence[str] | None = None) -> None:
    """Entrypoint invoked by the `<slug>` console script or `uv run`."""
    build_parser().parse_args(argv)
    configure_logging()
    config = Settings()
    logger.info(
        "Starting <slug> API server",
        host=config.host,
        port=config.port,
        environment=config.environment,
    )
    create_server(config).serve()
