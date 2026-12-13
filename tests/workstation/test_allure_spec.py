"""Exercise the allure-spec wrapper against real Allure 3 and stubbed mise/openers."""

from __future__ import annotations

import base64
import json
import os
import re
import subprocess
from pathlib import Path
from typing import Any

import pytest

from repo_helpers import ROOT, native_binary

SCRIPT = ROOT / "dot_local/bin/executable_allure-spec"


def _resolve_allure() -> Path | None:
    binary = native_binary("allure")
    if binary is None:
        return None
    try:
        probe = subprocess.run([str(binary), "--version"], capture_output=True, timeout=15, check=False)
    except OSError, subprocess.TimeoutExpired:
        return None
    return binary if probe.returncode == 0 else None


ALLURE_BIN = _resolve_allure()
HAS_ALLURE = ALLURE_BIN is not None


def _write_result(project: Path, *, status: str = "passed", name: str = "Places a valid order (EUR)") -> None:
    results = project / ".cache/allure-results"
    results.mkdir(parents=True, exist_ok=True)
    payload = {
        "uuid": "11111111-1111-1111-1111-111111111111",
        "historyId": "hist-order-eur",
        "fullName": "tests.acceptance.test_orders.TestCheckout#test_valid_order",
        "name": name,
        "status": status,
        "description": "Submitting a valid order returns HTTP 201.",
        "start": 1700000000000,
        "stop": 1700000000120,
        "labels": [
            {"name": "feature", "value": "Order Checkout"},
            {"name": "story", "value": "Create Order"},
            {"name": "tag", "value": "checkout"},
            {"name": "severity", "value": "critical"},
            {"name": "host", "value": "private-dev-host"},
            {"name": "thread", "value": "9999-MainThread"},
            {"name": "framework", "value": "pytest"},
            {"name": "language", "value": "cpython3"},
            {"name": "package", "value": "tests.acceptance.test_orders"},
        ],
        "steps": [
            {"name": "POST /orders", "status": status, "start": 1700000000010, "stop": 1700000000100},
        ],
    }
    (results / "001-result.json").write_text(json.dumps(payload), encoding="utf-8")


def _extract_embedded_json(html: str, prefix: str) -> list[dict[str, Any]]:
    items: list[dict[str, Any]] = []
    for key, encoded in re.findall(r'd\("([^"]+)",\s*"([^"]+)"\)', html):
        if key.startswith(prefix):
            items.append(json.loads(base64.b64decode(encoded).decode("utf-8")))
    return items


def _extract_report_options(html: str) -> dict[str, Any]:
    match = re.search(r"window\.allureReportOptions = (\{.*?\})\n", html)
    assert match is not None, "window.allureReportOptions missing from compiled HTML"
    return json.loads(match.group(1))


def _run_spec(
    cwd: Path,
    *args: str,
    env: dict[str, str] | None = None,
) -> subprocess.CompletedProcess[str]:
    if env is None:
        run_env = os.environ.copy()
        if ALLURE_BIN is not None:
            run_env["PATH"] = f"{ALLURE_BIN.parent}{os.pathsep}{run_env.get('PATH', '')}"
    else:
        run_env = env
    return subprocess.run(
        ["/bin/sh", str(SCRIPT), *args],
        cwd=cwd,
        env=run_env,
        capture_output=True,
        text=True,
        timeout=60,
        check=False,
    )


def test_help_and_unknown_option(tmp_path: Path) -> None:
    help_res = _run_spec(tmp_path, "--help")
    assert help_res.returncode == 0
    assert "Usage: allure-spec [--no-run] [--no-open]" in help_res.stdout

    bad_res = _run_spec(tmp_path, "--bogus")
    assert bad_res.returncode == 2
    assert "unknown option: --bogus" in bad_res.stderr


def test_errors_when_no_results_exist(tmp_path: Path) -> None:
    res = _run_spec(tmp_path, "--no-run", "--no-open")
    assert res.returncode == 1
    assert "no Allure results" in res.stderr


