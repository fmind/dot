"""Validate mechanical Vale prose rules and repository starter templates."""

from __future__ import annotations

import json
import os
import subprocess
from pathlib import Path

import pytest

from repo_helpers import ROOT, native_binary


def _run_vale(vale: Path, config: Path, *targets: Path, cwd: Path | None = None) -> subprocess.CompletedProcess[str]:
    target_args = [
        str(target.relative_to(cwd)) if cwd is not None and target.is_relative_to(cwd) else str(target)
        for target in targets
    ]
    return subprocess.run(
        [str(vale), "--no-global", "--config", str(config), "--output=JSON", *target_args],
        cwd=cwd,
        stdin=subprocess.DEVNULL,
        capture_output=True,
        text=True,
        timeout=20,
        check=False,
    )


def test_vale_catches_mechanical_prose_defects_and_honors_scopes(tmp_path: Path) -> None:
    vale = native_binary("vale")
    if vale is None:
        if os.environ.get("CI"):
            pytest.fail("Vale binary must be installed in CI via mise.toml")
        pytest.skip("Vale binary is required for live prose-rule verification")

    config = ROOT / "dot_config/vale/dot_vale.ini"
    bad = tmp_path / "bad.md"
    bad.write_text(
        "Shipped today — ready for review.\n\n🟢 Status emoji in stakeholder prose.\n\n🚀 Launch emoji also fails.\n",
        encoding="utf-8",
    )
    bad_readme = tmp_path / "README.md"
    bad_readme.write_text("Fast CLI 🚀 for daily work.\n", encoding="utf-8")
    bad_identity = tmp_path / "IDENTITY.md"
    bad_identity.write_text("Keep copy clean — ok.\n", encoding="utf-8")
    bad_html = tmp_path / "bad.html"
    bad_html.write_text(
        "<p>Update &mdash; ready now.</p>\n<table><tr><td>Bad — text</td></tr></table>\n", encoding="utf-8"
    )
    bad_htm = tmp_path / "bad.htm"
    bad_htm.write_text("<p>Status ✅ ready.</p>\n", encoding="utf-8")
    bad_typ = tmp_path / "bad.typ"
    bad_typ.write_text("= Launch\nFast — clean launch 🚀.\n", encoding="utf-8")

    bad_agents = tmp_path / ".agents" / "AGENTS.md"
    bad_agents.parent.mkdir(parents=True, exist_ok=True)
    bad_agents.write_text("Use separate sentences — never em dashes.\n", encoding="utf-8")
    bad_supagent = tmp_path / ".agents" / "supagents" / "demo-reviewer.md"
    bad_supagent.parent.mkdir(parents=True, exist_ok=True)
    bad_supagent.write_text("Flag defects — never em dashes.\n", encoding="utf-8")
    bad_skill = tmp_path / "skills" / "demo" / "SKILL.md"
    bad_skill.parent.mkdir(parents=True, exist_ok=True)
    bad_skill.write_text("Use separate sentences — keep diffs small.\n", encoding="utf-8")

    blocking_run = _run_vale(
        vale, config, bad, bad_readme, bad_identity, bad_html, bad_htm, bad_typ, bad_agents, bad_supagent, bad_skill
    )
    assert blocking_run.returncode == 1, blocking_run.stdout + blocking_run.stderr
    blocking = json.loads(blocking_run.stdout)
    bad_by_check = {(item["Line"], item["Check"]): item["Severity"] for item in blocking[str(bad)]}
    assert bad_by_check == {
        (1, "Fmind.EmDash"): "error",
        (3, "Fmind.StatusEmoji"): "error",
        (5, "Fmind.StatusEmoji"): "error",
    }
    assert [(i["Check"], i["Severity"]) for i in blocking[str(bad_readme)]] == [("Fmind.StatusEmoji", "error")]
    assert [(i["Check"], i["Severity"]) for i in blocking[str(bad_identity)]] == [("Fmind.EmDash", "error")]
    assert [(i["Line"], i["Check"], i["Severity"]) for i in blocking[str(bad_html)]] == [
        (1, "Fmind.EmDash", "error"),
        (2, "Fmind.EmDash", "error"),
    ]
    assert [(i["Check"], i["Severity"]) for i in blocking[str(bad_htm)]] == [("Fmind.StatusEmoji", "error")]
    assert {(i["Check"], i["Severity"]) for i in blocking[str(bad_typ)]} == {
        ("Fmind.EmDash", "error"),
        ("Fmind.StatusEmoji", "error"),
    }
    assert [(i["Check"], i["Severity"]) for i in blocking[str(bad_agents)]] == [("Fmind.EmDash", "error")]
    assert [(i["Check"], i["Severity"]) for i in blocking[str(bad_supagent)]] == [("Fmind.EmDash", "error")]
    assert [(i["Check"], i["Severity"]) for i in blocking[str(bad_skill)]] == [("Fmind.EmDash", "error")]

    advisory_html = tmp_path / "advisory.html"
    advisory_html.write_text("<p>Owner · Date · Status.</p>\n", encoding="utf-8")
    advisory_typ = tmp_path / "advisory.typ"
    advisory_typ.write_text("Owner · Date · Status.\n", encoding="utf-8")
    advisory_run = _run_vale(vale, config, advisory_html, advisory_typ)
    assert advisory_run.returncode == 0, advisory_run.stdout + advisory_run.stderr
    advisory_json = json.loads(advisory_run.stdout)
    assert {(i["Check"], i["Severity"]) for i in advisory_json[str(advisory_html)]} == {
        ("Fmind.MiddotStrip", "warning"),
    }
    assert {(i["Check"], i["Severity"]) for i in advisory_json[str(advisory_typ)]} == {
        ("Fmind.MiddotStrip", "warning"),
    }

    clean_files = {
        tmp_path / "clean.md": (
            "**Batch imports are healthy again: approve PR 418 before 17:00 UTC.**\n\n"
            "| Metric | Value |\n| --- | --- |\n| Latency | — |\n\n"
            "L'équipe d'ingénierie valide l'architecture aujourd'hui.\n"  # typos: ignore-line
        ),
        tmp_path / "sub" / "README.md": "Owner · Date · Status.\n",
        tmp_path / "docs" / "guide.md": "Owner · Date · Status.\n",
        tmp_path / "AGENTS.md": "Avoid `—` and `🚀` in prose.\n",
        tmp_path / "LICENSE.md": "Granted — test 🚀.\n",
        tmp_path / "sub" / "LICENSE.txt": "Granted — test 🚀.\n",
        tmp_path / ".venv" / "lib" / "pkg" / "LICENSE.txt": "Granted — test 🚀.\n",
        tmp_path / ".venv" / "AGENTS.md": "Granted — test 🚀.\n",
        tmp_path / ".agents" / "calibrations" / "demo" / "LOG.md": "Scratch — test 🚀.\n",
        tmp_path / ".agents" / "prompts" / "scratch.md": "Scratch — test 🚀.\n",
        tmp_path / ".agents" / "tmp" / "notes.md": "Scratch — test 🚀.\n",
        tmp_path / "node_modules" / "pkg" / "README.md": "Shipped — test 🚀.\n",
        tmp_path / "page.html": (
            "<!doctype html><p>Clean outcome.</p><code>&mdash;</code>"
            "<table><tr><td>Latency</td><td>—</td><td>&mdash;</td></tr></table>\n"
        ),
    }
    for path, content in clean_files.items():
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content, encoding="utf-8")
    for cwd in (None, tmp_path):
        clean_run = _run_vale(vale, config, *clean_files, cwd=cwd)
        assert clean_run.returncode == 0, clean_run.stdout + clean_run.stderr
        assert json.loads(clean_run.stdout) == {}


