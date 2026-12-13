"""Verify the workstation ImageMagick security policy and live enforcement."""

from __future__ import annotations

import os
import subprocess
import xml.etree.ElementTree as ET
from pathlib import Path

import pytest

from repo_helpers import ROOT, native_binary

POLICY_DIR = ROOT / "dot_config/imagemagick"
POLICY_FILE = POLICY_DIR / "policy.xml"


def _resolve_magick() -> Path | None:
    binary = native_binary("magick")
    if binary is None:
        return None
    try:
        probe = subprocess.run([str(binary), "-version"], capture_output=True, timeout=15, check=False)
    except OSError, subprocess.TimeoutExpired:
        return None
    return binary if probe.returncode == 0 else None


MAGICK_BIN = _resolve_magick()
HAS_MAGICK = MAGICK_BIN is not None


def _run_magick(cwd: Path, *args: str) -> subprocess.CompletedProcess[str]:
    assert MAGICK_BIN is not None
    env = {
        **os.environ,
        "MAGICK_CONFIGURE_PATH": str(POLICY_DIR),
        "PATH": f"{MAGICK_BIN.parent}{os.pathsep}{os.environ.get('PATH', '')}",
    }
    return subprocess.run(
        [str(MAGICK_BIN), *args],
        cwd=cwd,
        env=env,
        capture_output=True,
        text=True,
        stdin=subprocess.DEVNULL,
        timeout=30,
        check=False,
    )


def test_policy_xml_declares_required_hardening_rules() -> None:
    root = ET.fromstring(POLICY_FILE.read_text(encoding="utf-8"))  # noqa: S314 - repo-owned static policy file
    assert root.tag == "policymap"

    policies = [elem.attrib for elem in root.findall("policy")]
    denied_paths = {p.get("pattern") for p in policies if p.get("domain") == "path" and p.get("rights") == "none"}
    assert {"@*", "|*", "[Ff][Dd]:*", "/etc/*", "/proc/*", "/sys/*"}.issubset(denied_paths)

    assert any(
        p.get("domain") == "delegate" and p.get("rights") == "none" and p.get("pattern") == "*" for p in policies
    )
    assert any(p.get("domain") == "filter" and p.get("rights") == "none" and p.get("pattern") == "*" for p in policies)

    denied_coders: set[str] = set()
    for p in policies:
        if p.get("domain") == "coder" and p.get("rights") == "none":
            pattern = p.get("pattern", "").strip("{}")
            denied_coders.update(token.strip() for token in pattern.split(",") if token.strip())
    assert {"HTTPS", "HTTP", "URL", "PDF", "PS", "EPS", "XPS", "MVG", "MSVG", "MSL", "TEXT", "LABEL"}.issubset(
        denied_coders
    )

    resources = {p.get("name"): p.get("value") for p in policies if p.get("domain") == "resource"}
    assert {"thread", "time", "file", "memory", "map", "area", "disk", "list-length", "width", "height"}.issubset(
        resources
    )
    system_rules = {p.get("name"): p.get("value") for p in policies if p.get("domain") == "system"}
    assert system_rules.get("filename:literal") == "true"
    assert {"max-memory-request", "max-profile-size", "max-profile-count"}.issubset(system_rules)

    denied_modules: set[str] = set()
    for p in policies:
        if p.get("domain") == "module" and p.get("rights") == "none":
            pattern = p.get("pattern", "").strip("{}")
            denied_modules.update(token.strip() for token in pattern.split(",") if token.strip())
    assert {"MSL", "URL", "VIDEO"}.issubset(denied_modules)


@pytest.mark.skipif(not HAS_MAGICK, reason="requires magick CLI on PATH")
def test_policy_allows_snacks_and_rsvg_workflows(tmp_path: Path) -> None:
    sample = tmp_path / "sample.jpg"
    make = _run_magick(tmp_path, "-size", "64x64", "xc:navy", str(sample))
    assert make.returncode == 0, make.stderr

    ident = _run_magick(tmp_path, "identify", "-format", "%m %[fx:w]x%[fx:h] %xx%y", f"{sample}[0]")
    assert ident.returncode == 0, ident.stderr
    assert ident.stdout.startswith("JPEG 64x64 ")

    out_png = tmp_path / "out.png"
    out_info = tmp_path / "out.png.info"
    convert = _run_magick(
        tmp_path,
        f"{sample}[0]",
        "-scale",
        "1920x1080>",
        "-write",
        str(out_png),
        "-identify",
        "-format",
        "%m %[fx:w]x%[fx:h] %xx%y",
        str(out_info),
    )
    assert convert.returncode == 0, convert.stderr
    assert out_png.is_file()
    assert out_info.read_text(encoding="utf-8").startswith("JPEG 64x64 ")

    svg = tmp_path / "logo.svg"
    svg.write_text(
        '<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32"><rect width="32" height="32" fill="#174ea6"/></svg>',
        encoding="utf-8",
    )
    logo_png = tmp_path / "logo.png"
    rsvg = _run_magick(tmp_path, "-background", "none", "-density", "192", f"rsvg:{svg}", str(logo_png))
    assert rsvg.returncode == 0, rsvg.stderr
    assert logo_png.is_file()


@pytest.mark.skipif(not HAS_MAGICK, reason="requires magick CLI on PATH")
@pytest.mark.parametrize(
    ("args_template", "expected_marker"),
    [
        (["mvg:{fixture}", "out.png"], "security policy"),
        (["msvg:{fixture}", "out.png"], "security policy"),
        (["msl:{msl_fixture}", "out.png"], "security policy"),
        (["pdf:{fixture}", "out.png"], "security policy"),
        (["ps:{fixture}", "out.png"], "security policy"),
        (["eps:{fixture}", "out.png"], "security policy"),
        (["text:{fixture}", "out.png"], "security policy"),
        (["label:hello", "out.png"], "security policy"),
        (["png:/etc/hosts", "out.png"], "security policy"),
        (["png:@/etc/hosts", "out.png"], "security policy"),
        (["png:|id", "out.png"], "security policy"),
        (["png:fd:0", "out.png"], "security policy"),
        (["-size", "20000x100", "xc:white", "out.png"], "exceeds limit"),
    ],
)
def test_policy_blocks_dangerous_coders_paths_and_bombs(
    tmp_path: Path, args_template: list[str], expected_marker: str
) -> None:
    fixture = tmp_path / "payload"
    fixture.write_text("placeholder", encoding="utf-8")
    msl_fixture = tmp_path / "payload.msl"
    msl_fixture.write_text("<image/>", encoding="utf-8")
    args = [arg.format(fixture=fixture, msl_fixture=msl_fixture) for arg in args_template]
    res = _run_magick(tmp_path, *args)
    assert res.returncode != 0
    assert expected_marker in res.stderr
