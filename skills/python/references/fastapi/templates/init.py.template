"""<description>."""

import argparse
import asyncio
from collections.abc import AsyncGenerator, Awaitable, Sequence
from contextlib import asynccontextmanager
from http import HTTPStatus
from typing import TYPE_CHECKING, Annotated, Literal, Protocol
lazy from importlib.metadata import version as package_version

import structlog
from fastapi import Depends, FastAPI, Request
from fastapi.exceptions import RequestValidationError
from fastapi.middleware.cors import CORSMiddleware
from fastapi.responses import JSONResponse
from pydantic import Field, SecretStr
from pydantic_settings import BaseSettings, SettingsConfigDict
from sqlalchemy import TextClause, text
from sqlalchemy.exc import SQLAlchemyError
from sqlalchemy.ext.asyncio import AsyncSession, async_sessionmaker, create_async_engine
from starlette.exceptions import HTTPException as StarletteHTTPException
from starlette.types import ASGIApp, Message, Receive, Scope, Send
lazy from granian import Granian
lazy from granian.constants import Interfaces

from <package>.telemetry import configure_logging, current_trace_id

if TYPE_CHECKING:
    from granian.server import MPServer, MTServer

    __version__: str

logger = structlog.get_logger()


def __getattr__(name: str) -> str:
    """Resolve package version lazily."""
    if name == "__version__":
        return package_version("<slug>")
    raise AttributeError(f"module {__name__!r} has no attribute {name!r}")


class Settings(BaseSettings):
    """Runtime settings loaded from environment variables and optional .env."""

    model_config = SettingsConfigDict(env_file=".env", env_file_encoding="utf-8", extra="ignore")

    database_url: SecretStr
    cors_origins: list[str] = Field(default_factory=list)
    environment: Literal["development", "test", "production"] = "production"
    host: str = "127.0.0.1"
    port: int = 8000


class ExecutableSession(Protocol):
    """Minimal async session contract used by the readiness probe."""

    def execute(self, statement: TextClause, /) -> Awaitable[object]:
        """Execute a lightweight SQL statement."""
        ...


async def check_readiness(db_session: ExecutableSession, *, timeout_seconds: float = 5.0) -> JSONResponse:
    """Report whether the database dependency can serve traffic."""
    try:
        async with asyncio.timeout(timeout_seconds):
            await db_session.execute(text("SELECT 1"))
        return JSONResponse({"status": "ready", "database": "connected"}, status_code=200)
    except (SQLAlchemyError, OSError) as error:
        # OSError includes TimeoutError; external cancellation must still propagate.
        logger.warning("Readiness check database error", error_type=type(error).__name__)
        return JSONResponse({"status": "not_ready", "database": "disconnected"}, status_code=503)


class SecurityHeadersMiddleware:
    """Attach baseline HTTP security headers without buffering streaming responses."""

    __slots__ = ("_app", "_headers")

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
        """Inject missing security headers into HTTP response start messages."""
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
    """Build an application whose database engine follows its ASGI lifespan."""
    configure_logging()
    engine = create_async_engine(
        config.database_url.get_secret_value(),
        pool_pre_ping=True,
        pool_size=5,
        max_overflow=10,
        pool_recycle=1800,
        # asyncpg syntax; psycopg uses {"options": "-c statement_timeout=10000"}.
        connect_args={"server_settings": {"statement_timeout": "10000"}},
    )
    session_factory = async_sessionmaker(engine, expire_on_commit=False)

    async def provide_db_session() -> AsyncGenerator[AsyncSession]:
        async with session_factory() as session:
            yield session

    @asynccontextmanager
    async def app_lifespan(_: FastAPI) -> AsyncGenerator[None]:
        try:
            yield
        finally:
            await engine.dispose()

    app = FastAPI(
        title="<slug>",
        version=__getattr__("__version__"),
        lifespan=app_lifespan,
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

    @app.get("/ready")
    async def readiness_check(db_session: Annotated[AsyncSession, Depends(provide_db_session)]) -> JSONResponse:
        """Expose the dependency readiness check through HTTP."""
        return await check_readiness(db_session)

    return app


def create_default_app() -> FastAPI:
    """Build the ASGI application from runtime environment settings."""
    return create_app(Settings())


# Granian aliases MPServer or MTServer by interpreter build, which type checkers reject as a type.
def create_server(config: Settings) -> MPServer | MTServer:
    """Configure Granian without starting a worker process."""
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
    parser = argparse.ArgumentParser(prog="<slug>", description="<description>.", allow_abbrev=False)
    parser.add_argument("--version", action="version", version=__getattr__("__version__"))
    return parser


def main(argv: Sequence[str] | None = None) -> None:
    """Entrypoint invoked by the `<slug>` console script or `uv run`."""
    build_parser().parse_args(argv)
    configure_logging()
    config = Settings()
    logger.info(
        "Starting <slug> web server",
        host=config.host,
        port=config.port,
        environment=config.environment,
    )
    create_server(config).serve()
