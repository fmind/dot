"""Unit tests for the isolated VHS recording helper."""

from __future__ import annotations

import json
import os
import sys
from pathlib import Path
from types import ModuleType

import pytest

from repo_helpers import ROOT, load_script

SCRIPT = ROOT / "skills/diagrams-as-code/references/recording/scripts/record.py"


def _mod() -> ModuleType:
    return load_script("recording_script", SCRIPT)


def test_build_clean_env_scrubs_secrets_and_sets_locale(tmp_path: Path) -> None:
    mod = _mod()
    env = mod.build_clean_env(tmp_path, "/usr/bin")
    assert env["HOME"] == str(tmp_path)
    assert env["HISTFILE"] == os.devnull
    assert env["LANG"] == ("en_US.UTF-8" if sys.platform == "darwin" else "C.UTF-8")
    assert set(env) == {"HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "PATH", "TERM", "LANG", "TZ", "PS1", "HISTFILE"}


def test_record_tape_validates_then_records_in_clean_home(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    mod = _mod()
    bin_dir = tmp_path / "bin"
    bin_dir.mkdir()
    log = tmp_path / "vhs-calls.jsonl"
    vhs = bin_dir / "vhs"
    vhs.write_text(
        f"#!{sys.executable}\n"
        "import json, os, sys\nfrom pathlib import Path\n"
        'with Path(os.environ["VHS_LOG"]).open("a") as f:\n'
        '    f.write(json.dumps({"args": sys.argv[1:], "home": os.environ["HOME"], "leak": os.environ.get("SECRET_LEAK")}) + "\\n")\n',
        encoding="utf-8",
    )
    vhs.chmod(0o755)
    ffmpeg = bin_dir / "ffmpeg"
    ffmpeg.write_text("#!/bin/sh\nexit 0\n", encoding="utf-8")
    ffmpeg.chmod(0o755)

    font = tmp_path / "Mono.ttf"
    font.write_bytes(b"ttf")
    tape = tmp_path / "demo.tape"
    tape.write_text("Output demo.gif\n", encoding="utf-8")

    monkeypatch.setenv("PATH", str(bin_dir))
    monkeypatch.setenv("SECRET_LEAK", "must-not-appear")
    # Preserve VHS_LOG inside the stub by wrapping run_supervised to pass it along.
    orig_build = mod.build_clean_env
    monkeypatch.setattr(mod, "build_clean_env", lambda h, p: orig_build(h, p) | {"VHS_LOG": str(log)})
    mod.record_tape(font, tape)

    calls = [json.loads(line) for line in log.read_text(encoding="utf-8").splitlines()]
    assert [c["args"] for c in calls] == [["validate", str(tape)], [str(tape)]]
    assert all(c["leak"] is None and c["home"] != str(Path.home()) for c in calls)


def test_record_tape_fails_on_missing_font_or_tools(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    mod = _mod()
    tape = tmp_path / "demo.tape"
    tape.write_text("Output demo.gif\n", encoding="utf-8")
    with pytest.raises(FileNotFoundError, match="Font file"):
        mod.record_tape(tmp_path / "missing.ttf", tape)
    font = tmp_path / "Mono.ttf"
    font.write_bytes(b"ttf")
    monkeypatch.setenv("PATH", str(tmp_path / "empty"))
    with pytest.raises(RuntimeError, match="Missing required tool"):
        mod.record_tape(font, tape)
