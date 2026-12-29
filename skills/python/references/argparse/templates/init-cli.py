"""<description>."""

import argparse
import contextlib
import json
import os
import sys
from collections.abc import Sequence
from pathlib import Path
from typing import IO, TYPE_CHECKING, Any, Final, override
lazy from importlib.metadata import version as package_version

__all__ = ["CLIError", "build_parser", "greet", "main", "style", "use_color", "write_json", "write_json_error"]

if TYPE_CHECKING:
    __version__: str

_STYLES: Final[frozendict[str, str]] = frozendict({"bold": "1", "pass": "1;32", "fail": "1;31"})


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
        super().__init__(option_strings=option_strings, dest=dest, default=argparse.SUPPRESS, nargs=0, **kwargs)

    @override
    def __call__(
        self,
        parser: argparse.ArgumentParser,
        namespace: argparse.Namespace,
        values: str | Sequence[object] | None,
        option_string: str | None = None,
    ) -> None:
        del namespace, values, option_string
        sys.stdout.write(f"{__getattr__('__version__')}\n")
        parser.exit()


def use_color(output: IO[str], *, color: str = "auto") -> bool:
    """Return True when ANSI styling is enabled for output."""
    if color == "never":
        return False
    if color == "always":
        return True
    if (py_colors := os.environ.get("PYTHON_COLORS")) in ("0", "1"):
        return py_colors == "1"
    if os.environ.get("NO_COLOR"):
        return False
    if os.environ.get("FORCE_COLOR") not in (None, "", "0") or os.environ.get("CLICOLOR_FORCE") not in (None, "", "0"):
        return True
    return (
        os.environ.get("CLICOLOR") != "0"
        and os.environ.get("TERM") != "dumb"
        and bool(hasattr(output, "isatty") and output.isatty())
    )


def style(text: str, tone: str, *, enabled: bool = True) -> str:
    """Wrap text in an ANSI SGR style when enabled."""
    if not enabled or not text or (code := _STYLES.get(tone)) is None:
        return text
    return f"\x1b[{code}m{text}\x1b[0m"


def write_json(output: IO[str], document: object) -> None:
    """Emit pretty UTF-8 JSON on interactive TTYs and compact JSON on pipes or dumb terminals."""
    tty = bool(hasattr(output, "isatty") and output.isatty() and os.environ.get("TERM") != "dumb")
    output.write(
        json.dumps(document, indent=2 if tty else None, separators=None if tty else (",", ":"), ensure_ascii=False)
        + "\n"
    )


def write_json_error(output: IO[str], error_code: str, message: str, *, hint: str = "") -> None:
    """Emit a structured JSON error envelope on stderr."""
    write_json(output, {"error_code": error_code, "message": message, **({"hint": hint} if hint else {})})


def greet(name: str = "world", *, as_json: bool = False, color: str = "auto") -> None:
    """Print a greeting in plain text or machine-readable JSON."""
    if not name.strip():
        raise ValueError("name must not be empty")
    if as_json:
        write_json(sys.stdout, {"greeting": f"Hello, {name}!"})
        return
    sys.stdout.write(f"Hello, {style(name, 'bold', enabled=use_color(sys.stdout, color=color))}!\n")


def _non_empty_name(value: str) -> str:
    if not value.strip():
        raise argparse.ArgumentTypeError("must not be empty")
    return value


def build_parser() -> argparse.ArgumentParser:
    """Define commands and flags in one place so help and usage errors derive from it."""
    parser = argparse.ArgumentParser(prog="<slug>", description="<description>.", allow_abbrev=False)
    parser.add_argument("--version", action=_VersionAction, help="Print the version and exit")
    parser.add_argument("--color", choices=("auto", "always", "never"), default="auto", help="Control ANSI color")
    parser.add_argument(
        "--no-color", action="store_const", const="never", dest="color", help="Disable ANSI color output"
    )
    cmd = parser.add_subparsers(title="commands", metavar="COMMAND", required=True).add_parser(
        "greet", help="Print a greeting", allow_abbrev=False
    )
    cmd.add_argument("--name", default="world", type=_non_empty_name, help="Name to greet")
    cmd.add_argument("--json", action="store_true", dest="as_json", help="Emit JSON output on stdout")
    cmd.add_argument(
        "--color", choices=("auto", "always", "never"), default=argparse.SUPPRESS, help="Control ANSI color"
    )
    cmd.add_argument(
        "--no-color",
        action="store_const",
        const="never",
        dest="color",
        default=argparse.SUPPRESS,
        help="Disable ANSI color output",
    )
    cmd.set_defaults(handler=lambda a: greet(name=a.name, as_json=bool(getattr(a, "as_json", False)), color=a.color))
    return parser


def main(argv: Sequence[str] | None = None) -> None:
    """Entry point invoked by the `<slug>` console script or `uv run`."""
    as_json, color = False, "auto"
    try:
        args = build_parser().parse_args(sys.argv[1:] if argv is None else argv)
        as_json, color = bool(getattr(args, "as_json", False)), str(args.color)
        args.handler(args)
        sys.stdout.flush()
    except BrokenPipeError:
        if sys.stdout is not None and sys.stdout is sys.__stdout__:
            with contextlib.suppress(OSError, ValueError), Path(os.devnull).open("wb") as devnull:
                os.dup2(devnull.fileno(), sys.stdout.fileno())
    except KeyboardInterrupt as error:
        raise SystemExit(130) from error
    except Exception as error:
        code, hint, msg = ("runtime_error", "", "Command failed. Check inputs and retry.")
        if isinstance(error, CLIError):
            code, hint, msg = error.error_code, error.hint, str(error)
        elif isinstance(error, TimeoutError):
            code, msg = "timeout", "Command timed out. Increase --timeout or retry."
        elif isinstance(error, OSError):
            code, msg = "io_error", f"{type(error).__name__}. Check permissions or paths and retry."
        if as_json:
            write_json_error(sys.stderr, code, msg, hint=hint)
        else:
            suffix = f" ({hint})" if hint else ""
            sys.stderr.write(f"{style('Error:', 'fail', enabled=use_color(sys.stderr, color=color))} {msg}{suffix}\n")
        raise SystemExit(1) from error
