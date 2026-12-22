#!/usr/bin/env python3
"""Check hand-authored SVG illustrations against the SVG guide and optionally render review screenshots."""

from __future__ import annotations

import argparse
import contextlib
import json
import math
import os
import re
import shutil
import signal
import subprocess
import sys
import tempfile
import xml.etree.ElementTree as ET
from collections import Counter
from collections.abc import Sequence
from pathlib import Path

NS = "{http://www.w3.org/2000/svg}"
SVG_NS = "http://www.w3.org/2000/svg"
MIN_FONT_PX = 12.0
MAX_SVG_BYTES = 5 * 1024 * 1024
FORBIDDEN = frozenset(
    {
        "script",
        "foreignobject",
        "iframe",
        "object",
        "embed",
        "handler",
        "animate",
        "set",
        "animatemotion",
        "animatetransform",
    }
)
_UNSAFE_CSS_RE = re.compile(
    r"\\|@import|@font-face|(?:(?:-webkit-)?image-set|src)\s*\(|url\(\s*['\"]?\s*(?!#)",
    re.IGNORECASE,
)
_UNSAFE_ATTR_URL_RE = re.compile(r"url\(\s*['\"]?\s*(?!#)", re.IGNORECASE)
_UNSAFE_PI_RE = re.compile(r"<\?(?!xml(?:\s|\?>))", re.IGNORECASE)
_UNSAFE_DTD_RE = re.compile(r"<!(?:DOCTYPE|ENTITY)\b", re.IGNORECASE)
# Check px, unitless (SVG user units == px), and pt (* 4/3); relative units (em, rem, %) are skipped.
FONT_SIZE = re.compile(r"font-size\s*:\s*([0-9.]+)(px|pt)?\s*(?=[;}\s!]|$)", re.IGNORECASE)
BRAND_FONTS = re.compile(r"""(?:["'])?Google Sans(?: Text| Code)?(?:["'])?(?:\s*,\s*|\s*(?=[;}]|$))""")
CHROMES = ("google-chrome", "google-chrome-stable", "chromium", "chromium-browser")
MAC_CHROME = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"


def _split_tag(tag: str) -> tuple[str, str]:
    if tag.startswith("{") and "}" in tag:
        ns, name = tag[1:].split("}", 1)
        return ns, name
    return "", tag


def view_box(root: ET.Element) -> tuple[float, float] | None:
    """Parse a finite positive (width, height) tuple from an SVG root viewBox attribute."""
    parts = (root.get("viewBox") or "").replace(",", " ").split()
    if len(parts) != 4:
        return None
    try:
        values = tuple(float(part) for part in parts)
    except ValueError:
        return None
    if not all(math.isfinite(value) for value in values) or values[2] <= 0 or values[3] <= 0:
        return None
    return values[2], values[3]


def _check_root_a11y(root: ET.Element, text: str, width: float) -> list[str]:
    problems: list[str] = []
    if _UNSAFE_PI_RE.search(text):
        problems.append("XML processing instruction (such as <?xml-stylesheet?>) is forbidden in SVG files")
    if _UNSAFE_DTD_RE.search(text):
        problems.append("<!DOCTYPE> or <!ENTITY> declaration is forbidden in SVG files")
    size = view_box(root)
    if size is None:
        problems.append("missing or invalid viewBox")
    elif width and size[0] != width:
        problems.append(f"viewBox width is {size[0]:g}, expected {width:g}")
    if root.get("role") != "img":
        problems.append('root <svg> needs role="img"')
    ids = Counter(element.get("id") for element in root.iter() if element.get("id"))
    problems += [f"duplicate id {identifier!r}" for identifier, count in ids.items() if count > 1]
    labeled = (root.get("aria-labelledby") or "").split()
    for name in ("title", "desc"):
        element = root.find(NS + name)
        if element is None or not "".join(element.itertext()).strip():
            problems.append(f"missing non-empty <{name}> as a direct child of <svg>")
        elif not element.get("id") or element.get("id") not in labeled:
            problems.append(f"<{name}> needs an id referenced by aria-labelledby")
    if not labeled:
        problems.append("root <svg> needs aria-labelledby pointing at its <title> and <desc>")
    problems += [f"aria-labelledby references missing id {ref!r}" for ref in labeled if ref not in ids]
    return problems


