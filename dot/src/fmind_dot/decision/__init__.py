"""Evaluate structured decisions (yes/no, choice, rubric score) with Gemini Decision 1."""

from __future__ import annotations

import argparse
import contextlib
import json
import math
import os
import re
import sys
from collections.abc import Callable, Mapping, Sequence
from pathlib import Path
from typing import Any

from fmind_dot import __version__
from fmind_dot.decision.api import (
    DEFAULT_LOCATION,
    DEFAULT_MODEL,
    DEFAULT_RETRIES,
    DEFAULT_TIMEOUT_SECONDS,
    LOCATION_RE,
    MODEL_RE,
    SCHEMA_VERSION,
    ResolvedRequest,
    _call_decisions_api,
    _classify_api_error,
    _read_active_gcloud_project,
    format_text_output,
    resolve_project,
)
from fmind_dot.decision.inputs import (
    MAX_INLINE_BYTES,
    MAX_OPTIONS,
    MAX_QUESTIONS,
    REQUEST_KEYS,
    OperationalError,
    UsageError,
    collect_blocks,
    load_file_block,
    load_stdin_block,
    load_structured_source,
    parse_choice_flag,
    parse_score_flag,
    parse_yes_no_flag,
    resolve_request_input,
    single_block_to_input,
    validate_questions_mapping,
)

__all__ = [
    "DEFAULT_LOCATION",
    "DEFAULT_MODEL",
    "DEFAULT_RETRIES",
    "DEFAULT_TIMEOUT_SECONDS",
    "FISH_COMPLETION",
    "MAX_INLINE_BYTES",
    "MAX_OPTIONS",
    "MAX_QUESTIONS",
    "SCHEMA_VERSION",
    "OperationalError",
    "ResolvedRequest",
    "UsageError",
    "_call_decisions_api",
    "_classify_api_error",
    "_read_active_gcloud_project",
    "build_parser",
    "format_text_output",
    "main",
    "resolve_project",
]


def _positive_float(value: str) -> float:
    try:
        parsed = float(value)
    except ValueError as error:
        raise argparse.ArgumentTypeError(f"expected a positive number, got {value!r}") from error
    if not math.isfinite(parsed) or parsed <= 0:
        raise argparse.ArgumentTypeError(f"expected a finite positive number, got {value!r}")
    return parsed


def _non_negative_int(value: str) -> int:
    try:
        parsed = int(value)
    except ValueError as error:
        raise argparse.ArgumentTypeError(f"expected a non-negative integer, got {value!r}") from error
    if parsed < 0 or parsed > 10:
        raise argparse.ArgumentTypeError(f"expected an integer between 0 and 10, got {value!r}")
    return parsed


