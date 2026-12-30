#!/usr/bin/env -S uv run --quiet --no-project --script
# /// script
# requires-python = ">=3.15"
# dependencies = []
# ///
"""A concise description of what this script does goes here."""

import argparse
import contextlib
import os
import sys
from collections.abc import Sequence
from pathlib import Path

__version__ = "0.1.0"


def existing_file(value: str) -> Path:
    """Reject a missing input at parse time so argparse exits 2."""
    path = Path(value)
    if not path.is_file():
        raise argparse.ArgumentTypeError(f"not a file: {value}")
    return path


def process(input_file: Path) -> None:
    """Process one input file."""
    del input_file
    # ... do the real work here ...


def main(argv: Sequence[str] | None = None) -> int:
    """Parse CLI arguments, run the workflow, and map failures to clean exit codes."""
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("input_file", type=existing_file, metavar="INPUT", help="Path to process")
    parser.add_argument("--version", action="version", version=__version__)
    try:
        args = parser.parse_args(argv)
        process(args.input_file)
        sys.stdout.write(f"Successfully processed {args.input_file}\n")
        sys.stdout.flush()
    except BrokenPipeError:
        if sys.stdout is not None and sys.stdout is sys.__stdout__:
            with contextlib.suppress(OSError, ValueError), Path(os.devnull).open("wb") as devnull:
                os.dup2(devnull.fileno(), sys.stdout.fileno())
        return 0
    except KeyboardInterrupt:
        return 130
    except OSError as error:
        sys.stderr.write(f"Error: Cannot process the file ({type(error).__name__}). Check file access and retry.\n")
        raise SystemExit(1) from error
    except Exception as error:
        # Exception messages and traceback source lines can contain secrets. raise SystemExit(1) also satisfies BLE001.
        sys.stderr.write("Error: Processing failed. Check the inputs; if it persists, report the failure.\n")
        raise SystemExit(1) from error
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
