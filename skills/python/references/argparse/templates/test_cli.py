from __future__ import annotations

import io
import json
import re
import sys

import pytest

import <package> as pkg
from <package> import CLIError, __version__, greet, main, style, use_color, write_json, write_table


class FakeTTY(io.StringIO):
    def isatty(self) -> bool:
        return True


@pytest.fixture(autouse=True)
def plain_terminal(monkeypatch: pytest.MonkeyPatch) -> None:
    # argparse colors help and errors whenever a terminal or CI forces color.
    monkeypatch.setenv("NO_COLOR", "1")
    for key in ("FORCE_COLOR", "CLICOLOR_FORCE", "PYTHON_COLORS"):
        monkeypatch.delenv(key, raising=False)


def run(capsys: pytest.CaptureFixture[str], *args: str) -> tuple[int, str, str]:
    """Run the CLI in-process and return its exit code, stdout, and stderr."""
    code = 0
    try:
        main(args)
    except SystemExit as stopped:
        code = stopped.code if isinstance(stopped.code, int) else int(stopped.code is not None)
    captured = capsys.readouterr()
    return code, captured.out, captured.err


def test_greet(capsys: pytest.CaptureFixture[str]) -> None:
    assert run(capsys, "greet", "--name", "Ada") == (0, "Hello, Ada!\n", "")


def test_greet_json(capsys: pytest.CaptureFixture[str]) -> None:
    code, out, err = run(capsys, "greet", "--name", "Ada", "--json")
    assert code == 0
    assert json.loads(out) == {"greeting": "Hello, Ada!"}
    assert err == ""


def test_color_tables_json_and_no_color_flag(
    capsys: pytest.CaptureFixture[str], monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.delenv("NO_COLOR", raising=False)
    monkeypatch.setenv("TERM", "xterm-256color")

    assert use_color(io.StringIO()) is False
    assert use_color(FakeTTY()) is True
    assert use_color(FakeTTY(), no_color=True) is False
    monkeypatch.setenv("TERM", "dumb")
    assert use_color(FakeTTY()) is False
    monkeypatch.setenv("FORCE_COLOR", "1")
    assert use_color(io.StringIO()) is True
    assert use_color(io.StringIO(), no_color=True) is False
    assert style("ok", "pass", enabled=True) == "\x1b[1;32mok\x1b[0m"
    assert style("ok", "unknown", enabled=True) == "ok"

    code, colored, err = run(capsys, "greet", "--name", "Ada")
    assert (code, err) == (0, "")
    assert "\x1b[1mAda\x1b[0m" in colored
    for argv in (("--no-color", "greet", "--name", "Ada"), ("greet", "--no-color", "--name", "Ada")):
        assert run(capsys, *argv) == (0, "Hello, Ada!\n", "")

    plain_tbl, tty_tbl = io.StringIO(), FakeTTY()
    monkeypatch.delenv("FORCE_COLOR", raising=False)
    monkeypatch.setenv("TERM", "xterm-256color")
    write_table(plain_tbl, ("NAME", "COUNT", "NOTE"), [("alpha", "10", ""), ("b", "2", "ok")], right=(1,))
    write_table(
        tty_tbl,
        ("NAME", "COUNT", "NOTE"),
        [("alpha", "10", ""), ("b", "2", "ok")],
        right=(1,),
        cell_style=lambda _r, c, v: "bold" if c == 0 else ("pass" if v == "ok" else ""),
    )
    assert plain_tbl.getvalue() == "NAME   COUNT  NOTE\nalpha     10\nb          2  ok\n"
    assert "\x1b[1;34mNAME\x1b[0m" in tty_tbl.getvalue()
    assert re.sub(r"\x1b\[[0-9;]*m", "", tty_tbl.getvalue()) == plain_tbl.getvalue()

    pipe_json, tty_json = io.StringIO(), FakeTTY()
    write_json(pipe_json, {"a": 1, "b": 2})
    write_json(tty_json, {"a": 1, "b": 2})
    assert pipe_json.getvalue() == '{"a":1,"b":2}\n'
    assert "\n" in tty_json.getvalue().strip()


def test_operational_failure_boundary(monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]) -> None:
    def raise_cli_error(*_args: object, **_kwargs: object) -> None:
        raise CLIError("target unavailable; retry later.")

    def raise_os_error(*_args: object, **_kwargs: object) -> None:
        raise OSError("SYNTHETIC_INTERNAL_PATH")

    monkeypatch.setattr("<package>.greet", raise_cli_error)
    code, out, err = run(capsys, "greet", "--name", "Ada")
    assert (code, out, err) == (1, "", "Error: target unavailable; retry later.\n")

    monkeypatch.setattr("<package>.greet", raise_os_error)
    code, out, err = run(capsys, "greet", "--name", "Ada")
    assert code == 1
    assert out == ""
    assert err == "Error: OSError. Check permissions or paths and retry.\n"
    assert "SYNTHETIC_INTERNAL_PATH" not in err
    assert "Traceback" not in err


def test_greet_rejects_blank_direct_call() -> None:
    with pytest.raises(ValueError, match="must not be empty"):
        greet(" ")


@pytest.mark.parametrize("command", [[], ["greet"]])
@pytest.mark.parametrize("flag", ["-h", "--help"])
def test_help(capsys: pytest.CaptureFixture[str], command: list[str], flag: str) -> None:
    code, out, err = run(capsys, *command, flag)
    assert code == 0
    assert out.startswith("usage: <slug>")
    assert "\x1b[" not in out
    assert err == ""


def test_version_and_unknown_attr(capsys: pytest.CaptureFixture[str]) -> None:
    assert run(capsys, "--version") == (0, f"{__version__}\n", "")
    with pytest.raises(AttributeError):
        _ = pkg.__getattr__("does_not_exist")


@pytest.mark.parametrize(
    "args",
    [
        [],
        ["--unknown-option"],
        ["greet", "--name"],
        ["greet", "--name", " "],
        ["greet", "--name", ""],
        ["greetx"],
        ["greet", "--na", "Ada"],
    ],
)
def test_usage_errors(capsys: pytest.CaptureFixture[str], args: list[str]) -> None:
    code, out, err = run(capsys, *args)
    assert code == 2
    assert out == ""
    assert err.startswith("usage: <slug>")
    assert "Traceback" not in err


def test_signal_and_pipe_exits(monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]) -> None:
    def raise_interrupt(*_args: object, **_kwargs: object) -> None:
        raise KeyboardInterrupt

    def raise_broken_pipe(*_args: object, **_kwargs: object) -> None:
        raise BrokenPipeError

    monkeypatch.setattr("<package>.greet", raise_interrupt)
    assert run(capsys, "greet") == (130, "", "")

    monkeypatch.setattr("<package>.greet", raise_broken_pipe)
    assert run(capsys, "greet") == (0, "", "")


def test_console_entrypoint(monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]) -> None:
    monkeypatch.setattr(sys, "argv", ["<slug>", "greet", "--name", "Ada"])

    main()

    captured = capsys.readouterr()
    assert captured.out == "Hello, Ada!\n"
    assert captured.err == ""