def build_parser() -> argparse.ArgumentParser:
    """Construct the CLI argument parser with zero side effects."""
    epilog = (
        "Project precedence: --project > DECISION_MODEL_PROJECT > active gcloud project > request.project.\n"
        "Output: JSON by default (schema fmind.decision/v1); pass --text for compact human output.\n"
        "Exit codes: 0 success, 1 auth/project/API/runtime error, 2 usage/validation error, 130 SIGINT.\n\n"
        "Examples:\n"
        "  git diff | decision --yes-no 'secrets=Does this diff leak credentials?'\n"
        "  decision report.pdf --choice 'route=Pick queue::billing=Invoices|support=Help'\n"
        "  decision --questions rubric.yaml draft.md\n"
        "  decision --request spec.yaml"
    )
    parser = argparse.ArgumentParser(
        prog="decision",
        description=__doc__,
        epilog=epilog,
        formatter_class=argparse.RawDescriptionHelpFormatter,
        allow_abbrev=False,
        suggest_on_error=True,
    )
    parser.add_argument(
        "inputs",
        nargs="*",
        metavar="FILE",
        help="Input file(s) to evaluate as shared context, or '-' for stdin text (defaults to piped stdin).",
    )
    parser.add_argument(
        "-r",
        "--request",
        metavar="PATH",
        help="Read full JSON/YAML request spec (input/input_file + questions), or '-' for stdin.",
    )
    parser.add_argument(
        "-q",
        "--questions",
        metavar="PATH",
        help="Read questions mapping from a JSON/YAML file (or '-' for stdin when FILE args are given).",
    )
    parser.add_argument(
        "--yes-no",
        action="append",
        default=[],
        metavar="[ID=]QUESTION",
        help="Add a yes/no (noul) question; repeatable.",
    )
    parser.add_argument(
        "--choice",
        action="append",
        default=[],
        metavar="[ID=]QUESTION::OPT[=DESC]|OPT[=DESC]...",
        help="Add a single-select choice question with >=2 options separated by '|'; repeatable.",
    )
    parser.add_argument(
        "--score",
        action="append",
        default=[],
        metavar="[ID=]QUESTION::LEVEL|LEVEL...",
        help="Add an ordered rubric score question with >=2 levels separated by '|'; repeatable.",
    )
    parser.add_argument(
        "--mime-type",
        metavar="TYPE",
        help="Override MIME type for a single input file or stdin (e.g. application/pdf, image/png).",
    )
    parser.add_argument(
        "-p",
        "--project",
        metavar="PROJECT",
        help="GCP project ID [env: DECISION_MODEL_PROJECT, fallback: active gcloud project].",
    )
    parser.add_argument("-m", "--model", metavar="MODEL", help=f"Decision model ID (default: {DEFAULT_MODEL}).")
    parser.add_argument(
        "-l", "--location", metavar="LOCATION", help=f"GCP Agent Platform location (default: {DEFAULT_LOCATION})."
    )
    parser.add_argument(
        "--timeout",
        type=_positive_float,
        default=DEFAULT_TIMEOUT_SECONDS,
        metavar="SECONDS",
        help=f"Request timeout in seconds (default: {DEFAULT_TIMEOUT_SECONDS:g}).",
    )
    parser.add_argument(
        "--retries",
        type=_non_negative_int,
        default=DEFAULT_RETRIES,
        metavar="N",
        help=f"Max retries on transient 429/503/504 errors (default: {DEFAULT_RETRIES}).",
    )
    parser.add_argument("--text", action="store_true", help="Print a compact human-readable summary instead of JSON.")
    parser.add_argument("-v", "--verbose", action="store_true", help="Print redacted progress details to stderr.")
    parser.add_argument(
        "--completion", choices=("fish",), metavar="SHELL", help="Print shell completion script (fish) and exit."
    )
    parser.add_argument("-V", "--version", action="version", version=f"%(prog)s {__version__}")
    return parser


FISH_COMPLETION = """\
# Fish completions for decision (~/.local/bin/decision)
complete -c decision -s h -l help -d 'Show help message and exit'
complete -c decision -s r -l request -r -F -d 'Read full JSON/YAML request spec (or - for stdin)'
complete -c decision -s q -l questions -r -F -d 'Read questions mapping from JSON/YAML file'
complete -c decision -l yes-no -x -d 'Add a yes/no (noul) question ([ID=]QUESTION)'
complete -c decision -l choice -x -d 'Add a choice question ([ID=]QUESTION::OPT[=DESC]|...)'
complete -c decision -l score -x -d 'Add an ordered rubric score question ([ID=]QUESTION::LEVEL|...)'
complete -c decision -l mime-type -x -a 'text/plain text/markdown text/csv application/json application/yaml application/pdf image/png image/jpeg image/webp audio/wav audio/mp3 video/mp4' -d 'Override MIME type for a single input'
complete -c decision -s p -l project -x -d 'GCP project ID (env: DECISION_MODEL_PROJECT)'
complete -c decision -s m -l model -x -a 'gemini-decision-1' -d 'Decision model ID'
complete -c decision -s l -l location -x -a 'global' -d 'GCP Agent Platform location'
complete -c decision -l timeout -x -d 'Request timeout in seconds'
complete -c decision -l retries -x -d 'Max retries on transient 429/503/504 errors'
complete -c decision -l text -d 'Print compact human-readable summary instead of JSON'
complete -c decision -s v -l verbose -d 'Print redacted progress details to stderr'
complete -c decision -l completion -x -a 'fish' -d 'Print shell completion script and exit'
complete -c decision -s V -l version -d 'Show version and exit'
"""