def test_repo_vale_config_enforces_rules_and_honors_repo_skips(tmp_path: Path) -> None:
    vale = native_binary("vale")
    if vale is None:
        if os.environ.get("CI"):
            pytest.fail("Vale binary must be installed in CI via mise.toml")
        pytest.skip("Vale binary is required for external template regression verification")

    cfg = (
        (ROOT / ".vale.ini")
        .read_text(encoding="utf-8")
        .replace(
            "StylesPath = dot_config/vale/styles",
            f"StylesPath = {ROOT / 'dot_config/vale/styles'}",
        )
    )
    (tmp_path / ".vale.ini").write_text(cfg, encoding="utf-8")
    enforced = (
        ("skills/docs/references/repository/templates/README.md", {"Fmind.EmDash", "Fmind.StatusEmoji"}),
        ("skills/docs/references/site/templates/index.md", {"Fmind.EmDash", "Fmind.StatusEmoji"}),
        ("skills/draft/templates/wireframe-doc.typ", {"Fmind.EmDash", "Fmind.MiddotStrip", "Fmind.StatusEmoji"}),
        (
            "skills/write/references/typst-deck/templates/deck.typ",
            {"Fmind.EmDash", "Fmind.MiddotStrip", "Fmind.StatusEmoji"},
        ),
        ("skills/humanize/SKILL.md", {"Fmind.EmDash", "Fmind.StatusEmoji"}),
        ("skills/gcloud/SKILL.md", {"Fmind.EmDash", "Fmind.StatusEmoji"}),
        ("dot_agents/supagents/fmind-review-human.md", {"Fmind.EmDash", "Fmind.StatusEmoji"}),
        ("CHANGELOG.md", {"Fmind.EmDash"}),
    )
    skipped = (
        ".agents/calibrations/2026-12-01_demo/LOG.md",
        ".agents/prompts/scratch.md",
        ".agents/tmp/notes.md",
        "build/out.md",
        "dist/out.md",
        "dot_agents/typst/packages/local/fmind/0.1.0/fmind.typ",
        "LICENSE.txt",
    )
    probes: list[Path] = []
    for rel, _ in enforced:
        probe = tmp_path / rel
        probe.parent.mkdir(parents=True, exist_ok=True)
        probe.write_text("Owner · Date — which must fail. Ready 🚀.\n", encoding="utf-8")
        probes.append(probe)
    for rel in skipped:
        probe = tmp_path / rel
        probe.parent.mkdir(parents=True, exist_ok=True)
        probe.write_text("Owner · Date — ignored here. Ready 🚀.\n", encoding="utf-8")
        probes.append(probe)

    res = _run_vale(vale, tmp_path / ".vale.ini", *probes, cwd=tmp_path)
    assert res.returncode == 1
    results = json.loads(res.stdout)
    for rel, expected_checks in enforced:
        checks = {item["Check"] for item in results[rel]}
        assert checks == expected_checks, rel
    for rel in skipped:
        assert rel not in results, rel


def test_repo_and_workstation_vale_configs_share_core_rules() -> None:
    import configparser

    def _parse(path: Path) -> configparser.ConfigParser:
        parser = configparser.ConfigParser(interpolation=None)
        parser.optionxform = str  # ty: ignore[invalid-assignment]
        parser.read_string("[DEFAULT]\n" + path.read_text(encoding="utf-8"))
        return parser

    repo_cfg = _parse(ROOT / ".vale.ini")
    home_cfg = _parse(ROOT / "dot_config/vale/dot_vale.ini")
    for key in ("MinAlertLevel", "IgnoredScopes", "SkippedScopes"):
        assert repo_cfg["DEFAULT"][key] == home_cfg["DEFAULT"][key], key
    for section in (
        "*.{md,mdx,txt,html,htm,typ}",
        "*.{html,htm,typ}",
        "**/{.venv,venv,node_modules,vendor,dist,build}/**",
        "**/.agents/{calibrations,prompts,tmp}/**",
        "**/LICENSE.*",
    ):
        repo_items = {k: v for k, v in repo_cfg[section].items() if k != "StylesPath"}
        home_items = {k: v for k, v in home_cfg[section].items() if k != "StylesPath"}
        assert repo_items == home_items, section