def _check_element_attrs(tag: str, element: ET.Element) -> list[str]:
    problems: list[str] = []
    for attribute, value in element.attrib.items():
        name = attribute.rsplit("}", 1)[-1]
        lower_name = name.lower()
        if lower_name.startswith("on"):
            problems.append(f"<{tag}> has event-handler attribute {name!r}; remove executable content")
        # XML entities are already decoded; also catch whitespace-obfuscated schemes.
        compact = re.sub(r"[\x00-\x20]", "", value).lower()
        schemes = ("javascript", "vbscript", *(("data", "file") if lower_name == "href" else ()))
        if bad_scheme := next((s for s in schemes if compact.startswith(f"{s}:")), ""):
            problems.append(f"<{tag}> has a {bad_scheme}: URL in {name!r}; remove executable or data URI content")
        elif lower_name == "href" and tag.lower() != "a" and value.strip() and not value.strip().startswith("#"):
            # Internal <a href> links are inert/stripped under <img>; executable/data/file schemes stay rejected above.
            problems.append(
                f"<{tag}> loads {value.strip()[:60]!r}; inline the shape instead of external or raster content"
            )
        elif lower_name != "style" and _UNSAFE_ATTR_URL_RE.search(value):
            problems.append(f"<{tag}> attribute {name!r} loads a non-fragment URL; use local #id references only")
    return problems


def _check_element_styles(tag: str, element: ET.Element) -> list[str]:
    problems: list[str] = []
    style_text = "".join(element.itertext()) if tag.lower() == "style" else ""
    inline_style = element.get("style") or ""
    for label, block in (("<style>", style_text), (f"<{tag}> style attribute", inline_style)):
        if block and _UNSAFE_CSS_RE.search(block):
            problems.append(f"{label} imports, escapes, embeds fonts, or loads non-fragment URLs; <img> drops them")
    css = f"{style_text}\n{inline_style}" if style_text and inline_style else (style_text or inline_style)
    sizes: list[tuple[str, str]] = list(FONT_SIZE.findall(css))
    if (attribute := element.get("font-size")) and (
        match := re.fullmatch(r"\s*([0-9.]+)(px|pt)?\s*", attribute, re.IGNORECASE)
    ):
        sizes.append((match.group(1), match.group(2) or ""))
    for value, unit in sizes:
        try:
            raw_num = float(value)
        except ValueError:
            problems.append(f"<{tag}> uses invalid font-size {value!r}")
            continue
        px = raw_num * (4.0 / 3.0) if unit.lower() == "pt" else raw_num
        if px < MIN_FONT_PX:
            problems.append(f"<{tag}> uses font-size {px:g}px, below {MIN_FONT_PX:g}px")
    return problems


def check(path: Path, width: float) -> list[str]:
    """Return guide violations; an empty list means the static checks pass."""
    try:
        with path.open("rb") as handle:
            raw = handle.read(MAX_SVG_BYTES + 1)
    except OSError as error:
        return [f"unreadable file: {error.strerror or error}"]
    if len(raw) > MAX_SVG_BYTES:
        return [f"file exceeds {MAX_SVG_BYTES} bytes limit"]
    try:
        text = raw.decode("utf-8")
    except UnicodeDecodeError:
        return ["not valid UTF-8"]
    try:
        root = ET.fromstring(text)  # noqa: S314 - local first-party file; no entity expansion in ElementTree
    except ET.ParseError as error:
        return [f"not well-formed XML: {error}"]
    root_ns, root_name = _split_tag(root.tag)
    if root_name != "svg":
        return [f"root element is <{root_name}>, not <svg>"]
    problems = [f'root <svg> needs xmlns="{SVG_NS}"'] if root_ns != SVG_NS else []
    problems.extend(_check_root_a11y(root, text, width))
    for element in root.iter():
        ns, tag = _split_tag(element.tag)
        if ns and ns != SVG_NS:
            problems.append(f"<{tag}> uses non-SVG namespace {ns!r}; remove foreign XML content")
        if tag.lower() in FORBIDDEN:
            problems.append(f"<{tag}> is ignored or unsafe when the SVG is embedded through <img>")
        problems.extend(_check_element_attrs(tag, element))
        problems.extend(_check_element_styles(tag, element))
    return problems