def _resolve_non_empty_option(
    cli_value: str | None,
    *,
    spec_value: Any = None,
    default: str,
    flag: str,
    spec_key: str,
    pattern: re.Pattern[str] | None = None,
) -> str:
    source = flag
    if cli_value is not None:
        cleaned = cli_value.strip()
        if not cleaned:
            raise UsageError(f"{flag} cannot be empty")
    elif spec_value is not None:
        source = f"request {spec_key!r}"
        if not isinstance(spec_value, str) or not spec_value.strip():
            raise UsageError(f"{source} must be a non-empty string")
        cleaned = spec_value.strip()
    else:
        return default
    if pattern is not None and not pattern.fullmatch(cleaned):
        raise UsageError(f"{source} has invalid value {cleaned!r}")
    return cleaned


def _build_request_from_spec(
    args: argparse.Namespace,
    *,
    stdin: Any,
    env: Mapping[str, str] | None,
    gcloud_project_fn: Callable[[], str | None] | None,
) -> ResolvedRequest:
    raw_spec = load_structured_source(args.request, stdin=stdin)
    if not isinstance(raw_spec, Mapping):
        raise UsageError("--request: top-level JSON/YAML value must be a mapping")
    if unknown := sorted(str(k) for k in raw_spec if k not in REQUEST_KEYS):
        raise UsageError(f"--request: unknown keys {', '.join(unknown)}")
    base_dir = None if args.request == "-" else Path(args.request).resolve().parent
    decision_input = resolve_request_input(raw_spec, base_dir=base_dir, mime_override=args.mime_type)
    questions = validate_questions_mapping(raw_spec.get("questions"))
    spec_project = raw_spec.get("project")
    if spec_project is not None and not isinstance(spec_project, str):
        raise UsageError("request 'project' must be a string")
    return ResolvedRequest(
        model=_resolve_non_empty_option(
            args.model,
            spec_value=raw_spec.get("model"),
            default=DEFAULT_MODEL,
            flag="--model",
            spec_key="model",
            pattern=MODEL_RE,
        ),
        project=resolve_project(args.project, spec_project=spec_project, env=env, gcloud_project_fn=gcloud_project_fn),
        location=_resolve_non_empty_option(
            args.location,
            spec_value=raw_spec.get("location"),
            default=DEFAULT_LOCATION,
            flag="--location",
            spec_key="location",
            pattern=LOCATION_RE,
        ),
        decision_input=decision_input,
        questions=questions,
        timeout=args.timeout,
        retries=args.retries,
    )


def _collect_cli_questions(args: argparse.Namespace, *, stdin: Any) -> dict[str, dict[str, Any]]:
    questions: dict[str, dict[str, Any]] = {}
    if args.questions is not None:
        raw_q = load_structured_source(args.questions, stdin=stdin)
        if isinstance(raw_q, Mapping) and set(raw_q) == {"questions"} and isinstance(raw_q["questions"], Mapping):
            raw_q = raw_q["questions"]
        questions.update(validate_questions_mapping(raw_q))
    counter = 1

    def next_id() -> str:
        nonlocal counter
        while f"q{counter}" in questions:
            counter += 1
        qid = f"q{counter}"
        counter += 1
        return qid

    for specs, parser_fn in (
        (args.yes_no, parse_yes_no_flag),
        (args.choice, parse_choice_flag),
        (args.score, parse_score_flag),
    ):
        for spec in specs:
            qid, payload = parser_fn(spec, fallback_id_fn=next_id)
            if qid in questions:
                raise UsageError(f"duplicate question identifier: {qid!r}")
            questions[qid] = payload
    if len(questions) > MAX_QUESTIONS:
        raise UsageError(f"too many questions ({len(questions)}); maximum is {MAX_QUESTIONS}")
    return questions


