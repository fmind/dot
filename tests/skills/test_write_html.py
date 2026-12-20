"""Exercise the self-contained offline HTML bundler, theme isolation, and offline gate."""

from __future__ import annotations

import hashlib
import io
import json
import shutil
import subprocess
from pathlib import Path
from types import ModuleType

import pytest

from repo_helpers import ROOT, load_script

SCRIPT = ROOT / "skills/write/references/html/scripts/build_html.py"
TEMPLATE_PAGE = ROOT / "skills/write/references/html/templates/page.py"


@pytest.fixture
def mod() -> ModuleType:
    return load_script("build_html", SCRIPT)


def _write_fake_plugins(plugin_dir: Path) -> Path:
    plugin_dir.mkdir(parents=True, exist_ok=True)
    for name in ("daisyui.mjs", "daisyui-theme.mjs"):
        (plugin_dir / name).write_text("export default {};\n", encoding="utf-8")
    return plugin_dir


def _install_fake_tailwind(
    mod: ModuleType,
    monkeypatch: pytest.MonkeyPatch,
    *,
    css_output: str = "body{color:#202124}",
    fail: bool = False,
) -> list[list[str]]:
    calls: list[list[str]] = []

    def fake_run(command: list[str], **_kwargs: object) -> subprocess.CompletedProcess[str]:
        calls.append(command)
        if fail:
            return subprocess.CompletedProcess(command, 1, "", "syntax error in input.css")
        out_idx = command.index("-o") + 1
        Path(command[out_idx]).write_text(css_output, encoding="utf-8")
        return subprocess.CompletedProcess(command, 0, "", "Done in 12ms\n")

    monkeypatch.setattr(shutil, "which", lambda name: "/bin/tailwindcss" if name == "tailwindcss" else None)
    monkeypatch.setattr(mod.subprocess, "run", fake_run)
    return calls


def test_audit_html_accepts_clean_offline_doc_and_allows_outbound_anchors(mod: ModuleType) -> None:
    clean = (
        "<!doctype html>\n"
        '<html lang="en"><head>'
        '<link rel="icon" href="data:image/svg+xml,%3Csvg/%3E">'
        "<style>.a{fill:url(#grad);background:url(data:image/png;base64,AA==)}</style>"
        "</head><body>"
        '<a href="https://docs.google.com/forms/d/e/test/viewform">Open Form</a>'
        '<img src="data:image/png;base64,AA==" '
        'srcset="data:image/png;base64,AA== 1x, data:image/png;base64,BB== 2x" alt="logo">'
        "<!-- <!doctype html> in comment must not count -->"
        "<script>const sample = '<!doctype html>'; console.log(sample);</script>"
        "</body></html>"
    )
    assert mod.audit_html(clean) == []


def test_audit_html_rejects_external_relative_assets_bad_doctypes_and_size(mod: ModuleType) -> None:
    bad = (
        "<!doctype html>\n<!DOCTYPE html>\n"
        "<html><head>"
        '<link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Inter">'
        '<script src="https://cdn.example.com/lib.js"></script>'
        "<style>@import url('https://cdn.example.com/a.css'); .x{background:url(bg.png);}</style>"
        "</head><body>"
        '<img src="./logo.png" srcset="a.png 1x, https://cdn.example.com/b.png 2x">'
        '<base href="https://cdn.example.com/">'
        '<svg><image href="https://cdn.example.com/icon.png"/><use xlink:href="sprite.svg#a"/></svg>'
        '<div style="background:url(https://cdn.example.com/c.png)"></div>'
        "</body></html>"
    )
    findings = mod.audit_html(bad, max_bytes=100)
    joined = "\n".join(findings)
    assert "2 <!doctype html>" in joined
    assert "<link href>" in joined
    assert "<script src>" in joined
    assert "@import" in joined
    assert "bg.png" in joined
    assert "./logo.png" in joined
    assert "<base href>" in joined
    assert "<image href>" in joined
    assert "<use xlink:href>" in joined
    assert "b.png" in joined
    assert "c.png" in joined
    assert "exceeds --max-bytes" in joined

    assert any("missing <!doctype html>" in f for f in mod.audit_html("<html><body>hi</body></html>"))
    mixed_srcset = (
        '<!doctype html><html><body><img srcset="data:image/png;base64,AA== 1x, https://cdn.example.com/b.png 2x">'
        "</body></html>"
    )
    mixed_findings = mod.audit_html(mixed_srcset)
    assert len(mixed_findings) == 1
    assert "https://cdn.example.com/b.png" in mixed_findings[0]