def test_errors_when_allure_cli_is_missing(tmp_path: Path) -> None:
    project = tmp_path / "missing-allure"
    project.mkdir()
    _write_result(project)
    env = {"PATH": "/usr/bin:/bin", "HOME": str(tmp_path)}
    res = _run_spec(project, "--no-run", "--no-open", env=env)
    assert res.returncode == 1
    assert "allure CLI not found on PATH" in res.stderr


def test_errors_when_allure_is_only_an_inactive_mise_shim(tmp_path: Path) -> None:
    project = tmp_path / "inactive-shim"
    project.mkdir()
    _write_result(project)

    shims_dir = tmp_path / "mise/shims"
    shims_dir.mkdir(parents=True)
    (shims_dir / "allure").write_text(
        "#!/bin/sh\necho 'mise ERROR allure is not a valid shim' >&2\nexit 1\n", encoding="utf-8"
    )
    (shims_dir / "allure").chmod(0o755)

    bin_dir = tmp_path / "bin"
    bin_dir.mkdir()
    (bin_dir / "mise").write_text("#!/bin/sh\nexit 1\n", encoding="utf-8")
    (bin_dir / "mise").chmod(0o755)

    env = {"PATH": f"{shims_dir}:{bin_dir}:/usr/bin:/bin", "HOME": str(tmp_path)}
    res = _run_spec(project, "--no-run", "--no-open", env=env)
    assert res.returncode == 1
    assert "allure CLI not found on PATH" in res.stderr


@pytest.mark.skipif(not HAS_ALLURE, reason="requires allure CLI on PATH")
def test_generates_reader_first_single_file_without_leaked_labels_or_ga(tmp_path: Path) -> None:
    project = tmp_path / "orders-app"
    project.mkdir()
    _write_result(project)

    res = _run_spec(project, "--no-run", "--no-open")
    assert res.returncode == 0, res.stderr
    assert res.stdout.strip() == "spec/index.html"

    html = (project / "spec/index.html").read_text(encoding="utf-8")
    assert "googletagmanager.com" not in html
    assert "window.dataLayer" not in html
    assert "private-dev-host" not in html

    options = _extract_report_options(html)
    assert options["reportName"] == "orders-app Acceptance Spec"
    assert options["groupBy"] == ["epic", "feature", "story"]
    assert options["layout"] == "split"
    assert options["stepTreeExpansion"] == "expanded"
    assert options["defaultSortBy"] == "name,asc"

    results = _extract_embedded_json(html, "data/test-results/")
    assert len(results) == 1
    label_names = {label["name"] for label in results[0]["labels"]}
    assert {"feature", "story", "tag", "severity"}.issubset(label_names)
    assert label_names.isdisjoint({"host", "thread", "framework", "language", "package"})


@pytest.mark.skipif(not HAS_ALLURE, reason="requires allure CLI on PATH")
def test_honors_repo_allurerc_and_still_strips_ga(tmp_path: Path) -> None:
    project = tmp_path / "custom-app"
    project.mkdir()
    _write_result(project)
    (project / "allurerc.yaml").write_text(
        "name: Custom Spec Title\n"
        "hideLabels:\n"
        "  - host\n"
        "plugins:\n"
        "  awesome:\n"
        "    options:\n"
        "      singleFile: true\n"
        "      layout: base\n"
        "      defaultSortBy: status,asc\n",
        encoding="utf-8",
    )

    res = _run_spec(project, "--no-run", "--no-open")
    assert res.returncode == 0, res.stderr

    html = (project / "spec/index.html").read_text(encoding="utf-8")
    assert "googletagmanager.com" not in html
    options = _extract_report_options(html)
    assert options["reportName"] == "Custom Spec Title"
    assert options["layout"] == "base"
    assert options["defaultSortBy"] == "status,asc"