def _build_resolved_request(
    args: argparse.Namespace,
    *,
    stdin: Any,
    env: Mapping[str, str] | None = None,
    gcloud_project_fn: Callable[[], str | None] | None = None,
) -> ResolvedRequest:
    has_flag_questions = bool(args.yes_no or args.choice or args.score or args.questions)
    if args.request is not None:
        if args.inputs or has_flag_questions:
            raise UsageError("--request cannot be combined with FILE arguments, --questions, or inline question flags")
        return _build_request_from_spec(args, stdin=stdin, env=env, gcloud_project_fn=gcloud_project_fn)
    if not has_flag_questions:
        raise UsageError(
            "at least one question is required (use --yes-no, --choice, --score, --questions, or --request)"
        )
    if args.questions == "-" and (not args.inputs or "-" in args.inputs):
        raise UsageError("cannot read both --questions and input content from stdin ('-')")
    questions = _collect_cli_questions(args, stdin=stdin)
    inputs: list[str] = list(args.inputs)
    if args.mime_type is not None and len(inputs) > 1:
        raise UsageError("--mime-type can only be used with a single FILE or stdin")
    if inputs.count("-") > 1:
        raise UsageError("stdin ('-') can only be specified once")
    if not inputs or (len(inputs) == 1 and inputs[0] == "-"):
        decision_input: str | list[dict[str, Any]] = single_block_to_input(
            load_stdin_block(stdin, mime_override=args.mime_type)[0]
        )
    elif len(inputs) == 1:
        decision_input = single_block_to_input(load_file_block(Path(inputs[0]), mime_override=args.mime_type)[0])
    else:
        decision_input = collect_blocks(
            inputs,
            lambda item: (
                load_stdin_block(stdin, mime_override=None)
                if item == "-"
                else load_file_block(Path(item), mime_override=None)
            ),
        )
    return ResolvedRequest(
        model=_resolve_non_empty_option(
            args.model, default=DEFAULT_MODEL, flag="--model", spec_key="model", pattern=MODEL_RE
        ),
        project=resolve_project(args.project, env=env, gcloud_project_fn=gcloud_project_fn),
        location=_resolve_non_empty_option(
            args.location, default=DEFAULT_LOCATION, flag="--location", spec_key="location", pattern=LOCATION_RE
        ),
        decision_input=decision_input,
        questions=questions,
        timeout=args.timeout,
        retries=args.retries,
    )


def _is_tty(stream: Any) -> bool:
    isatty = getattr(stream, "isatty", None)
    if not callable(isatty):
        return False
    try:
        return bool(isatty())
    except OSError, ValueError:
        return False


def _silence_broken_stdout(out_stream: Any) -> None:
    if out_stream is sys.__stdout__:
        with contextlib.suppress(AttributeError, OSError, ValueError), Path(os.devnull).open("wb") as devnull:
            os.dup2(devnull.fileno(), sys.stdout.fileno())


def _write_or_silence_pipe(out_stream: Any, text: str) -> None:
    try:
        out_stream.write(text)
        out_stream.flush()
    except BrokenPipeError:
        _silence_broken_stdout(out_stream)


def main(
    argv: Sequence[str] | None = None,
    *,
    stdin: Any = None,
    stdout: Any = None,
    stderr: Any = None,
    env: Mapping[str, str] | None = None,
    gcloud_project_fn: Callable[[], str | None] | None = None,
    call_fn: Callable[[ResolvedRequest], dict[str, Any]] | None = None,
) -> int:
    """Run the decision CLI and return a POSIX exit code."""
    in_stream, out_stream, err_stream = stdin or sys.stdin, stdout or sys.stdout, stderr or sys.stderr
    try:
        args = build_parser().parse_args(argv)
    except BrokenPipeError:
        _silence_broken_stdout(sys.stdout)
        return 0
    except SystemExit as exc:
        return exc.code if isinstance(exc.code, int) else 1
    if args.completion == "fish":
        _write_or_silence_pipe(out_stream, FISH_COMPLETION)
        return 0
    try:
        request = _build_resolved_request(args, stdin=in_stream, env=env, gcloud_project_fn=gcloud_project_fn)
        if args.verbose:
            err_stream.write(
                f"decision: model={request.model} project={request.project} "
                f"location={request.location} questions={len(request.questions)}\n"
            )
            err_stream.flush()
        payload = (_call_decisions_api if call_fn is None else call_fn)(request)
        rendered = (
            format_text_output(payload)
            if args.text
            else (
                json.dumps(payload, indent=2, ensure_ascii=False)
                if _is_tty(out_stream)
                else json.dumps(payload, separators=(",", ":"), ensure_ascii=False)
            )
            + "\n"
        )
        _write_or_silence_pipe(out_stream, rendered)
    except KeyboardInterrupt:
        return 130
    except UsageError as error:
        err_stream.write(f"decision: error: {error}\n")
        return 2
    except OperationalError as error:
        err_stream.write(f"decision: error: {error}\n")
        return 1
    except Exception:  # noqa: BLE001 - top-level CLI boundary must redact unexpected errors and return POSIX exit 1
        err_stream.write("decision: error: unexpected failure while evaluating decision.\n")
        return 1
    return 0
