"""Unit tests for the Python BDD/Allure starter templates and report sanitizer."""

from __future__ import annotations

import json
import subprocess
import sys
from pathlib import Path
from types import ModuleType, SimpleNamespace

import pytest
import yaml

from repo_helpers import ROOT, load_script


def test_bdd_templates_hooks_and_sanitizer(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    calls: list[tuple[str, object]] = []

    class FakeAllure(ModuleType):
        dynamic = SimpleNamespace(story=lambda name: calls.append(("story", name)))

    monkeypatch.setitem(sys.modules, "allure", FakeAllure("allure"))

    conftest = load_script("bdd_conftest_tpl", ROOT / "skills/python/references/testing/templates/bdd-conftest.py")

    # Pluggy LIFO requires trylast=True so allure-pytest-bdd schedules the TestResult first.
    assert getattr(conftest.pytest_bdd_before_scenario, "pytest_impl", None) is not None
    assert conftest.pytest_bdd_before_scenario.pytest_impl["trylast"] is True
    conftest.pytest_bdd_before_scenario(SimpleNamespace(rule=SimpleNamespace(name="Budget rules")))
    conftest.pytest_bdd_before_scenario(SimpleNamespace(rule=None))
    assert calls == [("story", "Budget rules")]

    wip_req = SimpleNamespace(node=SimpleNamespace(get_closest_marker=lambda name: object() if name == "wip" else None))
    with pytest.raises(pytest.skip.Exception, match="missing step"):
        conftest.pytest_bdd_step_func_lookup_error(wip_req, SimpleNamespace(name="missing step"))
    non_wip_req = SimpleNamespace(node=SimpleNamespace(get_closest_marker=lambda _name: None))
    assert conftest.pytest_bdd_step_func_lookup_error(non_wip_req, SimpleNamespace(name="missing step")) is None

    report_bdd = load_script("report_bdd_tpl", ROOT / "skills/python/references/testing/templates/report_bdd.py")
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
                "name": "order passes",
                "labels": [{"name": "host", "value": "laptop.local"}, {"name": "tag", "value": "sla"}],
                "statusDetails": {
                    "trace": f"File '{real_repo}/src/app.py', cwd='{link_repo}', home='{real_home}' and '{link_home}/.cfg'"
                },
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
    sla_json = '{\n  "p95_ms": 42\n}\n'
    (results / "1-attachment.json").write_text(sla_json, encoding="utf-8")
    (results / "2-attachment.json").write_text("{truncated", encoding="utf-8")
    (results / "3-attachment.txt").write_bytes(b"\xff\xfe\x00binary")

    report_bdd.sanitize_results(results, cwd=link_repo, home=link_home)

    res = json.loads((results / "1-result.json").read_text(encoding="utf-8"))
    assert res["labels"] == [{"name": "tag", "value": "sla"}]
    assert res["statusDetails"]["trace"] == "File 'src/app.py', cwd='.', home='~' and '~/.cfg'"
    container = json.loads((results / "1-container.json").read_text(encoding="utf-8"))
    assert container["name"] == "setup at . for ~/bin"
    assert (results / "1-attachment.txt").read_text(encoding="utf-8") == (
        "stdout: file.py HOME=~ sibling=~/work/project-other\n"
    )
    assert (results / "1-attachment.json").read_text(encoding="utf-8") == sla_json
    assert (results / "2-attachment.json").read_text(encoding="utf-8") == "{truncated"
    assert (results / "3-attachment.txt").read_bytes() == b"\xff\xfe\x00binary"


def test_allurerc_yaml_template_structure() -> None:
    cfg = yaml.safe_load(
        (ROOT / "skills/python/references/testing/templates/allurerc.yaml").read_text(encoding="utf-8")
    )
    assert cfg["output"] == ".cache/allure-report"
    awesome = cfg["plugins"]["awesome"]["options"]
    assert awesome["singleFile"] is True
    assert awesome["groupBy"] == ["feature", "story"]
    assert len(cfg["categories"]["rules"]) >= 3
    gate = cfg["qualityGate"]["rules"][0]
    assert gate["id"] == "implemented-specs"
    assert gate["maxFailures"] == 0
    assert gate["minTestsCount"] == 1
    assert gate["filter"].strip() == "${{ !test.labels.exists(l, l.name == 'tag' && l.value == 'wip') }}"


@pytest.mark.parametrize(
    ("pytest_rc", "leaks_rc", "qg_rc", "log_rc", "expected_rc", "expected_events"),
    [
        (0, 0, 0, 0, 0, ["pytest", "betterleaks", "generate", "log"]),
        (1, 0, 1, 0, 1, ["pytest", "betterleaks", "generate", "log"]),
        (0, 0, 0, 2, 2, ["pytest", "betterleaks", "generate", "log"]),
        (0, 1, 0, 0, 1, ["pytest", "betterleaks"]),
        (2, 0, 0, 0, 2, ["pytest"]),
        (-9, 0, 0, 0, 137, ["pytest"]),
    ],
)
def test_report_bdd_main_orchestration(
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    pytest_rc: int,
    leaks_rc: int,
    qg_rc: int,
    log_rc: int,
    expected_rc: int,
    expected_events: list[str],
) -> None:
    report_bdd = load_script("report_bdd_main_tpl", ROOT / "skills/python/references/testing/templates/report_bdd.py")
    monkeypatch.chdir(tmp_path)
    (tmp_path / ".betterleaks.toml").write_text("", encoding="utf-8")
    events: list[str] = []

    def fake_run(
        cmd: list[str], *, check: bool = False, stdin: object = None, timeout: int | None = None
    ) -> SimpleNamespace:
        assert check is False
        assert stdin is subprocess.DEVNULL
        assert isinstance(timeout, int)
        assert timeout > 0
        if cmd[0] == "uv":
            assert "--allure-no-capture" in cmd
            events.append("pytest")
            results_dir = tmp_path / ".cache/allure-results"
            results_dir.mkdir(parents=True, exist_ok=True)
            (results_dir / "1-result.json").write_text(
                json.dumps({"labels": [{"name": "host", "value": "box.local"}]}), encoding="utf-8"
            )
            return SimpleNamespace(returncode=pytest_rc)
        if cmd[:2] == ["betterleaks", "dir"]:
            assert "--config" in cmd
            assert ".betterleaks.toml" in cmd
            events.append("betterleaks")
            # Sanitization must already have stripped host before betterleaks and allure run.
            data = json.loads((tmp_path / ".cache/allure-results/1-result.json").read_text(encoding="utf-8"))
            assert data["labels"] == []
            return SimpleNamespace(returncode=leaks_rc)
        if cmd[:2] == ["allure", "generate"]:
            events.append("generate")
            return SimpleNamespace(returncode=qg_rc)
        if cmd[:2] == ["allure", "log"]:
            events.append("log")
            return SimpleNamespace(returncode=log_rc)
        raise AssertionError(f"unexpected command: {cmd}")

    monkeypatch.setattr(report_bdd.shutil, "which", lambda name: f"/usr/bin/{name}")
    monkeypatch.setattr(report_bdd.subprocess, "run", fake_run)
    assert report_bdd.main([]) == expected_rc
    assert events == expected_events


def test_report_bdd_main_fails_closed_when_tools_missing(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    report_bdd = load_script(
        "report_bdd_missing_tpl", ROOT / "skills/python/references/testing/templates/report_bdd.py"
    )
    monkeypatch.chdir(tmp_path)

    for missing in ("allure", "betterleaks"):
        monkeypatch.setattr(
            report_bdd.shutil, "which", lambda name, miss=missing: None if name == miss else f"/usr/bin/{name}"
        )
        assert report_bdd.main([]) == 1
        assert f"'{missing}' CLI not found on PATH" in capsys.readouterr().err