def test_failing_acceptance_run_still_builds_opens_and_preserves_exit_code(tmp_path: Path) -> None:
    project = tmp_path / "failing-app"
    project.mkdir()
    _write_result(project, status="failed")

    bin_dir = tmp_path / "bin"
    bin_dir.mkdir()
    opened_log = tmp_path / "opened.log"
    allure_log = tmp_path / "allure.log"

    (bin_dir / "mise").write_text(
        "#!/bin/sh\n"
        'if [ "$1" = "tasks" ] && [ "$2" = "info" ] && [ "$3" = "test:acceptance" ]; then exit 0; fi\n'
        'if [ "$1" = "run" ] && [ "$2" = "test:acceptance" ]; then exit 7; fi\n'
        "exit 1\n",
        encoding="utf-8",
    )
    (bin_dir / "mise").chmod(0o755)

    (bin_dir / "allure").write_text(
        "#!/bin/sh\n"
        f'printf "%s\\n" "$*" > "{allure_log}"\n'
        'out="spec"\n'
        'while [ "$#" -gt 0 ]; do\n'
        '  if [ "$1" = "--output" ]; then out="$2"; shift 2; continue; fi\n'
        "  shift\n"
        "done\n"
        'mkdir -p "${out}"\n'
        'cat >"${out}/index.html" <<HTML\n'
        '<html><body><script async src="https://www.googletagmanager.com/gtag/js?id=G-TEST"></script>'
        "<script>window.dataLayer = [];</script><h1>Spec</h1></body></html>\n"
        "HTML\n",
        encoding="utf-8",
    )
    (bin_dir / "allure").chmod(0o755)

    for opener in ("xdg-open", "open"):
        opener_path = bin_dir / opener
        opener_path.write_text(f'#!/bin/sh\nprintf "%s\\n" "$1" > "{opened_log}"\n', encoding="utf-8")
        opener_path.chmod(0o755)

    env = {**os.environ, "PATH": f"{bin_dir}:{os.environ['PATH']}"}
    res = _run_spec(project, env=env)

    assert res.returncode == 7
    assert res.stdout.strip() == "spec/index.html"
    assert opened_log.read_text(encoding="utf-8").strip() == "spec/index.html"
    assert "generate" in allure_log.read_text(encoding="utf-8")
    html = (project / "spec/index.html").read_text(encoding="utf-8")
    assert "googletagmanager.com" not in html
    assert "<h1>Spec</h1>" in html


def test_warns_when_test_acceptance_task_is_missing(tmp_path: Path) -> None:
    project = tmp_path / "no-task-app"
    project.mkdir()
    _write_result(project)

    bin_dir = tmp_path / "bin"
    bin_dir.mkdir()
    (bin_dir / "mise").write_text("#!/bin/sh\nexit 1\n", encoding="utf-8")
    (bin_dir / "mise").chmod(0o755)
    (bin_dir / "allure").write_text(
        "#!/bin/sh\nmkdir -p spec\nprintf '<html>ok</html>' > spec/index.html\n",
        encoding="utf-8",
    )
    (bin_dir / "allure").chmod(0o755)

    env = {**os.environ, "PATH": f"{bin_dir}:{os.environ['PATH']}"}
    res = _run_spec(project, "--no-open", env=env)

    assert res.returncode == 0
    assert "no mise test:acceptance task found" in res.stderr


def test_stubbed_allure_switches_between_repo_config_and_fallback(tmp_path: Path) -> None:
    bin_dir = tmp_path / "bin"
    bin_dir.mkdir()
    argv_log = tmp_path / "allure-argv.txt"
    (bin_dir / "allure").write_text(
        f'#!/bin/sh\nprintf "%s\\n" "$*" > "{argv_log}"\nmkdir -p spec\nprintf \'<html>ok</html>\' > spec/index.html\n',
        encoding="utf-8",
    )
    (bin_dir / "allure").chmod(0o755)
    env = {"HOME": str(tmp_path), "PATH": f"{bin_dir}{os.pathsep}/usr/bin{os.pathsep}/bin"}

    fallback_proj = tmp_path / "fallback-app"
    fallback_proj.mkdir()
    _write_result(fallback_proj)
    res_fallback = _run_spec(fallback_proj, "--no-run", "--no-open", env=env)
    assert res_fallback.returncode == 0, res_fallback.stderr
    fallback_argv = argv_log.read_text(encoding="utf-8")
    assert "--config " in fallback_argv
    assert "--name fallback-app Acceptance Spec" in fallback_argv

    configured_proj = tmp_path / "configured-app"
    configured_proj.mkdir()
    _write_result(configured_proj)
    (configured_proj / "allurerc.yaml").write_text("name: Repo Spec\n", encoding="utf-8")
    res_configured = _run_spec(configured_proj, "--no-run", "--no-open", env=env)
    assert res_configured.returncode == 0, res_configured.stderr
    configured_argv = argv_log.read_text(encoding="utf-8")
    assert "--config " not in configured_argv
    assert "--name " not in configured_argv