def test_ensure_daisyui_plugins_verifies_sha256_and_fails_closed(
    mod: ModuleType,
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    cache_dir = tmp_path / "cache"
    cache_dir.mkdir()
    payloads = {"daisyui.mjs": b"daisy-core-bytes", "daisyui-theme.mjs": b"daisy-theme-bytes"}
    fake_assets = {
        name: (f"https://example.com/{name}", hashlib.sha256(data).hexdigest()) for name, data in payloads.items()
    }
    monkeypatch.setattr(mod, "DAISYUI_ASSETS", fake_assets)

    # Cached valid files pass without network.
    for name, data in payloads.items():
        (cache_dir / name).write_bytes(data)
    assert mod.ensure_daisyui_plugins(cache_dir=cache_dir, allow_download=False) == cache_dir.resolve()

    # Corrupt cache fails closed when downloads are disabled.
    (cache_dir / "daisyui.mjs").write_bytes(b"tampered")
    with pytest.raises(RuntimeError, match="downloads disabled"):
        mod.ensure_daisyui_plugins(cache_dir=cache_dir, allow_download=False)

    # Tampered download fails closed on SHA-256 mismatch and does not leave a corrupt cache file.
    fresh_cache = tmp_path / "fresh-cache"
    monkeypatch.setattr(mod.urllib.request, "urlopen", lambda _req, **_kwargs: io.BytesIO(b"wrong-bytes"))
    with pytest.raises(RuntimeError, match="SHA-256 mismatch"):
        mod.ensure_daisyui_plugins(cache_dir=fresh_cache, allow_download=True)
    assert not (fresh_cache / "daisyui.mjs").exists()

    # Symlinked plugin files in --daisyui-dir are refused.
    sym_dir = tmp_path / "sym-plugins"
    sym_dir.mkdir()
    real = tmp_path / "real.mjs"
    real.write_text("export default {};\n", encoding="utf-8")
    (sym_dir / "daisyui.mjs").symlink_to(real)
    (sym_dir / "daisyui-theme.mjs").write_text("export default {};\n", encoding="utf-8")
    with pytest.raises(ValueError, match="Missing or invalid"):
        mod.ensure_daisyui_plugins(plugin_dir=sym_dir)


def test_resolve_theme_isolates_neutral_and_client_from_fmind_brand(
    mod: ModuleType,
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(Path, "home", lambda: tmp_path / "empty-home")
    theme_mjs = tmp_path / "daisyui-theme.mjs"

    fmind_name, fmind_css, fmind_fonts, _ = mod.resolve_theme("fmind", theme_mjs)
    assert fmind_name == "fmind"
    assert "#174ea6" in fmind_css.lower()
    assert "Google Sans" in fmind_fonts
    assert theme_mjs.as_posix() in fmind_css

    neutral_name, neutral_css, neutral_fonts, _ = mod.resolve_theme("neutral", theme_mjs)
    assert neutral_name == "neutral"
    assert "#1f2937" in neutral_css.lower()
    assert "#174ea6" not in neutral_css.lower()
    assert "Google Sans" not in neutral_fonts

    client = tmp_path / "client.css"
    client.write_text('@plugin "daisyui/theme" {\n  name: "acme";\n  --color-primary: #007dbc;\n}\n', encoding="utf-8")
    client_name, client_css, client_fonts, _ = mod.resolve_theme(str(client), theme_mjs)
    assert client_name == "acme"
    assert "#007dbc" in client_css.lower()
    assert "#174ea6" not in client_css.lower()
    assert "Google Sans" not in client_fonts


def test_bundle_and_check_cli_end_to_end_and_failure_preservation(
    mod: ModuleType,
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
) -> None:
    plugins = _write_fake_plugins(tmp_path / "plugins")
    calls = _install_fake_tailwind(mod, monkeypatch, css_output=".btn{background:#1f2937}")

    body = tmp_path / "body.html"
    body.write_text('<main class="p-6"><button class="btn">Run</button></main>\n', encoding="utf-8")
    head = tmp_path / "head.html"
    head.write_text("<script>window.CHART_LIB = true;</script>\n", encoding="utf-8")
    app_js = tmp_path / "app.js"
    app_js.write_text("console.log('</script> </Script> safe');\n", encoding="utf-8")
    out_html = tmp_path / "out.html"

    rc = mod.main(
        [
            "bundle",
            str(body),
            "-o",
            str(out_html),
            "--title",
            "Client Review",
            "--theme",
            "neutral",
            "--head-file",
            str(head),
            "--script-file",
            str(app_js),
            "--daisyui-dir",
            str(plugins),
            "--json",
        ]
    )
    assert rc == 0
    payload = json.loads(capsys.readouterr().out)
    assert payload["ok"] is True
    assert payload["theme"] == "neutral"
    assert len(calls) == 1
    assert (out_html.stat().st_mode & 0o777) == 0o600
    rendered = out_html.read_text(encoding="utf-8")
    assert 'data-theme="neutral"' in rendered
    assert "<\\/script>" in rendered
    assert "<\\/Script>" in rendered

    # `check` passes on the built file.
    assert mod.main(["check", str(out_html), "--json"]) == 0
    assert json.loads(capsys.readouterr().out)["ok"] is True

    # Failed offline gate preserves existing output file untouched.
    original_bytes = out_html.read_bytes()
    bad_body = tmp_path / "bad.html"
    bad_body.write_text('<img src="https://cdn.example.com/leak.png">\n', encoding="utf-8")
    assert mod.main(["bundle", str(bad_body), "-o", str(out_html), "--daisyui-dir", str(plugins), "--json"]) == 1
    assert json.loads(capsys.readouterr().out)["ok"] is False
    assert out_html.read_bytes() == original_bytes

    # Refuses overwriting input file or symlinked output.
    assert mod.main(["bundle", str(body), "-o", str(body), "--daisyui-dir", str(plugins)]) == 1
    assert "must differ from input" in capsys.readouterr().err

    target = tmp_path / "outside.html"
    target.write_text("KEEP\n", encoding="utf-8")
    sym_out = tmp_path / "sym.html"
    sym_out.symlink_to(target)
    assert mod.main(["bundle", str(body), "-o", str(sym_out), "--daisyui-dir", str(plugins)]) == 1
    assert "symlink" in capsys.readouterr().err.lower()
    assert target.read_text(encoding="utf-8") == "KEEP\n"


def test_run_tailwindcss_fails_closed_without_mise_fallback(mod: ModuleType, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(shutil, "which", lambda name: "/bin/mise" if name == "mise" else None)
    monkeypatch.setattr(
        mod.subprocess,
        "run",
        lambda *_a, **_k: (_ for _ in ()).throw(AssertionError("unexpected subprocess call")),
    )
    with pytest.raises(RuntimeError, match=r"tailwindcss.*not found on PATH"):
        mod.run_tailwindcss(["--help"])


def test_template_page_has_valid_python_syntax() -> None:
    compile(TEMPLATE_PAGE.read_text(encoding="utf-8"), str(TEMPLATE_PAGE), "exec")


def test_audit_html_checks_duplicate_attributes(mod: ModuleType) -> None:
    findings = mod.audit_html(
        '<!doctype html><html><body><img src="https://evil.com/leak.png" src="data:image/png;base64,AA=="></body></html>'
    )
    assert any("https://evil.com/leak.png" in item for item in findings)
