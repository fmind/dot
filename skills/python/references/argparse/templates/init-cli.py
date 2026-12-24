"""<description>."""

import argparse
import contextlib
import json
import os
import sys
from collections.abc import Sequence
from pathlib import Path
from typing import IO, TYPE_CHECKING, Any, Final, NoReturn, override
lazy from importlib.metadata import version as package_version

__all__ = ["CLIError", "build_parser", "greet", "main", "style", "use_color", "write_json", "write_json_error"]

if TYPE_CHECKING:
    __version__: str

_STYLES: Final[frozendict[str, str]] = frozendict(
    {
        "bold": "1",
        "dim": "2",
        "header": "1;34",
        "pass": "1;32",
        "warn": "1;33",
        "fail": "1;31",
        "accent": "36",
    }
)


def __getattr__(name: str) -> str:
    """Resolve package version lazily so normal startup skips importlib.metadata."""
    if name == "__version__":
        return package_version("<slug>")
    raise AttributeError(f"module {__name__!r} has no attribute {name!r}")


class CLIError(Exception):
    """Operational failure carrying a safe, redacted recovery message."""

    def __init__(self, message: str, *, error_code: str = "runtime_error", hint: str = "") -> None:
        """Store a safe diagnostic, stable machine error code, and optional recovery hint."""
        super().__init__(message)
        self.error_code = error_code
        self.hint = hint


class _VersionAction(argparse.Action):
    """Print package version lazily without paying metadata cost on every command."""

    # Forward standard argparse Action kwargs (such as `help`) without shadowing builtins.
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


class _JSONArgumentParser(argparse.ArgumentParser):
    """Emit structured JSON usage errors on stderr when --json is active."""

    @override
    def error(self, message: str) -> NoReturn:
        write_json_error(sys.stderr, "usage_error", message, hint=f"Run {self.prog} --help for usage.")
        self.exit(2)


def _env_truthy(name: str) -> bool:
    return os.environ.get(name) not in (None, "", "0")


def _env_color(output: IO[str]) -> bool:
    if (py_colors := os.environ.get("PYTHON_COLORS")) in ("0", "1"):
        return py_colors == "1"
    if os.environ.get("NO_COLOR"):
        return False
    if _env_truthy("FORCE_COLOR") or _env_truthy("CLICOLOR_FORCE"):
        return True
    if os.environ.get("CLICOLOR") == "0" or os.environ.get("TERM") == "dumb":
        return False
    return bool(hasattr(output, "isatty") and output.isatty())


def use_color(output: IO[str], *, no_color: bool = False, color: str = "auto") -> bool:
    """Enable ANSI styling honoring --no-color, --color=auto|always|never, PYTHON_COLORS, NO_COLOR, FORCE_COLOR, CLICOLOR, and TERM=dumb."""
    if no_color or color == "never":
        return False
    if color == "always":
        return True
    return _env_color(output)


def style(text: str, tone: str, *, enabled: bool = True) -> str:
    """Wrap text in a standard ANSI SGR style when enabled."""
    if not enabled or not text or (code := _STYLES.get(tone)) is None:
        return text
    return f"\x1b[{code}m{text}\x1b[0m"


def write_json(output: IO[str], document: object) -> None:
    """Emit pretty UTF-8 JSON on interactive terminals and compact single-line JSON on pipes or dumb terminals."""
    interactive = bool(hasattr(output, "isatty") and output.isatty() and os.environ.get("TERM") != "dumb")
    separators = None if interactive else (",", ":")
    output.write(
        json.dumps(document, indent=2 if interactive else None, separators=separators, ensure_ascii=False) + "\n"
    )


def write_json_error(output: IO[str], error_code: str, message: str, *, hint: str = "") -> None:
    """Emit a structured JSON error envelope on stderr."""
    payload: dict[str, str] = {"error_code": error_code, "message": message}
    if hint:
        payload["hint"] = hint
    write_json(output, payload)


def _parser_flag_specs(
    parser: argparse.ArgumentParser,
) -> tuple[set[str], bool, dict[str, argparse.ArgumentParser]]:
    value_flags: set[str] = set()
    has_json = False
    subcommands: dict[str, argparse.ArgumentParser] = {}
    for action in parser._actions:  # noqa: SLF001 - derive flag specs from the single parser definition
        if isinstance(action, argparse._SubParsersAction):  # noqa: SLF001
            subcommands.update(action.choices)
            continue
        if not action.option_strings:
            continue
        if "--json" in action.option_strings:
            has_json = True
        if action.nargs != 0:
            value_flags.update(action.option_strings)
    return value_flags, has_json, subcommands


def _parse_bool_token(value: str) -> bool | None:
    lowered = value.lower()
    if lowered in ("1", "true", "t"):
        return True
    if lowered in ("0", "false", "f"):
        return False
    return None


def _apply_bool_flag(arg: str, name: str, *, current: bool) -> bool | None:
    if arg == name:
        return True
    prefix = f"{name}="
    if arg.startswith(prefix) and (parsed := _parse_bool_token(arg[len(prefix) :])) is not None:
        return parsed
    return None if not arg.startswith(prefix) else current


