"""GCP project resolution, Vertex AI Decisions API calls, error redaction, and text formatting."""

from __future__ import annotations

import contextlib
import io
import math
import os
import re
import shutil
import subprocess
from collections.abc import Callable, Generator, Mapping
from dataclasses import dataclass
from typing import Any

from fmind_dot.decision.inputs import OperationalError

SCHEMA_VERSION = "fmind.decision/v1"
DEFAULT_MODEL = "gemini-decision-1"
DEFAULT_LOCATION = "global"
DEFAULT_TIMEOUT_SECONDS = 30.0
DEFAULT_RETRIES = 2

_PROJECT_RE = re.compile(r"^[a-z][a-z0-9-]{4,28}[a-z0-9]$")
LOCATION_RE = re.compile(r"^[a-z][a-z0-9-]{0,30}[a-z0-9]$")
MODEL_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$")
_AMBIENT_KEY_VARS = ("GOOGLE_API_KEY", "GEMINI_API_KEY")


@dataclass(frozen=True)
class ResolvedRequest:
    """Validated Decisions API request ready for execution."""

    model: str
    project: str
    location: str
    decision_input: str | list[dict[str, Any]]
    questions: dict[str, dict[str, Any]]
    timeout: float
    retries: int


def _validate_project_id(source: str, value: str) -> str:
    cleaned = value.strip()
    if not cleaned:
        raise OperationalError(f"{source} is set but empty; pass a valid GCP project ID.")
    if not _PROJECT_RE.fullmatch(cleaned):
        raise OperationalError(f"{source} has invalid GCP project ID {cleaned!r}.")
    return cleaned


def resolve_project(
    cli_project: str | None,
    *,
    spec_project: str | None = None,
    env: Mapping[str, str] | None = None,
    gcloud_project_fn: Callable[[], str | None] | None = None,
) -> str:
    """Resolve GCP project: CLI > DECISION_MODEL_PROJECT > active gcloud project > request.project."""
    environ = os.environ if env is None else env
    for source, value in (
        ("--project", cli_project),
        ("DECISION_MODEL_PROJECT", environ.get("DECISION_MODEL_PROJECT")),
    ):
        if value is not None:
            return _validate_project_id(source, value)

    probe = _read_active_gcloud_project if gcloud_project_fn is None else gcloud_project_fn
    gcloud_project = probe()
    if gcloud_project:
        cleaned = gcloud_project.strip()
        if cleaned and cleaned != "(unset)":
            return _validate_project_id("active gcloud project", cleaned)

    if spec_project is not None:
        return _validate_project_id("request.project", spec_project)

    raise OperationalError(
        "No GCP project configured. Pass --project, export DECISION_MODEL_PROJECT, "
        "or set an active project with 'gcloud config set project <PROJECT>'."
    )


def _read_active_gcloud_project() -> str | None:
    gcloud_bin = shutil.which("gcloud")
    if gcloud_bin is None:
        return None
    try:
        completed = subprocess.run(  # noqa: S603 - PATH-resolved gcloud binary, fixed argv, shell=False
            [gcloud_bin, "config", "get-value", "core/project", "--quiet"],
            check=False,
            stdin=subprocess.DEVNULL,
            capture_output=True,
            text=True,
            timeout=5.0,
        )
    except (OSError, subprocess.TimeoutExpired) as error:
        raise OperationalError(
            "Failed to query active gcloud project. Set --project or DECISION_MODEL_PROJECT."
        ) from error
    if completed.returncode != 0:
        return None
    value = completed.stdout.strip()
    if not value or value == "(unset)":
        return None
    return value


def _classify_api_error(error: Exception, *, request: ResolvedRequest) -> OperationalError:
    status_code = getattr(error, "status_code", None)
    if status_code is None:
        status_code = getattr(error, "code", None)
    error_name = type(error).__name__
    lowered = str(error).lower()

    if error_name in {"DefaultCredentialsError", "RefreshError"} or status_code == 401:
        return OperationalError(
            "GCP authentication failed. Run 'dot login gcp' (or 'gcloud auth application-default login') and retry."
        )
    if status_code == 403 or error_name == "PermissionDeniedError":
        if "has not been used" in lowered or "is disabled" in lowered or "service_disabled" in lowered:
            return OperationalError(
                f"Agent Platform API (aiplatform.googleapis.com) is disabled in project {request.project!r}. "
                "Enable it or select another project via --project / DECISION_MODEL_PROJECT."
            )
        return OperationalError(
            f"Permission denied in project {request.project!r} (location {request.location!r}). "
            "Check IAM roles and ADC scopes ('dot login gcp')."
        )
    if status_code == 404 or error_name == "NotFoundError":
        return OperationalError(
            f"Model {request.model!r} or the Decisions endpoint is unavailable in project {request.project!r} "
            f"(location {request.location!r}). Verify model access or location."
        )
    if status_code == 429 or error_name == "RateLimitError":
        return OperationalError(
            f"Quota or rate limit exceeded in project {request.project!r}. Retry later or check quota."
        )
    if status_code in {400, 422} or error_name in {"BadRequestError", "UnprocessableEntityError"}:
        return OperationalError(
            f"Decisions API rejected the request (HTTP {status_code or 400}). Verify question criteria and input format."
        )
    if status_code in {500, 502, 503, 504} or error_name in {"InternalServerError", "ServiceUnavailableError"}:
        return OperationalError(
            f"Agent Platform returned a server error (HTTP {status_code or 503}). Retry or raise --retries."
        )
    if "timeout" in error_name.lower() or "timed out" in lowered:
        return OperationalError(
            f"Decisions API request timed out after {request.timeout:g}s. Check connectivity or raise --timeout."
        )
    if "connect" in error_name.lower() or isinstance(error, OSError):
        return OperationalError(
            "Cannot reach Agent Platform endpoint (aiplatform.googleapis.com). Check network connectivity."
        )
    return OperationalError(
        f"Decisions API call failed ({error_name}) for project {request.project!r} and model {request.model!r}."
    )