def chrome() -> str:
    """Locate an executable Chrome/Chromium binary, failing closed if CHROME override is invalid."""
    raw_env = os.environ.get("CHROME", "")
    if raw_env:
        for candidate in (raw_env, shutil.which(raw_env) or ""):
            if candidate and Path(candidate).is_file() and os.access(candidate, os.X_OK):
                return candidate
        raise RuntimeError(f"CHROME={raw_env!r} is not an executable file; fix or unset CHROME")
    candidates = [*(shutil.which(name) or "" for name in CHROMES), MAC_CHROME]
    for candidate in candidates:
        if candidate and Path(candidate).is_file() and os.access(candidate, os.X_OK):
            return candidate
    raise RuntimeError("no Chrome or Chromium found; set CHROME or use web-frontend/playwright to screenshot")


def screenshot(  # noqa: PLR0913 - public keyword-only helper preserved for callers
    source: Path,
    out: Path,
    width: float,
    height: float,
    *,
    binary: str | None = None,
    profile: Path | None = None,
) -> Path:
    """Render one local file to PNG with headless Chrome and scripts/network blocked."""
    browser = binary or chrome()
    if profile is None:
        with tempfile.TemporaryDirectory(prefix=".svg-preview-", dir=out.parent) as temporary:
            staged = Path(temporary) / out.name
            screenshot(source, staged, width, height, binary=browser, profile=Path(temporary) / "profile")
            return staged.replace(out)
    preferences = profile / "Default" / "Preferences"
    if not preferences.is_file():
        # A global Blink scriptEnabled=false also disables Chrome's headless
        # screenshot harness. Content settings block scripts in file: documents
        # while leaving the internal chrome: harness working. Sources:
        # chromium.googlesource.com/chromium/src/+/HEAD/components/content_settings/core/browser/content_settings_registry.cc
        # chromium.googlesource.com/chromium/src/+/HEAD/components/headless/command_handler/headless_command.html
        preferences.parent.mkdir(parents=True, exist_ok=True)
        preferences.write_text(
            json.dumps({"profile": {"default_content_setting_values": {"javascript": 2}}}), encoding="utf-8"
        )
    cmd = [
        browser,
        "--headless=new",
        "--password-store=basic",
        "--hide-scrollbars",
        "--disable-gpu",
        # Fail all host lookups, including loopback and IP literals.
        # Ignore system proxies, which could resolve hosts remotely.
        "--host-resolver-rules=MAP * ^NOTFOUND",
        "--no-proxy-server",
        f"--user-data-dir={profile}",
        f"--window-size={math.ceil(width)},{math.ceil(height)}",
        f"--screenshot={out.resolve()}",
        source.resolve().as_uri(),
    ]
    with subprocess.Popen(
        cmd,
        stdin=subprocess.DEVNULL,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        start_new_session=True,
    ) as process:
        try:
            _, stderr = process.communicate(timeout=60)
        except subprocess.TimeoutExpired:
            with contextlib.suppress(ProcessLookupError, PermissionError):
                os.killpg(process.pid, signal.SIGKILL)
            process.communicate()
            raise
        finally:
            if process.poll() is None:
                with contextlib.suppress(ProcessLookupError, PermissionError):
                    os.killpg(process.pid, signal.SIGKILL)
        returncode = process.returncode
    if returncode or not out.is_file() or not out.stat().st_size:
        tail = " ".join(stderr.decode("utf-8", "replace").split())[-300:]
        raise RuntimeError(f"{Path(browser).name} failed to render {source.name} (exit {returncode}): {tail}")
    return out