def _prescan_flags(parser: argparse.ArgumentParser, argv: Sequence[str]) -> tuple[bool, str]:
    value_flags, has_json, subcommands = _parser_flag_specs(parser)
    seen_json = False
    no_color = False
    color = "auto"
    i = 0
    while i < len(argv):
        arg = argv[i]
        if arg == "--":
            break
        if arg in value_flags:
            if arg == "--color" and i + 1 < len(argv) and argv[i + 1] in ("auto", "always", "never"):
                color = argv[i + 1]
            i += 2
            continue
        if (json_val := _apply_bool_flag(arg, "--json", current=seen_json)) is not None:
            seen_json = json_val
        elif (nc_val := _apply_bool_flag(arg, "--no-color", current=no_color)) is not None:
            no_color = nc_val
        elif arg.startswith("--color=") and arg[8:] in ("auto", "always", "never"):
            color = arg[8:]
        elif not arg.startswith("-") and arg in subcommands:
            sub_values, sub_json, sub_choices = _parser_flag_specs(subcommands[arg])
            value_flags.update(sub_values)
            has_json = has_json or sub_json
            subcommands = sub_choices
        i += 1
    return has_json and seen_json, "never" if no_color else color


def _emit_error(
    message: str,
    *,
    error_code: str,
    as_json: bool,
    color: str = "auto",
    hint: str = "",
) -> None:
    if as_json:
        write_json_error(sys.stderr, error_code, message, hint=hint)
        return
    prefix = style("Error:", "fail", enabled=use_color(sys.stderr, color=color))
    sys.stderr.write(f"{prefix} {message}\n")


def _non_empty_name(value: str) -> str:
    """Reject blank names at parse time so argparse exits 2 with a clear message."""
    if not value.strip():
        raise argparse.ArgumentTypeError("must not be empty")
    return value


def greet(name: str = "world", *, as_json: bool = False, no_color: bool = False, color: str = "auto") -> None:
    """Print a greeting in plain text or machine-readable JSON."""
    if not name.strip():
        raise ValueError("name must not be empty")
    message = f"Hello, {name}!"
    if as_json:
        write_json(sys.stdout, {"greeting": message})
        return
    use_ansi = use_color(sys.stdout, no_color=no_color, color=color)
    sys.stdout.write(f"Hello, {style(name, 'bold', enabled=use_ansi)}!\n")


def build_parser(*, json_errors: bool = False) -> argparse.ArgumentParser:
    """Define every command in one place; help and usage errors derive from it."""
    parser_cls = _JSONArgumentParser if json_errors else argparse.ArgumentParser
    parser = parser_cls(prog="<slug>", description="<description>.", allow_abbrev=False)
    parser.add_argument("--version", action=_VersionAction, help="Print the version and exit")
    parser.add_argument(
        "--color",
        choices=("auto", "always", "never"),
        default="auto",
        help="Control ANSI color output (auto, always, never)",
    )
    parser.add_argument("--no-color", dest="no_color", action="store_true", help="Disable ANSI color output")
    commands = parser.add_subparsers(title="commands", metavar="COMMAND", required=True)
    command = commands.add_parser("greet", help="Print a greeting", description="Print a greeting.", allow_abbrev=False)
    command.add_argument("--name", default="world", type=_non_empty_name, metavar="NAME", help="Name to greet")
    command.add_argument("--json", action="store_true", dest="as_json", help="Emit JSON output on stdout")
    command.add_argument(
        "--color",
        choices=("auto", "always", "never"),
        default=argparse.SUPPRESS,
        help="Control ANSI color output (auto, always, never)",
    )
    command.add_argument(
        "--no-color",
        dest="no_color",
        action="store_true",
        default=argparse.SUPPRESS,
        help="Disable ANSI color output",
    )
    command.set_defaults(
        handler=lambda args: greet(name=args.name, as_json=args.as_json, no_color=args.no_color, color=args.color)
    )
    return parser


def main(argv: Sequence[str] | None = None) -> None:
    """Entry point invoked by the `<slug>` console script or `uv run`."""
    raw_argv = sys.argv[1:] if argv is None else argv
    as_json, color = _prescan_flags(build_parser(), raw_argv)
    try:
        args = build_parser(json_errors=as_json).parse_args(raw_argv)
        as_json = bool(getattr(args, "as_json", as_json))
        color = "never" if bool(args.no_color) else str(args.color)
        args.handler(args)
        sys.stdout.flush()
    except BrokenPipeError:
        if sys.stdout is not None and sys.stdout is sys.__stdout__:
            with contextlib.suppress(OSError, ValueError), Path(os.devnull).open("wb") as devnull:
                os.dup2(devnull.fileno(), sys.stdout.fileno())
        return
    except KeyboardInterrupt as error:
        raise SystemExit(130) from error
    except CLIError as error:
        _emit_error(str(error), error_code=error.error_code, as_json=as_json, color=color, hint=error.hint)
        raise SystemExit(1) from error
    except TimeoutError as error:
        msg = "Command timed out. Increase --timeout or retry."
        _emit_error(msg, error_code="timeout", as_json=as_json, color=color)
        raise SystemExit(1) from error
    except OSError as error:
        msg = f"{type(error).__name__}. Check permissions or paths and retry."
        _emit_error(msg, error_code="io_error", as_json=as_json, color=color)
        raise SystemExit(1) from error
    except Exception as error:
        msg = "Command failed. Check inputs and retry."
        _emit_error(msg, error_code="runtime_error", as_json=as_json, color=color)
        raise SystemExit(1) from error
