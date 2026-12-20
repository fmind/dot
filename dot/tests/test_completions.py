from __future__ import annotations

import json
from pathlib import Path
from typing import override

import pytest

from dot_tasks import completions as completions_module
from dot_tasks.completions import run_completion
from fmind_dot.errors import DotError
from fmind_dot.process import CommandResult
from tests.fakes import ScriptedRunner, make_state


def test_run_completion_check_install_pruning_and_failure(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("HOME", str(tmp_path))
    monkeypatch.setattr(completions_module, "COMPLETION_TOOLS", frozenset({"bat", "missing"}))
    comp_dir = tmp_path / ".config/fish/completions"
    comp_dir.mkdir(parents=True)
    (comp_dir / "dot.fish").write_text("# static dot completion", encoding="utf-8")
    (comp_dir / "stale.fish").write_text("# stale", encoding="utf-8")

    runner = ScriptedRunner({"bat", "fish"}, run=lambda *_a: CommandResult("complete -c bat\n", "", 0))
    run_completion(make_state(runner), check_only=True)
    assert (comp_dir / "stale.fish").exists()

    run_completion(make_state(runner))
    assert (comp_dir / "dot.fish").is_file()
    assert (comp_dir / "bat.fish").is_file()
    assert not (comp_dir / "stale.fish").exists()

    bad = ScriptedRunner(
        {"bat", "fish"},
        run=lambda cmd, *_a: CommandResult("", "syntax", 1) if cmd[0] == "fish" else CommandResult("bad", "", 0),
    )
    with pytest.raises(DotError, match="completion generation failed"):
        run_completion(make_state(bad), check_only=True)


def test_completion_packages_env_and_cli_main(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    monkeypatch.setenv("HOME", str(tmp_path))
    pkg_dir = tmp_path / "pkgs/bundled"
    (pkg_dir / "completions").mkdir(parents=True)
    (pkg_dir / "completions/bundled.fish").write_text("complete -c bundled\n", encoding="utf-8")
    yazi_dir = tmp_path / "pkgs/yazi"
    yazi_dir.mkdir(parents=True)
    ya_dir = tmp_path / "pkgs/ya"
    ya_dir.mkdir(parents=True)
    (ya_dir / "ya.fish").write_bytes(b"\xff\xfe")

    def handle_run(cmd: list[str], *_a: object) -> CommandResult:
        if cmd == ["mise", "ls", "--current", "--json"]:
            return CommandResult(
                json.dumps(
                    {
                        "bundled": [{"active": True, "installed": True, "install_path": str(pkg_dir)}],
                        "yazi": [{"active": True, "installed": True, "install_path": str(yazi_dir)}],
                        "ya": [{"active": True, "installed": True, "install_path": str(ya_dir)}],
                    }
                ),
                "",
                0,
            )
        if cmd == ["mise", "bin-paths"]:
            return CommandResult("", "", 0)
        if cmd[0] == "ty":
            return CommandResult("   \n", "", 0)
        if cmd[0] == "yq":
            return CommandResult("", "err", 1)
        return CommandResult("complete -c tool\n", "", 0)

    monkeypatch.setattr(
        completions_module,
        "COMPLETION_TOOLS",
        frozenset({"bat", "bundled", "yazi", "ya", "hf", "ty", "yq", "trivy"}),
    )
    monkeypatch.setitem(completions_module.COMPLETION_PACKAGES, "bundled", "bundled")
    monkeypatch.setitem(completions_module.COMPLETION_PACKAGES, "ya", "ya")
    runner = ScriptedRunner({"mise", "fish", "bat", "bundled", "yazi", "ya", "hf", "ty", "yq", "trivy"}, run=handle_run)
    with pytest.raises(DotError) as exc_info:
        run_completion(make_state(runner), check_only=True)
    message = str(exc_info.value)
    assert ["bat", "--completion", "fish"] in runner.calls
    assert ["trivy", "completion", "fish"] in runner.calls
    assert ["yq", "completion", "fish"] in runner.calls
    assert ["hf"] in runner.calls
    hf_env = runner.envs[("hf",)]
    assert hf_env is not None
    assert hf_env["_HF_COMPLETE"] == "fish_source"
    assert "bat:" not in message
    assert "bundled:" not in message
    assert "hf:" not in message
    assert "expected one bundled Fish completion for yazi, found 0" in message
    assert "bundled Fish completion for ya is not UTF-8" in message
    assert "failed to generate completions for ty: empty output" in message
    assert "failed to generate completions for yq" in message

    monkeypatch.setattr(completions_module, "COMPLETION_TOOLS", frozenset({"bat"}))
    monkeypatch.setattr(
        completions_module,
        "State",
        lambda: make_state(ScriptedRunner({"bat", "fish"}, run=lambda *_a: CommandResult("complete -c bat\n", "", 0))),
    )
    assert completions_module.main(["--check"]) == 0

    monkeypatch.setattr(
        completions_module,
        "State",
        lambda: make_state(
            ScriptedRunner(
                {"bat", "fish"},
                run=lambda cmd, *_a: CommandResult("", "err", 1) if cmd[0] == "bat" else CommandResult("", "", 0),
            )
        ),
    )
    assert completions_module.main(["--check"]) == 1
    assert "completions: completion generation failed:" in capsys.readouterr().err


def test_completions_batched_mise_context(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("HOME", str(tmp_path))
    mise_bin = tmp_path / "bin/mise"
    mise_bin.parent.mkdir(parents=True)
    mise_bin.write_text("#!/bin/sh\n", encoding="utf-8")
    mise_bin.chmod(0o755)
    active_bin = tmp_path / "mise-bins"
    active_bin.mkdir()
    for tool in ("yazi", "rg", "bat"):
        p = active_bin / tool
        p.write_text("#!/bin/sh\n", encoding="utf-8")
        p.chmod(0o755)
    yazi_dir = tmp_path / "pkgs/yazi"
    (yazi_dir / "completions").mkdir(parents=True)
    (yazi_dir / "completions/yazi.fish").write_text("complete -c yazi\n", encoding="utf-8")

    class BatchRunner(ScriptedRunner):
        @override
        def which(self, command: str) -> Path | None:
            if command in {"mise", "yazi", "rg", "bat", "fd"}:
                return mise_bin
            return super().which(command)

    def handle_run(cmd: list[str], *_a: object) -> CommandResult:
        if cmd == ["mise", "ls", "--current", "--json"]:
            return CommandResult(
                json.dumps({"yazi": [{"active": True, "installed": True, "install_path": str(yazi_dir)}]}),
                "",
                0,
            )
        if cmd == ["mise", "bin-paths"]:
            return CommandResult(f"{active_bin}\n", "", 0)
        if cmd[:2] in (["mise", "which"], ["mise", "where"]):
            raise AssertionError(f"unexpected unbatched mise call: {cmd}")
        return CommandResult("complete -c tool\n", "", 0)

    monkeypatch.setattr(completions_module, "COMPLETION_TOOLS", frozenset({"yazi", "rg", "bat", "fd"}))
    runner = BatchRunner({"fish"}, run=handle_run)
    run_completion(make_state(runner))
    comp_dir = tmp_path / ".config/fish/completions"
    assert (comp_dir / "yazi.fish").is_file()
    assert (comp_dir / "rg.fish").is_file()
    assert (comp_dir / "bat.fish").is_file()
    assert not (comp_dir / "fd.fish").exists()
    assert (runner.envs[("bat", "--completion", "fish")] or {})["PATH"].startswith(str(active_bin))
    assert (runner.envs[("fish", "--no-config", "--no-execute")] or {})["PATH"].startswith(str(active_bin))

    parse_paths = completions_module.parse_install_paths
    assert parse_paths("{not-json") == {}
    assert parse_paths("[]") == {}
    assert parse_paths(
        json.dumps(
            {
                "bad-entries": "not-a-list",
                "inactive": [{"active": False, "installed": True, "install_path": "/bad"}],
                "uninstalled": [{"active": True, "installed": False, "install_path": "/bad"}],
                "empty-path": [{"active": True, "installed": True, "install_path": ""}],
                "good": ["bad-entry", {"active": True, "installed": True, "install_path": "/ok/tool"}],
            }
        )
    ) == {"good": Path("/ok/tool")}
