"""Unit tests for the Python acceptance spec templates, Markdown renderer, and Allure 3 sanitizer."""

from __future__ import annotations

import json
import subprocess
from pathlib import Path
from types import SimpleNamespace

import pytest

from repo_helpers import ROOT, load_script


def test_acceptance_sanitizer_and_markdown_renderer(tmp_path: Path) -> None:
    report = load_script(
        "report_acceptance_tpl", ROOT / "skills/python/references/testing/templates/report_acceptance.py"
    )
    real_home = tmp_path / "real-home"
    real_repo = real_home / "work/project"
    real_repo.mkdir(parents=True)
    link_home = tmp_path / "link-home"
    link_home.symlink_to(real_home)
    link_repo = link_home / "work/project"

    results = tmp_path / "allure-results"
    results.mkdir()
    (results / "1-result.json").write_text(
        json.dumps(
            {
                "name": "Greet Ada cleanly",
                "status": "passed",
                "description": "Greets a named customer.\n\n- Keeps latency under budget.",
                "labels": [
                    {"name": "host", "value": "laptop.local"},
                    {"name": "feature", "value": "Order greeting"},
                    {"name": "story", "value": "Implemented greetings"},
                    {"name": "severity", "value": "critical"},
                    {"name": "tag", "value": "sla"},
                ],
                "links": [
                    {"type": "issue", "name": "Issue #42", "url": "https://example.test/issues/42"},
                    {"type": "issue", "name": "AUTH-7", "url": "AUTH-7"},
                ],
                "parameters": [
                    {"name": "customer", "value": "'Ada'"},
                    {"name": "api_token", "value": "top-secret-token", "mode": "masked"},
                    {"name": "internal_secret", "value": "never-show", "mode": "hidden"},
                ],
                "steps": [
                    {
                        "name": "Call greeter",
                        "status": "passed",
                        "parameters": [
                            {"name": "step_token", "value": "nested-secret", "mode": "masked"},
                            {"name": "step_hidden", "value": "nested-hidden", "mode": "hidden"},
                        ],
                    }
                ],
                "statusDetails": {
                    "trace": f"File '{real_repo}/src/app.py', cwd='{link_repo}', home='{real_home}' and '{link_home}/.cfg'"
                },
            }
        ),
        encoding="utf-8",
    )
    (results / "2-result.json").write_text(
        json.dumps(
            {
                "name": "Batch greeting planned",
                "status": "skipped",
                "description": "Planned batch support.",
                "labels": [
                    {"name": "feature", "value": "Order greeting"},
                    {"name": "story", "value": "Future batch"},
                    {"name": "severity", "value": "normal"},
                    {"name": "tag", "value": "wip"},
                ],
                "statusDetails": {"message": "Skipped: Planned: batch greetings not yet implemented"},
            }
        ),
        encoding="utf-8",
    )
    (results / "1-container.json").write_text(
        json.dumps({"name": f"setup at {real_repo} for {real_home}/bin"}), encoding="utf-8"
    )
    (results / "1-attachment.txt").write_text(
        f"stdout: {link_repo}/file.py HOME={link_home} sibling={real_repo}-other\n", encoding="utf-8"
    )
    (results / "1-attachment.md").write_text(f"path: `{real_repo}/out.md`\n", encoding="utf-8")
    sla_json = '{\n  "p95_ms": 42\n}\n'
    (results / "1-attachment.json").write_text(sla_json, encoding="utf-8")
    (results / "2-attachment.json").write_text(
        json.dumps({"file": f"{real_repo}/output.json", "cfg": f"{link_home}/.cfg"}), encoding="utf-8"
    )
    (results / "3-attachment.json").write_text("{truncated", encoding="utf-8")
    (results / "3-attachment.txt").write_bytes(b"\xff\xfe\x00binary")

    report.sanitize_results(results, cwd=link_repo, home=link_home)

    res = json.loads((results / "1-result.json").read_text(encoding="utf-8"))
    assert not any(lbl["name"] == "host" for lbl in res["labels"])
    assert res["parameters"] == [
        {"name": "customer", "value": "'Ada'"},
        {"name": "api_token", "value": "***", "mode": "masked"},
    ]
    assert res["steps"][0]["parameters"] == [{"name": "step_token", "value": "***", "mode": "masked"}]
    raw_res = (results / "1-result.json").read_text(encoding="utf-8")
    for leaked in ("top-secret-token", "never-show", "nested-secret", "nested-hidden"):
        assert leaked not in raw_res
    assert res["statusDetails"]["trace"] == "File 'src/app.py', cwd='.', home='~' and '~/.cfg'"
    container = json.loads((results / "1-container.json").read_text(encoding="utf-8"))
    assert container["name"] == "setup at . for ~/bin"
    assert (results / "1-attachment.txt").read_text(encoding="utf-8") == (
        "stdout: file.py HOME=~ sibling=~/work/project-other\n"
    )
    assert (results / "1-attachment.md").read_text(encoding="utf-8") == "path: `out.md`\n"
    assert (results / "1-attachment.json").read_text(encoding="utf-8") == sla_json
    assert json.loads((results / "2-attachment.json").read_text(encoding="utf-8")) == {
        "file": "output.json",
        "cfg": "~/.cfg",
    }
    assert (results / "3-attachment.json").read_text(encoding="utf-8") == "{truncated"
    assert (results / "3-attachment.txt").read_bytes() == b"\xff\xfe\x00binary"

    specs = report.load_specs(results)
    markdown = report.render_markdown(specs)
    assert "# Acceptance Specification" in markdown
    assert "Total: 2 | Passed: 1 | Failed: 0 | Broken: 0 | Skipped: 1" in markdown
    assert "## Order greeting" in markdown
    assert "### Implemented greetings" in markdown
    assert "#### [PASSED] Greet Ada cleanly (@sla, severity: critical)" in markdown
    assert "Links: [Issue #42](https://example.test/issues/42), AUTH-7" in markdown
    assert "Parameters: `customer='Ada'`, `api_token=***`" in markdown
    assert "top-secret-token" not in markdown
    assert "never-show" not in markdown
    assert "- [passed] Call greeter" in markdown
    assert "#### [SKIPPED] Batch greeting planned (@wip)" in markdown
    assert "severity: normal" not in markdown
    assert "Reason: Skipped: Planned: batch greetings not yet implemented" in markdown