def render(path: Path, out: Path, *, size: tuple[float, float] | None = None) -> list[Path]:
    """Screenshot the SVG directly with scripts/network blocked, in brand and fallback fonts."""
    if size is None:
        root = ET.parse(path).getroot()  # noqa: S314 - already checked local file
        width, height = view_box(root) or (960.0, 540.0)
    else:
        width, height = size
    binary = chrome()
    # Stage beside the output so publication can rename each file atomically. No caller-owned
    # fallback SVG is overwritten, and old PNGs cannot masquerade as a successful new render.
    with tempfile.TemporaryDirectory(prefix=".svg-preview-", dir=out) as temporary:
        staging = Path(temporary)
        fallback = staging / f"{path.stem}.fallback.svg"
        fallback.write_text(BRAND_FONTS.sub("", path.read_text(encoding="utf-8")), encoding="utf-8")
        shots = [
            screenshot(
                source, staging / f"{name}.png", width, height, binary=binary, profile=staging / f"profile-{name}"
            )
            for source, name in ((path, path.stem), (fallback, f"{path.stem}.fallback"))
        ]
        return [shot.replace(out / shot.name) for shot in shots]


def _parsed_view_box_size(path: Path) -> tuple[float, float] | None:
    try:
        root = ET.parse(path).getroot()  # noqa: S314 - already checked local file
    except ET.ParseError:
        return None
    return view_box(root)


def _process_svg(path: Path, *, width: float, render_dir: Path | None) -> bool:
    if path.is_dir():
        problems = ["expected a file, got a directory"]
    elif not path.is_file():
        problems = ["file not found"]
    else:
        problems = check(path, width)
    for problem in problems:
        sys.stdout.write(f"{path}: {problem}\n")
    if problems:
        return True
    sys.stdout.write(f"{path}: ok\n")
    if not render_dir:
        return False
    render_dir.mkdir(parents=True, exist_ok=True)
    try:
        shots = render(path, render_dir, size=_parsed_view_box_size(path))
    except (RuntimeError, OSError, ET.ParseError, subprocess.TimeoutExpired) as error:
        sys.stderr.write(f"{path}: render error: {error}\n")
        return True
    sys.stdout.write("".join(f"{path}: rendered {shot}\n" for shot in shots))
    return False


def main(argv: Sequence[str] | None = None) -> int:
    """Parse CLI arguments, validate SVG files, and optionally render preview PNGs."""
    parser = argparse.ArgumentParser(
        description=__doc__,
        allow_abbrev=False,
    )
    if sys.version_info >= (3, 14):
        parser.suggest_on_error = True
    parser.add_argument("svg", nargs="+", type=Path, help="SVG files to check")
    parser.add_argument("--width", type=float, default=960, help="expected viewBox width; 0 skips the check")
    parser.add_argument("--render", type=Path, metavar="DIR", help="also write brand and fallback-font PNGs to DIR")
    args = parser.parse_args(argv)
    if not math.isfinite(args.width) or args.width < 0:
        parser.error("--width must be a finite number >= 0")
    if args.render and len(args.svg) > 1:
        stems = Counter(path.stem for path in args.svg)
        if dupes := sorted(stem for stem, count in stems.items() if count > 1):
            sys.stderr.write(f"render error: duplicate SVG stem(s) would overwrite PNG output: {', '.join(dupes)}\n")
            return 1
    failed = False
    for path in args.svg:
        failed |= _process_svg(path, width=args.width, render_dir=args.render)
    return 1 if failed else 0


if __name__ == "__main__":
    raise SystemExit(main())
