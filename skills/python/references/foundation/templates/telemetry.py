"""Structured JSON logging with locals-free stack frames and trace correlation."""

import logging
import os
import sys
import traceback
from collections.abc import MutableMapping
from datetime import datetime
from decimal import Decimal
from pathlib import Path
from types import TracebackType
from uuid import UUID

import structlog
from opentelemetry import trace

__all__ = ["configure_logging", "current_trace_id"]

_MAX_ERROR_FRAMES = 12


def _safe_json_default(value: object) -> str:
    if isinstance(value, (Path, UUID, datetime, Decimal)):
        return str(value)
    if isinstance(value, BaseException):
        return type(value).__name__
    raise TypeError(f"Object of type {type(value).__name__} is not JSON serializable")


def _format_safe_frames(tb: TracebackType | None) -> list[str]:
    """Return bounded file:line:function frames without local variables or source lines."""
    if tb is None:
        return []
    frames = traceback.extract_tb(tb)[-_MAX_ERROR_FRAMES:]
    result: list[str] = []
    for frame in frames:
        path = Path(frame.filename)
        label = f"{path.parent.name}/{path.name}" if path.parent.name else path.name
        result.append(f"{label}:{frame.lineno}:{frame.name}")
    return result


def _extract_exception_meta(exc_info: object) -> tuple[str | None, list[str]]:
    if isinstance(exc_info, BaseException):
        return type(exc_info).__name__, _format_safe_frames(exc_info.__traceback__)
    if isinstance(exc_info, tuple) and exc_info and isinstance(exc_info[0], type):
        tb = exc_info[2] if len(exc_info) > 2 and isinstance(exc_info[2], TracebackType) else None
        return exc_info[0].__name__, _format_safe_frames(tb)
    if exc_info is True:
        _, exc, tb = sys.exc_info()
        if exc is not None:
            return type(exc).__name__, _format_safe_frames(tb)
    return None, []


def _format_cloud_event(_: object, __: str, event_dict: MutableMapping[str, object]) -> MutableMapping[str, object]:
    if (level := event_dict.pop("level", None)) is not None:
        event_dict["severity"] = str(level).upper()
    if (event := event_dict.pop("event", None)) is not None:
        event_dict["message"] = event
    if exc_info := event_dict.pop("exc_info", None):
        error_type, frames = _extract_exception_meta(exc_info)
        if error_type is not None:
            event_dict["error_type"] = error_type
        if frames:
            event_dict["error_frames"] = frames
            if event_dict.get("severity") in {"ERROR", "CRITICAL"}:
                event_dict["@type"] = (
                    "type.googleapis.com/google.devtools.clouderrorreporting.v1beta1.ReportedErrorEvent"
                )
    event_dict.pop("exception", None)
    event_dict.pop("stack_info", None)
    span_ctx = trace.get_current_span().get_span_context()
    if span_ctx.is_valid:
        trace_hex = f"{span_ctx.trace_id:032x}"
        span_hex = f"{span_ctx.span_id:016x}"
        event_dict["trace_id"] = trace_hex
        event_dict["span_id"] = span_hex
        event_dict["logging.googleapis.com/spanId"] = span_hex
        event_dict["logging.googleapis.com/trace_sampled"] = bool(span_ctx.trace_flags.sampled)
        if project := os.environ.get("GOOGLE_CLOUD_PROJECT", "").strip():
            event_dict["logging.googleapis.com/trace"] = f"projects/{project}/traces/{trace_hex}"
    return event_dict


def current_trace_id() -> str | None:
    """Return the active 32-hex OpenTelemetry trace ID when a valid span is open."""
    span_ctx = trace.get_current_span().get_span_context()
    return f"{span_ctx.trace_id:032x}" if span_ctx.is_valid else None


def configure_logging(*, level: int = logging.INFO) -> None:
    """Configure structlog and stdlib logging as redacted JSON lines on stdout."""
    structlog.reset_defaults()
    shared_processors: list[structlog.types.Processor] = [
        structlog.contextvars.merge_contextvars,
        structlog.stdlib.add_log_level,
        structlog.processors.TimeStamper(fmt="iso", utc=True, key="time"),
        _format_cloud_event,
    ]
    structlog.configure(
        processors=[*shared_processors, structlog.stdlib.ProcessorFormatter.wrap_for_formatter],
        logger_factory=structlog.stdlib.LoggerFactory(),
        wrapper_class=structlog.make_filtering_bound_logger(level),
        cache_logger_on_first_use=True,
    )
    formatter = structlog.stdlib.ProcessorFormatter(
        foreign_pre_chain=shared_processors,
        processors=[
            structlog.stdlib.ProcessorFormatter.remove_processors_meta,
            structlog.processors.JSONRenderer(default=_safe_json_default),
        ],
    )
    handler = logging.StreamHandler(sys.stdout)
    handler.setFormatter(formatter)
    root = logging.getLogger()
    root.handlers.clear()
    root.addHandler(handler)
    root.setLevel(level)