@pytest.mark.parametrize(
    ("argv", "has_rc", "payload", "pytest_rc", "leaks_rc", "qg_rc", "log_rc", "exp_rc", "exp_events"),
    [
        (
            [],
            False,
            {"name": "A", "status": "passed", "labels": [{"name": "host", "value": "box"}]},
            0,
            0,
            0,
            0,
            0,
            ["pytest", "betterleaks"],
        ),
        (
            ["--draft"],
            False,
            {"name": "P", "status": "skipped", "labels": [{"name": "tag", "value": "wip"}]},
            0,
            0,
            0,
            0,
            0,
            ["pytest", "betterleaks"],
        ),
        (
            [],
            False,
            {"name": "P", "status": "skipped", "labels": [{"name": "tag", "value": "wip"}]},
            0,
            0,
            0,
            0,
            1,
            ["pytest", "betterleaks"],
        ),
        ([], False, {"name": "B", "status": "broken", "labels": []}, 1, 0, 0, 0, 1, ["pytest", "betterleaks"]),
        (
            ["--html"],
            True,
            {"name": "A", "status": "passed", "labels": [{"name": "host", "value": "box"}]},
            0,
            0,
            0,
            0,
            0,
            ["pytest", "betterleaks", "generate", "log"],
        ),
        (
            ["--html"],
            True,
            {"name": "A", "status": "failed", "labels": []},
            1,
            0,
            1,
            0,
            1,
            ["pytest", "betterleaks", "generate", "log"],
        ),
        (
            ["--html", "--draft"],
            True,
            {"name": "P", "status": "skipped", "labels": [{"name": "tag", "value": "wip"}]},
            0,
            0,
            0,
            0,
            0,
            ["pytest", "betterleaks", "awesome", "log"],
        ),
        (
            ["--html"],
            True,
            {"name": "A", "status": "passed", "labels": []},
            0,
            0,
            0,
            2,
            2,
            ["pytest", "betterleaks", "generate", "log"],
        ),
        (["--html"], True, {"name": "A", "status": "passed", "labels": []}, 0, 1, 0, 0, 1, ["pytest", "betterleaks"]),
        ([], False, {"name": "A", "status": "passed", "labels": []}, 2, 0, 0, 0, 2, ["pytest"]),
        ([], False, {"name": "A", "status": "passed", "labels": []}, -9, 0, 0, 0, 137, ["pytest"]),
    ],
)
def test_report_acceptance_main_orchestration(
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    argv: list[str],
    has_rc: bool,
    payload: dict[str, object],
    pytest_rc: int,
    leaks_rc: int,
    qg_rc: int,
    log_rc: int,
    exp_rc: int,
    exp_events: list[str],
) -> None:
    report = load_script(
        "report_acceptance_main_tpl", ROOT / "skills/python/references/testing/templates/report_acceptance.py"
    )
    monkeypatch.chdir(tmp_path)
    (tmp_path / ".betterleaks.toml").write_text("", encoding="utf-8")
    if has_rc:
        (tmp_path / "allurerc.yaml").write_text("name: Test\n", encoding="utf-8")
    events: list[str] = []

    def fake_run(
        cmd: list[str],
        *,
        check: bool = False,
        cwd: Path | None = None,
        stdin: object = None,
        timeout: int | None = None,
    ) -> SimpleNamespace:
        assert check is False
        assert stdin is subprocess.DEVNULL
        assert isinstance(timeout, int)
        assert timeout > 0
        if cmd[0] == "uv":
            assert "--allure-no-capture" in cmd
            assert "tests/acceptance" in cmd
            events.append("pytest")
            results_dir = tmp_path / ".cache/allure-results"
            results_dir.mkdir(parents=True, exist_ok=True)
            (results_dir / "1-result.json").write_text(json.dumps(payload), encoding="utf-8")
            return SimpleNamespace(returncode=pytest_rc)
        if cmd[:2] == ["betterleaks", "dir"]:
            assert cmd[2] == "."
            assert cwd == Path(".cache/allure-results")
            events.append("betterleaks")
            data = json.loads((tmp_path / ".cache/allure-results/1-result.json").read_text(encoding="utf-8"))
            assert not any(lbl.get("name") == "host" for lbl in data.get("labels", []))
            return SimpleNamespace(returncode=leaks_rc)
        if cmd[:2] in (["allure", "generate"], ["allure", "awesome"], ["allure", "log"]):
            events.append(cmd[1])
            return SimpleNamespace(returncode=log_rc if cmd[1] == "log" else qg_rc)
        raise AssertionError(f"unexpected command: {cmd}")

    monkeypatch.setattr(report.shutil, "which", lambda name: f"/usr/bin/{name}")
    monkeypatch.setattr(report.subprocess, "run", fake_run)
    assert report.main(argv) == exp_rc
    assert events == exp_events
    if "betterleaks" in events and leaks_rc == 0:
        assert (tmp_path / ".cache/acceptance-spec.md").is_file()


def test_report_acceptance_preflight_catches_missing_tools_and_bad_args(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    report = load_script(
        "report_acceptance_missing_tpl", ROOT / "skills/python/references/testing/templates/report_acceptance.py"
    )
    monkeypatch.chdir(tmp_path)
    monkeypatch.setattr(
        report.subprocess, "run", lambda cmd, **_kw: (_ for _ in ()).throw(AssertionError(f"reached {cmd}"))
    )

    monkeypatch.setattr(report.shutil, "which", lambda name: None if name == "betterleaks" else f"/usr/bin/{name}")
    assert report.main([]) == 1
    assert "'betterleaks' CLI is unavailable" in capsys.readouterr().err

    monkeypatch.setattr(report.shutil, "which", lambda name: None if name == "allure" else f"/usr/bin/{name}")
    assert report.main(["--html"]) == 1
    assert "'allure' CLI is unavailable" in capsys.readouterr().err

    assert report.main(["--output"]) == 2
    assert "--output" in capsys.readouterr().err
