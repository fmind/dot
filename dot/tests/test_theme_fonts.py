"""Render font and theme externals and verify git-based fmind/theme pinning."""

from __future__ import annotations

import hashlib
import os
import re
import subprocess
import tomllib
from contextlib import contextmanager
from pathlib import Path
from typing import Any

import pytest

from dot_tasks import theme_pin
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


def test_copied_theme_registry_parsers_and_staleness(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    listed = subprocess.check_output(
        ["git", "grep", "--untracked", "-l", "fmind/theme/blob/main/themes/", "--", ":!dot/"],
        cwd=ROOT,
        text=True,
        timeout=15,
    )
    assert set(listed.split()) == set(theme_pin.COPIED)

    assert theme_pin.parse("--hidden\n--colors=path:style:bold\n", "ripgrep/fmind.ripgreprc") == {
        "colors": ["--colors=path:style:bold"]
    }
    assert "theme = fmind" in theme_pin.render(ROOT / "dot_config/ghostty/config.tmpl")
    assert 'palette = "fmind"' in theme_pin.render(ROOT / "dot_config/starship.toml")
    with pytest.raises(ValueError, match="unsupported theme format"):
        theme_pin.parse("data", "theme.txt")

    source = "dot_config/starship.toml"
    monkeypatch.setattr(theme_pin, "COPIED", {source: ("themes/starship/fmind.toml", (("palette",), ("palettes",)))})
    local = (ROOT / source).read_text(encoding="utf-8")

    def check(up: str) -> list[str]:
        return theme_pin.stale_copies(lambda _p: up.encode(), lambda p: p.read_text(encoding="utf-8"))

    assert check(local) == []
    assert check(local.replace('blue = "#174ea6"', 'blue = "#000000"')) == [
        f"{source}: palettes differs from themes/starship/fmind.toml"
    ]
    assert check(local.replace('palette = "fmind"', "")) == [
        f"{source}: palette differs from themes/starship/fmind.toml"
    ]

    # sync_raw_copies updates stale vendored raw copies atomically and is idempotent.
    monkeypatch.setattr(theme_pin, "ROOT", tmp_path)
    raw_rel = "dot_agents/typst/packages/local/fmind/0.1.0/fmind.typ"
    raw_path = tmp_path / raw_rel
    raw_path.parent.mkdir(parents=True)
    raw_path.write_bytes(b"old-typst")
    assert theme_pin.sync_raw_copies(lambda _p: b"new-typst") == [raw_rel]
    assert raw_path.read_bytes() == b"new-typst"
    assert theme_pin.sync_raw_copies(lambda _p: b"new-typst") == []


def test_theme_pin_checkout_rewrite_and_main(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    template = (
        '{{ $rev := "' + "a" * 40 + '" }}\n'
        '{{ $base := printf "https://raw.githubusercontent.com/fmind/theme/%s" $rev }}\n'
        '[".agents"]\n'
        '    type = "archive"\n'
        '    url = "https://github.com/fmind/theme/archive/{{ $rev }}.tar.gz"\n'
        f'    checksum.sha256 = "{"1" * 64}"\n'
    )
    for rel in ("themes/fish/fmind.fish", "themes/bat/fmind.tmTheme"):
        template += (
            f'["{rel}"]\n    type = "file"\n    url = "{{{{ $base }}}}/{rel}"\n    checksum.sha256 = "{"0" * 64}"\n'
        )
    requested: list[str] = []
    archive_revs: list[str] = []
    fake_archive_sha = hashlib.sha256(b"archive-tarball").hexdigest()
    pinned = theme_pin.pin(
        template,
        "b" * 40,
        lambda rel: (requested.append(rel), b"theme")[1],
        archive_sha256=lambda rev: (archive_revs.append(rev), fake_archive_sha)[1],
    )
    assert requested == ["themes/fish/fmind.fish", "themes/bat/fmind.tmTheme"]
    assert archive_revs == ["b" * 40]
    assert "0" * 64 not in pinned
    assert "1" * 64 not in pinned
    assert "b" * 40 in pinned
    assert fake_archive_sha in pinned
    assert hashlib.sha256(b"theme").hexdigest() in pinned
    with pytest.raises(ValueError, match="theme revision variable"):
        theme_pin.pin(template.replace("a" * 40, "main"), "b" * 40, lambda _p: b"x", lambda _r: fake_archive_sha)
    with pytest.raises(ValueError, match="no checksummed theme entries"):
        theme_pin.pin('{{ $rev := "' + "a" * 40 + '" }}\n', "b" * 40, lambda _p: b"x", lambda _r: fake_archive_sha)

    # checkout_theme clones a local git repo and guards against missing/escaping paths.
    upstream = tmp_path / "upstream"
    upstream.mkdir()
    git_env = os.environ | {
        "GIT_AUTHOR_NAME": "F",
        "GIT_AUTHOR_EMAIL": "f@example.com",
        "GIT_COMMITTER_NAME": "F",
        "GIT_COMMITTER_EMAIL": "f@example.com",
        "GIT_CONFIG_NOSYSTEM": "1",
        "GIT_CONFIG_GLOBAL": os.devnull,
    }
    subprocess.run(["git", "-C", str(upstream), "init", "-q", "-b", "main"], env=git_env, check=True)
    (upstream / "DESIGN.md").write_text("# Design\n", encoding="utf-8")
    subprocess.run(["git", "-C", str(upstream), "add", "DESIGN.md"], env=git_env, check=True)
    subprocess.run(
        ["git", "-C", str(upstream), "-c", "commit.gpgsign=false", "commit", "-q", "-m", "init"],
        env=git_env,
        check=True,
    )
    head_sha = subprocess.check_output(["git", "-C", str(upstream), "rev-parse", "HEAD"], text=True).strip()

    monkeypatch.setattr(theme_pin, "REPOSITORY", str(upstream))
    with theme_pin.checkout_theme() as (sha, reader):
        assert sha == head_sha
        assert reader("DESIGN.md") == b"# Design\n"
        with pytest.raises(FileNotFoundError):
            reader("../escape")
    with theme_pin.checkout_theme(head_sha) as (sha2, reader2):
        assert sha2 == head_sha
        assert reader2("DESIGN.md") == b"# Design\n"

    # main() validation, stale rejection without touching raw copies, auto-sync, and idempotent write.
    ext_file = tmp_path / ".chezmoiexternal.toml.tmpl"
    ext_file.write_text(template, encoding="utf-8")
    raw_file = tmp_path / "dot_agents/typst/packages/local/fmind/0.1.0/fmind.typ"
    raw_file.parent.mkdir(parents=True)
    raw_file.write_bytes(b"old-typst")
    monkeypatch.setattr(theme_pin, "ROOT", tmp_path)
    monkeypatch.setattr(theme_pin, "fetch_archive_sha256", lambda _r: fake_archive_sha)

    monkeypatch.setattr("sys.argv", ["theme_pin", "--revision", "not-a-sha"])
    with pytest.raises(SystemExit) as bad_rev:
        theme_pin.main()
    assert bad_rev.value.code == 2

    @contextmanager
    def fake_checkout(_rev=None):
        yield head_sha, lambda _p: b"theme-bytes"

    monkeypatch.setattr(theme_pin, "checkout_theme", fake_checkout)
    monkeypatch.setattr("sys.argv", ["theme_pin", "--revision", head_sha])
    monkeypatch.setattr(theme_pin, "stale_copies", lambda _r: ["dot_config/starship.toml: stale"])
    assert theme_pin.main() == 1
    assert "Copy the upstream blocks" in capsys.readouterr().err
    assert ext_file.read_text(encoding="utf-8") == template
    assert raw_file.read_bytes() == b"old-typst"

    monkeypatch.setattr(theme_pin, "stale_copies", lambda _r: [])
    assert theme_pin.main() == 0
    out = capsys.readouterr().out
    assert "synced dot_agents/typst/packages/local/fmind/0.1.0/fmind.typ" in out
    assert f"fmind/theme pinned to {head_sha}" in out
    assert raw_file.read_bytes() == b"theme-bytes"
    pinned_text = ext_file.read_text(encoding="utf-8")
    assert head_sha in pinned_text
    assert theme_pin.main() == 0
    assert ext_file.read_text(encoding="utf-8") == pinned_text


def test_fetch_archive_sha256_validates_revision_scheme_and_size(monkeypatch: pytest.MonkeyPatch) -> None:
    import io

    class _FakeResponse(io.BytesIO):
        def __init__(self, payload: bytes, url: str) -> None:
            super().__init__(payload)
            self.url = url

    rev = "a" * 40
    with pytest.raises(ValueError, match="invalid theme revision"):
        theme_pin.fetch_archive_sha256("not-a-sha")

    payload = b"tarball-bytes"
    monkeypatch.setattr(theme_pin.urllib.request, "urlopen", lambda url, **_kw: _FakeResponse(payload, url))
    assert theme_pin.fetch_archive_sha256(rev) == hashlib.sha256(payload).hexdigest()

    monkeypatch.setattr(
        theme_pin.urllib.request,
        "urlopen",
        lambda _url, **_kw: _FakeResponse(payload, "http://insecure.example/archive.tar.gz"),
    )
    with pytest.raises(ValueError, match="unexpected archive redirect scheme"):
        theme_pin.fetch_archive_sha256(rev)

    monkeypatch.setattr(theme_pin, "_MAX_ARCHIVE_BYTES", 8)
    monkeypatch.setattr(theme_pin.urllib.request, "urlopen", lambda url, **_kw: _FakeResponse(b"0123456789", url))
    with pytest.raises(ValueError, match="exceeds 8 bytes"):
        theme_pin.fetch_archive_sha256(rev)
