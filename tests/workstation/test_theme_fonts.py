"""Render font and theme externals and verify checksums and skill references."""

from __future__ import annotations

import re
import tomllib
from pathlib import Path
from typing import Any

import pytest

from repo_helpers import ROOT, chezmoi


@pytest.fixture(scope="module")
def rendered_externals(tmp_path_factory: pytest.TempPathFactory) -> dict[str, dict[str, Any]]:
    template = (ROOT / ".chezmoiexternal.toml.tmpl").read_text(encoding="utf-8")
    return tomllib.loads(chezmoi(tmp_path_factory.mktemp("chezmoi"), "execute-template", stdin=template))


@pytest.mark.parametrize(("platform", "prefix"), [("linux", ".local/share/fonts"), ("darwin", "Library/Fonts")])
def test_font_installation_targets(platform: str, prefix: str, tmp_path: Path) -> None:
    template = (
        '{{ with dict "chezmoi" (dict "os" "'
        + platform
        + '") }}\n'
        + (ROOT / ".chezmoiexternal.toml.tmpl").read_text(encoding="utf-8")
        + "\n{{ end }}"
    )
    targets = tomllib.loads(chezmoi(tmp_path, "execute-template", stdin=template))
    for family in ("GoogleSans", "GoogleSansCodeOfficial", "GoogleSansCode"):
        entry = targets[f"{prefix}/{family}"]
        assert entry["type"] == "archive"
        assert "/releases/download/v" in entry["url"]
        assert re.fullmatch(r"[0-9a-f]{64}", entry["checksum"]["sha256"])
    assert f"{prefix}/GoogleSans-OFL.txt" in targets
    assert "OFL.txt" in targets[f"{prefix}/GoogleSansCodeOfficial"]["include"]
    for target, entry in targets.items():
        url = entry["url"]
        assert url.startswith("https://"), target
        assert "refreshPeriod" not in entry, target
        assert re.fullmatch(r"[0-9a-f]{64}", entry.get("checksum", {}).get("sha256", "")), target
        assert re.search(r"/[0-9a-f]{40}(?:/|\.tar\.gz$)", url) or "/releases/download/v" in url, target


def test_theme_externals_pinned_typst_copy_and_skill_references(
    rendered_externals: dict[str, dict[str, Any]],
) -> None:
    themes = {t: e for t, e in rendered_externals.items() if "fmind/theme" in e.get("url", "")}
    assert {
        ".agents",
        ".config/fish/themes/fmind.theme",
        ".config/nvim/colors/fmind.lua",
        ".config/git/theme.gitconfig",
        ".config/git/colors.gitconfig",
        ".pi/agent/themes/fmind.json",
    } <= set(themes)
    shas = {
        re.findall(r"fmind/theme/(?:archive/)?([0-9a-f]{40})(?:/|\.tar\.gz$)", e["url"])[0] for e in themes.values()
    }
    assert len(shas) == 1

    agents_entry = rendered_externals[".agents"]
    assert agents_entry["type"] == "archive"
    assert agents_entry["stripComponents"] == 1
    includes = set(agents_entry["include"])
    assert "*/DESIGN.md" in includes
    assert "*/themes/typst/fmind.typ" in includes
    assert (ROOT / "dot_agents/typst/packages/local/fmind/0.1.0/fmind.typ").is_file()

    # Skills reference only deployed ~/.agents/themes/* files extracted by the .agents archive.
    deployed_themes = {
        f".agents/{pattern.removeprefix('*/')}"
        for pattern in includes
        if pattern.startswith("*/themes/") and pattern.count("/") == 3
    }
    referenced = {
        m.removeprefix("~/")
        for path in (ROOT / "skills").rglob("*")
        if path.suffix in {".md", ".tape"} and path.is_file()
        for m in re.findall(r"~/\.agents/themes/[\w-]+/[\w.-]+\.\w+", path.read_text(encoding="utf-8"))
    }
    assert referenced
    assert referenced <= deployed_themes
