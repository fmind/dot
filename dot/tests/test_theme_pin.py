from __future__ import annotations

import hashlib
import io
from pathlib import Path

import pytest

from dot_tasks import theme_pin

OLD_REV = "0" * 40
NEW_REV = "a" * 40
OLD_SHA = "1" * 64


class _FakeResponse(io.BytesIO):
    def __init__(self, payload: bytes, url: str) -> None:
        super().__init__(payload)
        self.url = url


def test_pin_updates_revision_archive_and_file_checksums() -> None:
    template = (
        f'{{{{ $rev := "{OLD_REV}" }}}}\n'
        '[".agents"]\n'
        '    url = "https://github.com/fmind/theme/archive/{{ $rev }}.tar.gz"\n'
        f'    checksum.sha256 = "{OLD_SHA}"\n'
        '[".config/eza/theme.yml"]\n'
        '    url = "{{ $base }}/themes/eza/theme.yml"\n'
        f'    checksum.sha256 = "{OLD_SHA}"\n'
    )
    eza_bytes = b"eza-theme-bytes\n"
    archive_sha = "b" * 64

    updated = theme_pin.pin(
        template,
        NEW_REV,
        read_upstream=lambda rel: {"themes/eza/theme.yml": eza_bytes}[rel],
        archive_sha256=lambda rev: archive_sha if rev == NEW_REV else "bad",
    )

    assert f'{{{{ $rev := "{NEW_REV}" }}}}' in updated
    assert f'checksum.sha256 = "{archive_sha}"' in updated
    assert f'checksum.sha256 = "{hashlib.sha256(eza_bytes).hexdigest()}"' in updated

    with pytest.raises(ValueError, match="revision variable not found"):
        theme_pin.pin("no rev here", NEW_REV, read_upstream=lambda _: b"")
    with pytest.raises(ValueError, match="no checksummed theme entries"):
        theme_pin.pin(f'{{{{ $rev := "{OLD_REV}" }}}}\n', NEW_REV, read_upstream=lambda _: b"")


def test_fetch_archive_sha256_validates_revision_scheme_and_size(monkeypatch: pytest.MonkeyPatch) -> None:
    with pytest.raises(ValueError, match="invalid theme revision"):
        theme_pin.fetch_archive_sha256("not-a-sha")

    payload = b"tarball-bytes"
    monkeypatch.setattr(
        theme_pin.urllib.request,
        "urlopen",
        lambda url, **_kw: _FakeResponse(payload, url),
    )
    assert theme_pin.fetch_archive_sha256(NEW_REV) == hashlib.sha256(payload).hexdigest()

    monkeypatch.setattr(
        theme_pin.urllib.request,
        "urlopen",
        lambda _url, **_kw: _FakeResponse(payload, "http://insecure.example/archive.tar.gz"),
    )
    with pytest.raises(ValueError, match="unexpected archive redirect scheme"):
        theme_pin.fetch_archive_sha256(NEW_REV)

    monkeypatch.setattr(theme_pin, "_MAX_ARCHIVE_BYTES", 8)
    monkeypatch.setattr(
        theme_pin.urllib.request,
        "urlopen",
        lambda url, **_kw: _FakeResponse(b"0123456789", url),
    )
    with pytest.raises(ValueError, match="exceeds 8 bytes"):
        theme_pin.fetch_archive_sha256(NEW_REV)


def test_parse_stale_copies_and_sync_raw_copies(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    assert theme_pin.parse("--colors=path:fg:blue\n--smart-case\n", "a.ripgreprc") == {
        "colors": ["--colors=path:fg:blue"]
    }
    assert theme_pin.parse('palette = "fmind"\n', "a.toml") == {"palette": "fmind"}
    with pytest.raises(ValueError, match="unsupported theme format"):
        theme_pin.parse("{}", "a.json")

    monkeypatch.setattr(theme_pin, "ROOT", tmp_path)
    monkeypatch.setattr(theme_pin, "COPIED", {"local.toml": ("upstream.toml", (("palette",),))})
    assert theme_pin.stale_copies(lambda _: b'palette = "fmind"\n', read=lambda _: 'palette = "fmind"\n') == []
    assert theme_pin.stale_copies(lambda _: b'palette = "fmind"\n', read=lambda _: 'palette = "other"\n') == [
        "local.toml: palette differs from upstream.toml"
    ]

    monkeypatch.setattr(theme_pin, "RAW_COPIES", {"out/fmind.typ": "themes/typst/fmind.typ"})
    assert theme_pin.sync_raw_copies(lambda _: b"// typst\n") == ["out/fmind.typ"]
    assert (tmp_path / "out/fmind.typ").read_bytes() == b"// typst\n"
    assert theme_pin.sync_raw_copies(lambda _: b"// typst\n") == []
