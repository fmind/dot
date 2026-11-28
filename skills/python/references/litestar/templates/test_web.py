import asyncio
import json
import logging
import socket
import subprocess
import sys
from pathlib import Path
from unittest.mock import create_autospec

import pytest
import structlog
from granian.server import MPServer
from litestar import get, post
from litestar.params import JSONBody
from litestar.testing import AsyncTestClient
from opentelemetry import trace
from opentelemetry.trace import NonRecordingSpan, SpanContext, TraceFlags
from pydantic import BaseModel, SecretStr
from sqlalchemy.exc import SQLAlchemyError

from <package> import (
    Settings,
    __version__,
    check_readiness,
    create_app,
    create_default_app,
    create_server,
    handle_internal_error,
    main,
)
from <package> import __main__ as module_entrypoint
from <package>.telemetry import configure_logging


@pytest.fixture
def anyio_backend() -> str:
    return "asyncio"


@pytest.fixture(autouse=True)
def _isolated_settings_env(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    """Keep developer .env files and ambient service variables out of unit tests."""
    monkeypatch.chdir(tmp_path)
    for variable in ("DATABASE_URL", "CORS_ORIGINS", "ENVIRONMENT", "GOOGLE_CLOUD_PROJECT", "HOST", "PORT"):
        monkeypatch.delenv(variable, raising=False)


class HealthySession:
    async def execute(self, _statement: object) -> None:
        return None


class UnhealthySession:
    def __init__(self, error: Exception) -> None:
        self.error = error

    async def execute(self, _statement: object) -> None:
        raise self.error


class WaitingSession:
    def __init__(self) -> None:
        self.started = asyncio.Event()
        self.cleaned = asyncio.Event()

    async def execute(self, _statement: object) -> None:
        try:
            self.started.set()
            await asyncio.Event().wait()
        finally:
            self.cleaned.set()


def test_cors_is_closed_by_default(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("DATABASE_URL", "postgresql+asyncpg://unavailable.invalid/test")
    app = create_default_app()
    assert app.cors_config
    assert app.cors_config.allow_origins == []
    assert app.request_max_body_size == 1_048_576


@pytest.mark.anyio
async def test_health_headers_and_http_errors() -> None:
    class ItemIn(BaseModel):
        count: int

    @post("/items")
    async def create_item(data: JSONBody[ItemIn]) -> dict[str, int]:
        return {"count": data.count}

    config = Settings(database_url=SecretStr("postgresql+asyncpg://unavailable.invalid/test"), environment="test")
    app = create_app(config)
    app.register(create_item)
    async with AsyncTestClient(app=app) as client:
        ok = await client.get("/health")
        missing = await client.get("/missing")
        invalid = await client.post("/items", json={"count": "bad"})

    assert ok.status_code == 200
    assert ok.json() == {"status": "healthy"}
    assert ok.headers["x-content-type-options"] == "nosniff"
    assert "strict-transport-security" not in ok.headers
    assert missing.status_code == 404
    assert missing.headers["content-type"].startswith("application/problem+json")
    assert invalid.status_code == 400
    assert invalid.headers["content-type"].startswith("application/problem+json")
    assert invalid.json()["errors"]

    prod_cfg = Settings(
        database_url=SecretStr("postgresql+asyncpg://unavailable.invalid/test"), environment="production"
    )
    async with AsyncTestClient(app=create_app(prod_cfg)) as prod_client:
        prod_res = await prod_client.get("/health")
    assert prod_res.headers["strict-transport-security"] == "max-age=31536000; includeSubDomains"


@pytest.mark.anyio
async def test_readiness_success_failure_deadline_and_cancellation() -> None:
    ok = await check_readiness(HealthySession())
    assert ok.status_code == 200

    for error in (SQLAlchemyError("database unavailable"), ConnectionRefusedError("connection refused")):
        failed = await check_readiness(UnhealthySession(error))
        assert failed.status_code == 503

    stalled = WaitingSession()
    timed_out = await check_readiness(stalled, timeout_seconds=0)
    assert timed_out.status_code == 503
    assert stalled.cleaned.is_set()

    cancelled = WaitingSession()
    async with asyncio.timeout(5):
        task = asyncio.create_task(check_readiness(cancelled))
        await cancelled.started.wait()
        task.cancel()
        with pytest.raises(asyncio.CancelledError):
            await task
    assert cancelled.cleaned.is_set()


@pytest.mark.anyio
async def test_readiness_reports_503_when_database_is_unreachable() -> None:
    with socket.socket() as unavailable:
        unavailable.bind(("127.0.0.1", 0))
        port = unavailable.getsockname()[1]
        config = Settings(database_url=SecretStr(f"postgresql+asyncpg://127.0.0.1:{port}/test"), environment="test")
        async with AsyncTestClient(app=create_app(config)) as client:
            response = await client.get("/ready")
    assert response.status_code == 503
    assert response.json() == {"status": "not_ready", "database": "disconnected"}


@pytest.mark.anyio
async def test_internal_error_redacts_body_and_logs_safe_frames(capsys: pytest.CaptureFixture[str]) -> None:
    @get("/boom")
    async def boom() -> dict[str, str]:
        raise RuntimeError("SYNTHETIC_SECRET_MARKER")

    config = Settings(database_url=SecretStr("postgresql+asyncpg://unavailable.invalid/test"), environment="test")
    app = create_app(config)
    app.register(boom)

    async with AsyncTestClient(app=app, raise_server_exceptions=False) as client:
        response = await client.get("/boom")
        span_ctx = SpanContext(trace_id=0x1234, span_id=0x5678, is_remote=False, trace_flags=TraceFlags(0x01))
        with trace.use_span(NonRecordingSpan(span_ctx)):
            traced = await client.get("/boom")

    assert response.status_code == 500
    assert response.headers["content-type"].startswith("application/problem+json")
    assert response.json()["detail"] == "Internal Server Error"
    assert "trace_id" not in response.json()
    assert traced.json()["trace_id"] == f"{0x1234:032x}"
    assert "SYNTHETIC_SECRET_MARKER" not in response.text
    out = capsys.readouterr().out
    assert "SYNTHETIC_SECRET_MARKER" not in out
    records = [json.loads(line) for line in out.strip().splitlines() if line.startswith("{")]
    error_record = next(item for item in records if item.get("message") == "Unhandled internal error")
    assert error_record["error_type"] == "RuntimeError"
    assert any(":boom" in frame for frame in error_record["error_frames"])
    assert callable(handle_internal_error)


def test_logging_redacts_exceptions_and_correlates_spans(
    monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    monkeypatch.setenv("GOOGLE_CLOUD_PROJECT", "example-project")
    configure_logging(level=logging.INFO)
    log = structlog.get_logger("telemetry_test")
    span_ctx = SpanContext(trace_id=0x1234, span_id=0x5678, is_remote=False, trace_flags=TraceFlags(0x01))
    with trace.use_span(NonRecordingSpan(span_ctx)):
        log.info("direct_exc", exc_info=RuntimeError("SECRET_ONE"))
        try:
            raise ValueError("SECRET_TWO")
        except ValueError:
            log.warning("active_exc", exc_info=True)
        log.info("tuple_exc", exc_info=(KeyError, KeyError("SECRET_THREE"), None))

    out = capsys.readouterr().out
    for marker in ("SECRET_ONE", "SECRET_TWO", "SECRET_THREE"):
        assert marker not in out
    lines = [json.loads(line) for line in out.strip().splitlines() if line.startswith("{")]
    events = {item["message"]: item for item in lines}
    assert events["direct_exc"]["error_type"] == "RuntimeError"
    assert events["active_exc"]["error_type"] == "ValueError"
    assert events["active_exc"]["error_frames"]
    assert events["tuple_exc"]["error_type"] == "KeyError"
    assert events["direct_exc"]["trace_id"] == f"{0x1234:032x}"
    assert events["direct_exc"]["logging.googleapis.com/trace"].startswith("projects/example-project/traces/")


def test_server_and_main_entrypoints(monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]) -> None:
    config = Settings(database_url=SecretStr("postgresql+asyncpg://unavailable.invalid/test"), environment="test")
    server = create_server(config)
    assert server.target == "<package>:create_default_app"
    assert server.factory is True

    monkeypatch.delenv("DATABASE_URL", raising=False)
    with pytest.raises(SystemExit) as raised:
        main(["--version"])
    assert raised.value.code == 0
    assert capsys.readouterr().out == f"{__version__}\n"

    monkeypatch.setenv("DATABASE_URL", "postgresql+asyncpg://unavailable.invalid/test")
    fake_server = create_autospec(MPServer, instance=True, spec_set=True)
    monkeypatch.setattr("<package>.create_server", lambda _config: fake_server)
    main([])
    fake_server.serve.assert_called_once_with()


def test_module_entrypoint() -> None:
    assert module_entrypoint.__name__.endswith(".__main__")
    result = subprocess.run(
        [sys.executable, "-m", "<package>", "--version"],
        stdin=subprocess.DEVNULL,
        capture_output=True,
        text=True,
        encoding="utf-8",
        timeout=10,
        check=False,
    )
    assert result.returncode == 0, result.stderr
    assert result.stdout == f"{__version__}\n"
    assert result.stderr == ""
