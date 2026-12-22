#!/usr/bin/env python3
"""Bundle and validate self-contained offline HTML deliverables with standalone Tailwind and daisyUI 5."""

from __future__ import annotations

import argparse
import hashlib
import html
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
import urllib.request
from pathlib import Path
from typing import Any

sys.dont_write_bytecode = True
_SCRIPTS_DIR = str(Path(__file__).resolve().parent)
if _SCRIPTS_DIR not in sys.path:
    sys.path.insert(0, _SCRIPTS_DIR)

from _html_theme import (  # noqa: E402
    BASE_RULES_FMIND,
    BASE_RULES_NEUTRAL,
    COMMON_CSS_RULES,
    DEFAULT_MAX_BYTES,
    FALLBACK_FMIND_DAISY,
    FALLBACK_FMIND_TAILWIND,
    FMIND_FAVICON,
    NEUTRAL_FAVICON,
    NEUTRAL_THEME,
    audit_html,
    discover_fmind_theme_files,
)

TAILWIND_VERSION = "4.3.5"
DAISYUI_VERSION = "5.8.3"
MAX_PLUGIN_BYTES = 10 * 1024 * 1024
DAISYUI_ASSETS: dict[str, tuple[str, str]] = {
    "daisyui.mjs": (
        f"https://github.com/saadeghi/daisyui/releases/download/v{DAISYUI_VERSION}/daisyui.mjs",
        "b1e758e7a719ca213ec51b2ebcc58678dd5b79a845b2853cb8a7426b53680762",
    ),
    "daisyui-theme.mjs": (
        f"https://github.com/saadeghi/daisyui/releases/download/v{DAISYUI_VERSION}/daisyui-theme.mjs",
        "e3dc6a029c5e98dadb1eb108aa7559dfc6dbe35b0334677093ce044f93e3197c",
    ),
}

_CLOSE_SCRIPT_RE = re.compile(r"</(script)", re.IGNORECASE)
_CLOSE_STYLE_RE = re.compile(r"</(style)", re.IGNORECASE)
_DAISY_THEME_PLUGIN_RE = re.compile(r'@plugin\s+["\']daisyui/theme["\']')
_THEME_NAME_RE = re.compile(r'\bname\s*:\s*["\']([A-Za-z0-9_-]+)["\']')


class _HttpsOnlyRedirectHandler(urllib.request.HTTPRedirectHandler):
    def redirect_request(  # noqa: PLR0913 - signature fixed by urllib.request.HTTPRedirectHandler
        self, req: urllib.request.Request, fp: Any, code: int, msg: str, headers: Any, newurl: str
    ) -> urllib.request.Request | None:
        if not newurl.startswith("https://"):
            raise ValueError(f"Refusing non-HTTPS redirect target: {newurl}")
        return super().redirect_request(req, fp, code, msg, headers, newurl)