def _dump_model(obj: Any) -> Any:
    if obj is None:
        return None
    if hasattr(obj, "model_dump"):
        return obj.model_dump(mode="json", exclude_none=True)
    if isinstance(obj, Mapping):
        return {k: _dump_model(v) for k, v in obj.items() if v is not None}
    if isinstance(obj, list):
        return [_dump_model(item) for item in obj]
    return obj


@contextlib.contextmanager
def _without_ambient_api_keys() -> Generator[None]:
    saved = {name: os.environ.pop(name) for name in _AMBIENT_KEY_VARS if name in os.environ}
    try:
        yield
    finally:
        os.environ.update(saved)


def _call_decisions_api(request: ResolvedRequest) -> dict[str, Any]:
    if not LOCATION_RE.fullmatch(request.location):
        raise OperationalError(f"Invalid GCP location {request.location!r}.")
    if not MODEL_RE.fullmatch(request.model):
        raise OperationalError(f"Invalid decision model ID {request.model!r}.")
    from google import genai
    from google.genai import types

    http_options = types.HttpOptions(
        timeout=max(1, int(request.timeout * 1000)),
        retry_options=types.HttpRetryOptions(
            attempts=request.retries + 1,
            initial_delay=0.5,
            max_delay=8.0,
            exp_base=2.0,
            jitter=1.0,
            http_status_codes=[429, 503, 504],
        ),
    )
    try:
        # Neutralize ambient AI Studio keys so genai.Client strictly uses GCP ADC and emits no stdout warning.
        with _without_ambient_api_keys(), contextlib.redirect_stdout(io.StringIO()):
            client = genai.Client(
                enterprise=True,
                project=request.project,
                location=request.location,
                http_options=http_options,
            )
        # google-genai Decision 1 stubs reject plain dict/list payloads accepted by the SDK at runtime.
        response = client.decisions.create(
            model=request.model,
            input=request.decision_input,  # ty: ignore[invalid-argument-type]
            questions=request.questions,  # ty: ignore[invalid-argument-type]
            timeout=request.timeout,
        )
    except Exception as error:
        raise _classify_api_error(error, request=request) from error

    answers_raw = getattr(response, "answers", None)
    answers: dict[str, Any] = {}
    if isinstance(answers_raw, Mapping):
        for qid, ans in answers_raw.items():
            answers[str(qid)] = _dump_model(ans)

    return {
        "schema": SCHEMA_VERSION,
        "model": request.model,
        "project": request.project,
        "location": request.location,
        "answers": answers,
        "prompt_feedback": _dump_model(getattr(response, "prompt_feedback", None)),
        "usage": _dump_model(getattr(response, "usage", None)),
    }


def _is_number(value: object) -> bool:
    return isinstance(value, (int, float)) and not isinstance(value, bool) and math.isfinite(value)


def _format_answer_line(qid: str, ans: Any) -> str:
    if not isinstance(ans, Mapping):
        return f"{qid}: {ans}"
    atype, conf = ans.get("type"), ans.get("confidence")
    conf_str = f" (confidence {conf:.2f})" if _is_number(conf) else ""
    if atype == "noul":
        prob = ans.get("noul")
        return (
            f"{qid}: {'yes' if prob >= 0.5 else 'no'} ({prob:.2f}){conf_str}"
            if _is_number(prob)
            else f"{qid}: {ans}{conf_str}"
        )
    if atype == "choice":
        choice, probs = ans.get("choice", ""), ans.get("probabilities")
        win_prob = probs.get(choice) if isinstance(probs, Mapping) else None
        prob_str = f" ({win_prob:.2f})" if _is_number(win_prob) else ""
        return f"{qid}: {choice}{prob_str}{conf_str}"
    if atype == "score":
        score = ans.get("score")
        score_str = f"{score:.2f}" if _is_number(score) else str(score)
        return f"{qid}: score {score_str}{conf_str}"
    return f"{qid}: {ans}"


def format_text_output(payload: Mapping[str, Any]) -> str:
    """Format a compact human-readable summary of decision answers."""
    answers = payload.get("answers")
    lines = [_format_answer_line(qid, ans) for qid, ans in answers.items()] if isinstance(answers, Mapping) else []
    if isinstance(feedback := payload.get("prompt_feedback"), Mapping) and feedback:
        lines.append(f"prompt_feedback: {feedback.get('block_reason') or feedback}")
    if isinstance(usage := payload.get("usage"), Mapping) and isinstance(
        in_tokens := usage.get("total_input_tokens"), int
    ):
        cached = usage.get("total_cached_tokens")
        cache_note = f", cached {cached}" if isinstance(cached, int) and cached > 0 else ""
        lines.append(f"tokens: {in_tokens} input{cache_note}")
    return "\n".join(lines or ["No decision answers returned."]) + "\n"
