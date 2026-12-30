"""<description>."""

import argparse
import contextlib
import json
import os
import sys
from collections.abc import Sequence
from pathlib import Path
from typing import IO, TYPE_CHECKING, Any, override
lazy from importlib.metadata import version as package_version

__all__ = ["CLIError", "__version__", "build_parser", "greet", "main", "write_json"]

if TYPE_CHECKING:
    __version__: str


def __getattr__(name: str) -> str:
    """Resolve package version lazily so normal startup skips importlib.metadata."""
    if name == "__version__":
        return package_version("<slug>")
    raise AttributeError(f"module {__name__!r} has no attribute {name!r}")


class CLIError(Exception):
    """Operational failure carrying a safe message, error code, and recovery hint."""

    def __init__(self, message: str, *, error_code: str = "runtime_error", hint: str = "") -> None:
        """Store diagnostic message, stable machine error code, and optional recovery hint."""
        super().__init__(message)
        self.error_code, self.hint = error_code, hint


class _VersionAction(argparse.Action):
    def __init__(self, option_strings: Sequence[str], dest: str = argparse.SUPPRESS, **kwargs: Any) -> None:
        super().__init__(option_strings, dest=dest, default=argparse.SUPPRESS, nargs=0, **kwargs)

    @override
    def __call__(self, parser: argparse.ArgumentParser, *_args: object, **_kwargs: object) -> None:
        sys.stdout.write(f"{__getattr__('__version__')}\n")
        parser.exit()


def write_json(output: IO[str], document: object) -> None:
    """Emit pretty UTF-8 JSON on interactive TTYs and compact JSON on pipes or dumb terminals."""
    tty = output.isatty() and os.environ.get("TERM") != "dumb"
    output.write(
        json.dumps(document, indent=2 if tty else None, separators=None if tty else (",", ":"), ensure_ascii=False)
        + "\n"
    )


def greet(name: str = "world", *, as_json: bool = False) -> None:
    """Print a greeting in plain text or machine-readable JSON."""
    if not name.strip():
        raise ValueError("name must not be empty")
    if as_json:
        write_json(sys.stdout, {"greeting": f"Hello, {name}!"})
        return
    sys.stdout.write(f"Hello, {name}!\n")


def _non_empty(value: str) -> str:
    if not value.strip():
        raise argparse.ArgumentTypeError("must not be empty")
    return value


def build_parser() -> argparse.ArgumentParser:
    """Define commands and flags in one place so help and usage errors derive from it."""
    parser = argparse.ArgumentParser(prog="<slug>", description=__doc__, allow_abbrev=False)
    parser.add_argument("--version", action=_VersionAction, help="Print the version and exit")
    cmd = parser.add_subparsers(title="commands", metavar="COMMAND", required=True).add_parser(
        "greet", help="Print a greeting", allow_abbrev=False
    )
    cmd.add_argument("--name", default="world", type=_non_empty, help="Name to greet")
    cmd.add_argument("--json", action="store_true", dest="as_json", help="Emit JSON output on stdout")
    cmd.set_defaults(handler=lambda a: greet(name=a.name, as_json=bool(getattr(a, "as_json", False))))
    return parser


def main(argv: Sequence[str] | None = None) -> None:
    """Entry point invoked by the `<slug>` console script or `uv run`."""
    as_json = False
    try:
        args = build_parser().parse_args(argv)
        as_json = bool(getattr(args, "as_json", False))
        args.handler(args)
        sys.stdout.flush()
    except BrokenPipeError:
        if sys.stdout is not None and sys.stdout is sys.__stdout__:
            with contextlib.suppress(OSError, ValueError), Path(os.devnull).open("wb") as devnull:
                os.dup2(devnull.fileno(), sys.stdout.fileno())
    except KeyboardInterrupt as error:
        raise SystemExit(130) from error
    except Exception as error:
        match error:
            case CLIError():
                code, hint, msg = error.error_code, error.hint, str(error)
            case TimeoutError():
                code, hint, msg = "timeout", "", "Command timed out. Increase --timeout or retry."
            case OSError():
                code, hint, msg = "io_error", "", f"{type(error).__name__}. Check permissions or paths and retry."
            case _:
                code, hint, msg = "runtime_error", "", "Command failed. Check inputs and retry."
        if as_json:
            write_json(sys.stderr, {"error_code": code, "message": msg, **({"hint": hint} if hint else {})})
        else:
            sys.stderr.write(f"Error: {msg}{f' ({hint})' if hint else ''}\n")
        raise SystemExit(1) from error