def _sha256_file(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as handle:
        for chunk in iter(lambda: handle.read(65536), b""):
            digest.update(chunk)
    return digest.hexdigest()


def _write_atomic(dest: Path, data: bytes, *, mode: int = 0o600) -> None:
    dest.parent.mkdir(parents=True, exist_ok=True)
    fd, tmp_name = tempfile.mkstemp(prefix=f".{dest.name}.", suffix=".tmp", dir=str(dest.parent))
    tmp_path = Path(tmp_name)
    try:
        with os.fdopen(fd, "wb") as handle:
            os.fchmod(handle.fileno(), mode)
            handle.write(data)
            handle.flush()
            os.fsync(handle.fileno())
        tmp_path.replace(dest)
    except BaseException:
        tmp_path.unlink(missing_ok=True)
        raise


def _download_verified(url: str, expected_sha256: str, dest: Path) -> None:
    if not url.startswith("https://"):
        raise ValueError(f"Refusing non-HTTPS plugin URL: {url}")
    req = urllib.request.Request(url, headers={"User-Agent": "fmind-write-html/1.0"})  # noqa: S310 - HTTPS enforced above
    opener = urllib.request.build_opener(_HttpsOnlyRedirectHandler())
    with opener.open(req, timeout=30) as response:
        final_url = getattr(response, "geturl", lambda: url)()
        if isinstance(final_url, str) and not final_url.startswith("https://"):
            raise ValueError(f"Refusing non-HTTPS redirect target: {final_url}")
        payload = response.read(MAX_PLUGIN_BYTES + 1)
    if len(payload) > MAX_PLUGIN_BYTES:
        raise RuntimeError(f"Downloaded asset {dest.name} exceeds {MAX_PLUGIN_BYTES} bytes limit.")
    actual = hashlib.sha256(payload).hexdigest()
    if actual != expected_sha256:
        raise RuntimeError(f"SHA-256 mismatch for {dest.name}: expected {expected_sha256}, got {actual}")
    _write_atomic(dest, payload, mode=0o600)


def ensure_daisyui_plugins(
    plugin_dir: Path | None = None,
    *,
    cache_dir: Path | None = None,
    allow_download: bool = True,
) -> Path:
    """Resolve standalone daisyUI 5 .mjs plugin files, verifying SHA-256 on cached downloads."""
    if plugin_dir is not None:
        resolved = plugin_dir.resolve()
        for name in DAISYUI_ASSETS:
            candidate = resolved / name
            if candidate.is_symlink() or not candidate.is_file() or candidate.stat().st_size == 0:
                raise ValueError(f"Missing or invalid daisyUI plugin in {resolved}: {name}")
        return resolved

    target_dir = (cache_dir or (Path.home() / ".cache" / "fmind-html" / f"daisyui-{DAISYUI_VERSION}")).resolve()
    existed = target_dir.exists()
    target_dir.mkdir(parents=True, exist_ok=True)
    if not existed or cache_dir is None:
        target_dir.chmod(0o700)

    for name, (url, expected_hash) in DAISYUI_ASSETS.items():
        dest = target_dir / name
        if dest.is_symlink():
            raise ValueError(f"Refusing symlinked daisyUI cache file: {dest}")
        if dest.is_file() and _sha256_file(dest) == expected_hash:
            continue
        if not allow_download:
            raise RuntimeError(f"Missing verified daisyUI plugin {dest} (downloads disabled).")
        _download_verified(url, expected_hash, dest)
    return target_dir


def resolve_theme(theme: str, daisy_theme_mjs: Path) -> tuple[str, str, str, str]:
    """Return (data_theme, css_block, base_font_rules, favicon_uri) for fmind, neutral, or custom CSS."""
    plugin_ref = f"@plugin {json.dumps(daisy_theme_mjs.as_posix())}"

    def _replace_plugin(_match: re.Match[str]) -> str:
        return plugin_ref

    if theme == "fmind":
        tw_path, daisy_path = discover_fmind_theme_files()
        tw_css = tw_path.read_text(encoding="utf-8") if tw_path else FALLBACK_FMIND_TAILWIND
        daisy_css = daisy_path.read_text(encoding="utf-8") if daisy_path else FALLBACK_FMIND_DAISY
        rewritten = _DAISY_THEME_PLUGIN_RE.sub(_replace_plugin, daisy_css)
        return "fmind", f"{tw_css}\n{rewritten}", BASE_RULES_FMIND, FMIND_FAVICON
    if theme == "neutral":
        rewritten = _DAISY_THEME_PLUGIN_RE.sub(_replace_plugin, NEUTRAL_THEME)
        return "neutral", rewritten, BASE_RULES_NEUTRAL, NEUTRAL_FAVICON

    custom_path = Path(theme)
    if custom_path.is_symlink() or not custom_path.is_file():
        raise ValueError(f"--theme must be 'fmind', 'neutral', or an existing non-symlink CSS file: {theme}")
    raw = custom_path.read_text(encoding="utf-8")
    rewritten = _DAISY_THEME_PLUGIN_RE.sub(_replace_plugin, raw)
    match = _THEME_NAME_RE.search(raw)
    name = str(match.group(1)) if match else "custom"
    return name, rewritten, BASE_RULES_NEUTRAL, NEUTRAL_FAVICON


def run_tailwindcss(args: list[str]) -> subprocess.CompletedProcess[str]:
    """Invoke standalone tailwindcss directly from PATH (fail closed; never bypass global mise locks)."""
    tw_bin = shutil.which("tailwindcss")
    if tw_bin is None:
        raise RuntimeError(
            f"`tailwindcss` not found on PATH; pin github:tailwindlabs/tailwindcss@{TAILWIND_VERSION} in project mise.toml."
        )
    return subprocess.run(
        [tw_bin, *args], stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=120, check=False
    )


def compile_css(
    scan_paths: list[Path],
    *,
    theme: str,
    daisyui_dir: Path,
    extra_css: str = "",
) -> tuple[str, str, str]:
    """Compile minimal Tailwind + daisyUI 5 CSS and return (data_theme, minified_css, favicon_uri)."""
    daisy_mjs = daisyui_dir / "daisyui.mjs"
    daisy_theme_mjs = daisyui_dir / "daisyui-theme.mjs"
    theme_name, theme_css, font_rules, favicon = resolve_theme(theme, daisy_theme_mjs)

    with tempfile.TemporaryDirectory(prefix="fmind-html-css-") as tmp:
        tmp_dir = Path(tmp)
        input_css = tmp_dir / "input.css"
        output_css = tmp_dir / "output.css"
        sources = "\n".join(f"@source {json.dumps(p.resolve().as_posix())};" for p in scan_paths)
        input_css.write_text(
            "\n".join(
                [
                    '@import "tailwindcss" source(none);',
                    sources,
                    f"@plugin {json.dumps(daisy_mjs.as_posix())} {{",
                    "  themes: false;",
                    "}",
                    theme_css,
                    font_rules,
                    COMMON_CSS_RULES,
                    extra_css,
                ]
            ),
            encoding="utf-8",
        )
        proc = run_tailwindcss(["-i", str(input_css), "-o", str(output_css), "--minify"])
        if proc.returncode != 0 or not output_css.is_file():
            detail = " ".join((proc.stderr or proc.stdout).split())[-400:]
            raise RuntimeError(f"Tailwind compilation failed: {detail}")
        return theme_name, output_css.read_text(encoding="utf-8"), favicon


def _validate_input_file(path: Path, label: str) -> Path:
    if path.is_symlink() or not path.is_file():
        raise ValueError(f"{label} must be an existing non-symlink file: {path}")
    return path.resolve()


def _is_macos_system_symlink(parent: Path) -> bool:
    return sys.platform == "darwin" and parent.is_symlink() and parent.resolve() == Path(f"/private{parent}")


def _validate_output_path(raw: Path, *, forbidden_inputs: set[Path]) -> Path:
    candidate = raw if raw.is_absolute() else (Path.cwd() / raw)
    if candidate.is_symlink():
        raise ValueError(f"Refusing symlinked output path: {raw}")
    for ancestor in candidate.parents:
        if ancestor.is_symlink() and not _is_macos_system_symlink(ancestor):
            raise ValueError(f"Refusing output path under symlinked directory: {raw}")
    resolved = candidate.parent.resolve() / candidate.name
    if resolved.exists() and resolved.is_dir():
        raise ValueError(f"Output path must not be an existing directory: {raw}")
    if resolved in forbidden_inputs:
        raise ValueError(f"Output path must differ from input files: {raw}")
    return resolved


def _escape_inline_script(script_text: str) -> str:
    return _CLOSE_SCRIPT_RE.sub(r"<\\/\1", script_text).replace("<!--", r"<\!--")


def _escape_inline_style(css_text: str) -> str:
    return _CLOSE_STYLE_RE.sub(r"<\\/\1", css_text)


def build_document(  # noqa: PLR0913 - public keyword-only HTML document builder preserved for callers
    body_html: str,
    *,
    title: str,
    lang: str,
    data_theme: str,
    css_text: str,
    favicon_uri: str,
    head_html: str = "",
    script_text: str = "",
) -> str:
    """Assemble one complete self-contained HTML5 document."""
    safe_title = html.escape(title, quote=True)
    safe_lang = html.escape(lang, quote=True)
    safe_theme = html.escape(data_theme, quote=True)
    safe_favicon = html.escape(favicon_uri, quote=True)
    parts = [
        "<!doctype html>",
        f'<html lang="{safe_lang}" data-theme="{safe_theme}">',
        "<head>",
        '  <meta charset="utf-8">',
        '  <meta name="viewport" content="width=device-width, initial-scale=1">',
        '  <meta name="color-scheme" content="light">',
        f"  <title>{safe_title}</title>",
        f'  <link rel="icon" href="{safe_favicon}">',
        f"  <style>{_escape_inline_style(css_text)}</style>",
    ]
    if head_html.strip():
        parts.append(head_html.strip())
    parts.extend(["</head>", "<body>", body_html.strip()])
    if script_text.strip():
        parts.append(f"<script>{_escape_inline_script(script_text)}</script>")
    parts.extend(["</body>", "</html>", ""])
    return "\n".join(parts)


def _cmd_bundle(args: argparse.Namespace) -> dict[str, Any]:
    body_path = _validate_input_file(args.body, "Body HTML file")
    head_path = _validate_input_file(args.head_file, "--head-file") if args.head_file else None
    script_path = _validate_input_file(args.script_file, "--script-file") if args.script_file else None
    extra_css_path = _validate_input_file(args.extra_css, "--extra-css") if args.extra_css else None
    custom_theme_path = (
        _validate_input_file(Path(args.theme), "--theme") if args.theme not in {"fmind", "neutral"} else None
    )
    scan_paths = [
        body_path,
        *(_validate_input_file(p, "--scan file") for p in (args.scan or [])),
        *(p for p in (head_path, script_path) if p),
    ]
    forbidden = {*scan_paths, *(p for p in (extra_css_path, custom_theme_path) if p)}
    out_path = _validate_output_path(args.output, forbidden_inputs=forbidden)

    daisyui_dir = ensure_daisyui_plugins(
        args.daisyui_dir, cache_dir=args.cache_dir, allow_download=not args.offline_plugins
    )
    extra_css = extra_css_path.read_text(encoding="utf-8") if extra_css_path else ""
    theme_name, compiled_css, favicon = compile_css(
        scan_paths, theme=args.theme, daisyui_dir=daisyui_dir, extra_css=extra_css
    )

    doc = build_document(
        body_path.read_text(encoding="utf-8"),
        title=args.title,
        lang=args.lang,
        data_theme=theme_name,
        css_text=compiled_css,
        favicon_uri=favicon,
        head_html=head_path.read_text(encoding="utf-8") if head_path else "",
        script_text=script_path.read_text(encoding="utf-8") if script_path else "",
    )
    max_bytes = None if args.max_bytes <= 0 else args.max_bytes
    findings = audit_html(doc, max_bytes=max_bytes)
    if findings:
        return {
            "ok": False,
            "output": str(out_path),
            "theme": theme_name,
            "findings": findings,
            "error": "Offline self-containment gate failed: " + "; ".join(findings),
        }

    encoded = doc.encode("utf-8")
    _write_atomic(out_path, encoded, mode=0o600)
    return {
        "ok": True,
        "output": str(out_path),
        "theme": theme_name,
        "bytes": len(encoded),
        "css_bytes": len(compiled_css.encode("utf-8")),
        "findings": [],
    }


def _cmd_check(args: argparse.Namespace) -> dict[str, Any]:
    html_path = _validate_input_file(args.source, "HTML file")
    content = html_path.read_text(encoding="utf-8")
    max_bytes = None if args.max_bytes <= 0 else args.max_bytes
    findings = audit_html(content, max_bytes=max_bytes)
    return {
        "ok": not findings,
        "source": str(html_path),
        "bytes": len(content.encode("utf-8")),
        "findings": findings,
    }


def _emit(payload: dict[str, Any], *, json_output: bool) -> None:
    if json_output:
        sys.stdout.write(json.dumps(payload, indent=2) + "\n")
    else:
        for key, value in payload.items():
            sys.stdout.write(f"{key}: {value}\n")


def _build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    if sys.version_info >= (3, 14):
        parser.suggest_on_error = True
    sub = parser.add_subparsers(dest="command", required=True)

    p_bundle = sub.add_parser(
        "bundle", help="Compile Tailwind + daisyUI 5 CSS and build one offline HTML file.", allow_abbrev=False
    )
    if sys.version_info >= (3, 14):
        p_bundle.suggest_on_error = True
    p_bundle.add_argument("body", type=Path, help="Input HTML body fragment file.")
    p_bundle.add_argument("-o", "--output", type=Path, required=True, help="Output self-contained .html path.")
    p_bundle.add_argument("--title", default="Interactive Brief", help="HTML document <title>.")
    p_bundle.add_argument("--lang", default="en", help="HTML document lang attribute.")
    p_bundle.add_argument("--theme", default="fmind", help="'fmind', 'neutral', or path to a custom theme CSS file.")
    p_bundle.add_argument(
        "--scan", type=Path, action="append", help="Extra source file(s) for Tailwind class scanning."
    )
    p_bundle.add_argument("--head-file", type=Path, help="Optional HTML snippet injected in <head> (e.g. Vega bundle).")
    p_bundle.add_argument("--script-file", type=Path, help="Optional inline JS file appended before </body>.")
    p_bundle.add_argument("--extra-css", type=Path, help="Optional extra CSS appended after theme rules.")
    p_bundle.add_argument(
        "--daisyui-dir", type=Path, help="Existing directory holding daisyui.mjs and daisyui-theme.mjs."
    )
    p_bundle.add_argument("--cache-dir", type=Path, help="Override cache directory for verified daisyUI plugins.")
    p_bundle.add_argument(
        "--offline-plugins", action="store_true", help="Fail instead of downloading missing daisyUI plugins."
    )
    p_bundle.add_argument(
        "--max-bytes", type=int, default=DEFAULT_MAX_BYTES, help="Max output size in bytes (0 disables)."
    )
    p_bundle.add_argument("--json", dest="json_output", action="store_true", help="Emit JSON output.")

    p_check = sub.add_parser(
        "check", help="Validate an existing .html file for strict offline self-containment.", allow_abbrev=False
    )
    if sys.version_info >= (3, 14):
        p_check.suggest_on_error = True
    p_check.add_argument("source", type=Path, help="Standalone .html file to check.")
    p_check.add_argument(
        "--max-bytes", type=int, default=DEFAULT_MAX_BYTES, help="Max file size in bytes (0 disables)."
    )
    p_check.add_argument("--json", dest="json_output", action="store_true", help="Emit JSON output.")
    return parser


def main(argv: list[str] | None = None) -> int:
    """Parse CLI arguments and bundle or validate a standalone offline HTML document."""
    parser = _build_parser()
    args = parser.parse_args(argv)
    try:
        payload = _cmd_bundle(args) if args.command == "bundle" else _cmd_check(args)
    except (OSError, RuntimeError, ValueError, subprocess.SubprocessError) as exc:
        err_out = json.dumps({"ok": False, "error": str(exc)}) if args.json_output else f"Error: {exc}"
        sys.stderr.write(err_out + "\n")
        return 1

    _emit(payload, json_output=args.json_output)
    if not payload.get("ok", False):
        sys.stderr.write("Error: " + "; ".join(payload.get("findings", [])) + "\n")
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