@pytest.mark.skipif(not HAS_ALLURE, reason="requires allure CLI on PATH")
def test_history_transitions_and_plain_summary_log(tmp_path: Path) -> None:
    project = tmp_path / "history-app"
    project.mkdir()
    (project / "allurerc.yaml").write_text(
        "name: History Spec\n"
        "output: ./spec\n"
        "historyPath: .cache/history.jsonl\n"
        "historyLimit: 20\n"
        "hideLabels: [host, thread, framework, language, package]\n"
        "plugins:\n"
        "  awesome:\n"
        "    options:\n"
        "      singleFile: true\n"
        "      groupBy: [epic, feature, story]\n"
        "      layout: split\n"
        "      stepTreeExpansion: expanded\n"
        "      defaultSortBy: name,asc\n",
        encoding="utf-8",
    )

    _write_result(project, status="failed", name="Places a valid order (EUR)")
    first = _run_spec(project, "--no-run", "--no-open")
    assert first.returncode == 0, first.stderr

    # Second run fixes the first scenario and adds a new one.
    results_dir = project / ".cache/allure-results"
    for existing in results_dir.glob("*-result.json"):
        existing.unlink()
    _write_result(project, status="passed", name="Places a valid order (EUR)")
    (results_dir / "002-result.json").write_text(
        json.dumps(
            {
                "uuid": "22222222-2222-2222-2222-222222222222",
                "historyId": "hist-promo",
                "fullName": "tests.acceptance.test_orders.TestCheckout#test_promo",
                "name": "Applies promo code",
                "status": "passed",
                "start": 1700000010000,
                "stop": 1700000010100,
                "labels": [
                    {"name": "feature", "value": "Order Checkout"},
                    {"name": "story", "value": "Discounts"},
                ],
                "steps": [
                    {
                        "name": "POST /orders with SAVE10",
                        "status": "passed",
                        "start": 1700000010010,
                        "stop": 1700000010080,
                    },
                ],
            }
        ),
        encoding="utf-8",
    )
    second = _run_spec(project, "--no-run", "--no-open")
    assert second.returncode == 0, second.stderr

    history_lines = (project / ".cache/history.jsonl").read_text(encoding="utf-8").splitlines()
    assert len(history_lines) == 2

    html = (project / "spec/index.html").read_text(encoding="utf-8")
    transitions = {item["name"]: item.get("transition") for item in _extract_embedded_json(html, "data/test-results/")}
    assert transitions == {
        "Places a valid order (EUR)": "fixed",
        "Applies promo code": "new",
    }

    assert ALLURE_BIN is not None
    log = subprocess.run(
        [str(ALLURE_BIN), "log", ".cache/allure-results", "--group-by", "feature", "--all-steps"],
        cwd=project,
        env={**os.environ, "NO_COLOR": "1", "NO_UPDATE_NOTIFIER": "1"},
        capture_output=True,
        text=True,
        timeout=30,
        check=False,
    )
    assert log.returncode == 0, log.stderr
    assert "\x1b[" not in log.stdout
    assert "Order Checkout" in log.stdout
    assert "Places a valid order (EUR)" in log.stdout
    assert "Applies promo code" in log.stdout
    assert "POST /orders with SAVE10" in log.stdout
