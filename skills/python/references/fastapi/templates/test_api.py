import json
import logging
import subprocess
import sys
from pathlib import Path
from unittest.mock import create_autospec

import pytest
import structlog
from fastapi.testclient import TestClient
from granian.server import MPServer
from opentelemetry import trace
from opentelemetry.trace import NonRecordingSpan, SpanContext, TraceFlags
from pydantic import BaseModel

from <package> import (
    Settings,
    __version__,
    create_app,
    create_default_app,
    create_server,
    handle_internal_error,
    main,
)
from <package> import __main__ as module_entrypoint
from <package>.telemetry import configure_logging


@pytest.fixture(autouse=True)
def _isolated_settings_env(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    """Keep developer .env files and ambient service variables out of unit tests."""
    monkeypatch.chdir(tmp_path)
    for variable in ("CORS_ORIGINS", "ENVIRONMENT", "GOOGLE_CLOUD_PROJECT", "HOST", "PORT"):
        monkeypatch.delenv(variable, raising=False)


def test_cors_and_body_cap_defaults() -> None:
    app = create_default_app()
    assert app.max_body_size == 1_048_576
    with TestClient(app) as client:
        response = client.get("/health", headers={"Origin": "https://untrusted.example"})
    assert response.status_code == 200
    assert "access-control-allow-origin" not in response.headers


def test_http_and_validation_errors_return_problem_details() -> None:
    class ItemIn(BaseModel):
        count: int

    app = create_app(Settings(environment="test"))

    @app.post("/items")
    async def create_item(item: ItemIn) -> dict[str, int]:
        return {"count": item.count}

    with TestClient(app) as client:
        missing = client.get("/missing")
        invalid = client.post("/items", json={"count": "not-an-int"})

    assert missing.status_code == 404
    assert missing.headers["content-type"].startswith("application/problem+json")
    assert missing.json() == {
        "type": "about:blank",
        "title": "Not Found",
        "status": 404,
        "detail": "Not Found",
        "instance": "/missing",
    }

    assert invalid.status_code == 422
    assert invalid.headers["content-type"].startswith("application/problem+json")
    body = invalid.json()
    assert body["title"] == "Unprocessable Content"
    assert body["instance"] == "/items"
    assert any("count" in err["loc"] for err in body["errors"])


def test_health_headers_and_production_hsts() -> None:
    with TestClient(create_app(Settings(environment="test"))) as test_client:
        res = test_client.get("/health")
    assert res.status_code == 200
    assert res.json() == {"status": "healthy"}
    assert res.headers["x-content-type-options"] == "nosniff"
    assert res.headers["x-frame-options"] == "DENY"
    assert "strict-transport-security" not in res.headers

    with TestClient(create_app(Settings(environment="production"))) as prod_client:
        prod_res = prod_client.get("/health")
    assert prod_res.headers["strict-transport-security"] == "max-age=31536000; includeSubDomains"


def test_internal_error_redacts_body_and_logs_safe_frames(capsys: pytest.CaptureFixture[str]) -> None:
    app = create_app(Settings(environment="test"))

    @app.get("/boom")
    async def boom() -> dict[str, str]:
        raise RuntimeError("SYNTHETIC_SECRET_MARKER")

    with TestClient(app, raise_server_exceptions=False) as client:
        response = client.get("/boom")
        span_ctx = SpanContext(trace_id=0x1234, span_id=0x5678, is_remote=False, trace_flags=TraceFlags(0x01))
        with trace.use_span(NonRecordingSpan(span_ctx)):
            traced = client.get("/boom")

    assert response.status_code == 500
    assert response.headers["content-type"].startswith("application/problem+json")
    assert response.json() == {
        "type": "about:blank",
        "title": "Internal Server Error",
        "status": 500,
        "detail": "Internal Server Error",
        "instance": "/boom",
    }
    assert traced.json()["trace_id"] == f"{0x1234:032x}"
    assert "SYNTHETIC_SECRET_MARKER" not in response.text
    out = capsys.readouterr().out
    assert "SYNTHETIC_SECRET_MARKER" not in out
    records = [json.loads(line) for line in out.strip().splitlines() if line.startswith("{")]
    error_record = next(item for item in records if item.get("message") == "Unhandled internal error")
    assert error_record["severity"] == "ERROR"
    assert error_record["error_type"] == "RuntimeError"
    assert error_record["path"] == "/boom"
    assert any(":boom" in frame for frame in error_record["error_frames"])
    assert callable(handle_internal_error)


def test_logging_redacts_exception_messages_for_all_exc_info_forms(capsys: pytest.CaptureFixture[str]) -> None:
    configure_logging(level=logging.INFO)
    log = structlog.get_logger("telemetry_test")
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


def test_server_targets_the_app_factory() -> None:
    server = create_server(Settings(environment="test"))
    assert server.target == "<package>:create_default_app"
    assert server.factory is True


def test_main_prints_version_and_starts_server(
    monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    with pytest.raises(SystemExit) as raised:
        main(["--version"])
    assert raised.value.code == 0
    assert capsys.readouterr().out == f"{__version__}\n"

    server = create_autospec(MPServer, instance=True, spec_set=True)
    monkeypatch.setattr("<package>.create_server", lambda _config: server)
    main([])
    server.serve.assert_called_once_with()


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
