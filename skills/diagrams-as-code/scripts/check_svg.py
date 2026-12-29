#!/usr/bin/env -S python3 -I
"""Check hand-authored SVGs for safety, a11y, and font floor with optional Chrome previews."""

import argparse
import contextlib
import html
import json
import math
import os
import re
import shutil
import stat
import subprocess
import sys
import tempfile
from collections.abc import Sequence
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any
from xml.parsers import expat

SVG_NS = "http://www.w3.org/2000/svg"
XLINK_NS = "http://www.w3.org/1999/xlink"
XML_NS = "http://www.w3.org/XML/1998/namespace"
NS_SEP = "\x01"
MIN_FONT_PX = 12.0
MAX_SVG_BYTES = 5 * 1024 * 1024
MAX_SVG_DEPTH = 256
MAX_VIEWBOX_DIM = 16384
SYSTEM_SYMLINKS = frozenset({"/var", "/etc"})
MAC_CHROME = Path("/Applications/Google Chrome.app/Contents/MacOS/Google Chrome")
CHROME_NAMES = ("google-chrome", "google-chrome-stable", "chromium", "chromium-browser")

FORBIDDEN_TAGS = frozenset(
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
CSS_PRES_ATTRS = frozenset(
    {
        "background",
        "background-image",
        "clip-path",
        "color-profile",
        "content",
        "cursor",
        "fill",
        "filter",
        "marker",
        "marker-end",
        "marker-mid",
        "marker-start",
        "mask",
        "mask-image",
        "offset-path",
        "shape-outside",
        "stroke",
    }
)
CSS_COMMENT_RE = re.compile(r"/\*.*?\*/", re.DOTALL)
CSS_URL_PREFIX_RE = re.compile(r"url\(\s*['\"]?\s*", re.IGNORECASE)
CSS_UNSAFE_WORD_RE = re.compile(r"\\|@import|@font-face|(?:(?:-webkit-)?image-set|src)\s*\(", re.IGNORECASE)
FONT_SIZE_DECL_RE = re.compile(r"font-size\s*:\s*([0-9.]+)(px|pt)?", re.IGNORECASE)
FONT_SIZE_ATTR_RE = re.compile(r"^\s*([0-9.]+)(px|pt)?\s*$", re.IGNORECASE)
BRAND_FONTS_RE = re.compile(r"(?:,\s*)?[\"']?Google Sans(?: Text| Code)?[\"']?(?:\s*,\s*|\s*)", re.IGNORECASE)
FONT_FAMILY_DECL_RE = re.compile(r"(font-family\s*:\s*)([^;}]+)", re.IGNORECASE)


class _UnsafeXMLError(ValueError):
    """Raised when forbidden DTD, entity, or processing-instruction markup appears."""


@dataclass(slots=True)
class _Node:
    """Minimal parsed XML element node."""

    ns: str
    local: str
    attrs: dict[str, str]
    children: list[_Node] = field(default_factory=list)
    parts: list[str | _Node] = field(default_factory=list)


def _split_expat_name(name: str) -> tuple[str, str]:
    if NS_SEP in name:
        return name.split(NS_SEP, 1)[0], name.split(NS_SEP, 1)[1]
    return "", name


def _push_node(stack: list[_Node], root: list[_Node], name: str, attrs: dict[str, str]) -> None:
    if len(stack) >= MAX_SVG_DEPTH:
        raise _UnsafeXMLError(f"SVG nesting exceeds max depth ({MAX_SVG_DEPTH})")
    ns, local = _split_expat_name(name)
    node = _Node(ns=ns, local=local, attrs=dict(attrs))
    if not stack:
        root.append(node)
    else:
        stack[-1].children.append(node)
        stack[-1].parts.append(node)
    stack.append(node)


def _parse_svg_tree(text: str) -> _Node:
    parser = expat.ParserCreate(namespace_separator=NS_SEP)
    stack: list[_Node] = []
    root: list[_Node] = []

    def reject_dtd(*_args: Any) -> None:
        raise _UnsafeXMLError("<!DOCTYPE> or <!ENTITY> declaration is forbidden in SVG files")

    def reject_pi(*_args: Any) -> None:
        raise _UnsafeXMLError("XML processing instruction (such as <?xml-stylesheet?>) is forbidden in SVG files")

    def on_start(name: str, attrs: dict[str, str]) -> None:
        _push_node(stack, root, name, attrs)

    def on_end(_name: str) -> None:
        if stack:
            stack.pop()

    def on_data(data: str) -> None:
        if stack:
            stack[-1].parts.append(data)

    parser.StartDoctypeDeclHandler = reject_dtd
    parser.EntityDeclHandler = reject_dtd
    parser.UnparsedEntityDeclHandler = reject_dtd
    parser.NotationDeclHandler = reject_dtd
    parser.ProcessingInstructionHandler = reject_pi
    parser.StartElementHandler = on_start
    parser.EndElementHandler = on_end
    parser.CharacterDataHandler = on_data
    parser.Parse(text, True)  # noqa: FBT003 - expat C API accepts positional isfinal only
    if not root:
        raise _UnsafeXMLError("no root element")
    return root[0]


def _iter_text(node: _Node) -> str:
    chunks: list[str] = []
    stack: list[str | _Node] = [node]
    while stack:
        item = stack.pop()
        if isinstance(item, str):
            chunks.append(item)
        else:
            stack.extend(reversed(item.parts))
    return "".join(chunks)


def _strip_brand_font_value(val: str) -> str:
    cleaned = BRAND_FONTS_RE.sub(
        lambda m: ", " if m.group(0).strip().startswith(",") and m.group(0).strip().endswith(",") else "",
        val,
    )
    return cleaned.strip(" ,\t\r\n") or "sans-serif"


def _strip_css_font_families(css: str) -> str:
    def _repl(match: re.Match[str]) -> str:
        return f"{match.group(1)}{_strip_brand_font_value(match.group(2))}"

    return FONT_FAMILY_DECL_RE.sub(_repl, css)


def _has_xlink(node: _Node) -> bool:
    stack: list[_Node] = [node]
    while stack:
        cur = stack.pop()
        if any(_split_expat_name(k)[0] == XLINK_NS for k in cur.attrs):
            return True
        stack.extend(cur.children)
    return False


def _format_attr(raw_name: str, val: str, *, strip_brand: bool) -> str:
    ns, local = _split_expat_name(raw_name)
    if ns == XLINK_NS:
        attr_name = f"xlink:{local}"
    elif ns == XML_NS and local in {"space", "lang"}:
        attr_name = f"xml:{local}"
    elif ns:
        raise ValueError(f"unsupported namespace '{ns}'")
    else:
        attr_name = local
    if strip_brand and not ns:
        if local.lower() == "font-family":
            val = _strip_brand_font_value(val)
        elif local.lower() == "style":
            val = _strip_css_font_families(val)
    return f'{attr_name}="{html.escape(val, quote=True)}"'


def _serialize_svg(root: _Node, *, strip_brand: bool) -> str:
    out: list[str] = []
    needs_xlink = _has_xlink(root)
    stack: list[tuple[_Node, bool] | str] = [(root, True)]
    while stack:
        item = stack.pop()
        if isinstance(item, str):
            out.append(item)
            continue
        node, is_root = item
        attrs: list[str] = []
        if is_root:
            attrs.append(f'xmlns="{SVG_NS}"')
            if needs_xlink:
                attrs.append(f'xmlns:xlink="{XLINK_NS}"')
        attrs.extend(_format_attr(k, v, strip_brand=strip_brand) for k, v in node.attrs.items())
        attr_str = f" {' '.join(attrs)}" if attrs else ""
        if not node.parts:
            out.append(f"<{node.local}{attr_str}/>")
            continue
        out.append(f"<{node.local}{attr_str}>")
        is_style = strip_brand and node.local.lower() == "style"
        stack.append(f"</{node.local}>")
        for part in reversed(node.parts):
            if isinstance(part, _Node):
                stack.append((part, False))
            else:
                chunk = _strip_css_font_families(part) if is_style else part
                stack.append(html.escape(chunk, quote=False))
    return "".join(out)


def _plain_attr(node: _Node, name: str) -> str | None:
    return node.attrs.get(name)


def _has_unsafe_css(block: str) -> bool:
    for candidate in (block, CSS_COMMENT_RE.sub("", block)):
        if CSS_UNSAFE_WORD_RE.search(candidate):
            return True
        if any(
            match.end() >= len(candidate) or candidate[match.end()] != "#"
            for match in CSS_URL_PREFIX_RE.finditer(candidate)
        ):
            return True
    return False


def _parse_viewbox(raw: str) -> tuple[float, float] | None:
    parts = raw.replace(",", " ").split()
    if len(parts) != 4:
        return None
    vals: list[float] = []
    for part in parts:
        try:
            num = float(part)
        except ValueError:
            return None
        if not math.isfinite(num):
            return None
        vals.append(num)
    if vals[2] <= 0 or vals[3] <= 0 or vals[2] > MAX_VIEWBOX_DIM or vals[3] > MAX_VIEWBOX_DIM:
        return None
    return vals[2], vals[3]


def _collect_ids(root: _Node) -> dict[str, int]:
    counts: dict[str, int] = {}
    stack: list[_Node] = [root]
    while stack:
        node = stack.pop()
        nid = _plain_attr(node, "id")
        if nid:
            counts[nid] = counts.get(nid, 0) + 1
        stack.extend(node.children)
    return counts


def _check_root_a11y(root: _Node, expected_width: float) -> list[str]:
    problems: list[str] = []
    vb = _parse_viewbox(_plain_attr(root, "viewBox") or "")
    if vb is None:
        problems.append("missing or invalid viewBox")
    elif expected_width > 0 and vb[0] != expected_width:
        problems.append(f"viewBox width is {vb[0]:g}, expected {expected_width:g}")
    if _plain_attr(root, "role") != "img":
        problems.append('root <svg> needs role="img"')
    id_counts = _collect_ids(root)
    problems.extend(f"duplicate id '{nid}'" for nid, cnt in id_counts.items() if cnt > 1)
    labeled = (_plain_attr(root, "aria-labelledby") or "").split()
    for tag in ("title", "desc"):
        child = next((c for c in root.children if c.ns == SVG_NS and c.local == tag), None)
        if child is None or not _iter_text(child).strip():
            problems.append(f"missing non-empty <{tag}> as a direct child of <svg>")
        elif (_plain_attr(child, "id") or "") not in labeled:
            problems.append(f"<{tag}> needs an id referenced by aria-labelledby")
    if not labeled:
        problems.append("root <svg> needs aria-labelledby pointing at its <title> and <desc>")
    problems.extend(f"aria-labelledby references missing id '{ref}'" for ref in labeled if ref not in id_counts)
    return problems


def _check_attr(tag: str, raw_name: str, val: str) -> list[str]:
    problems: list[str] = []
    ns, name = _split_expat_name(raw_name)
    if ns and ns != XLINK_NS and not (ns == XML_NS and name in {"space", "lang"}):
        attr_label = f"xml:{name}" if ns == XML_NS else f"{ns}:{name}"
        problems.append(f"<{tag}> uses unsupported attribute namespace '{attr_label}'")
    low = name.lower()
    if low.startswith("on"):
        problems.append(f"<{tag}> has event-handler attribute '{name}'; remove executable content")
    compact = "".join(ch for ch in val if ord(ch) > 0x20).lower()
    schemes = ("javascript", "vbscript", "data", "file") if low == "href" else ("javascript", "vbscript")
    bad = next((s for s in schemes if compact.startswith(f"{s}:")), "")
    if bad:
        problems.append(f"<{tag}> has a {bad}: URL in '{name}'; remove executable or data URI content")
    elif low == "href" and tag.lower() != "a" and val.strip() and not val.strip().startswith("#"):
        problems.append(f"<{tag}> loads '{val.strip()[:60]}'; inline the shape instead of external or raster content")
    elif (ns or low != "style") and any(
        m.end() >= len(val) or val[m.end()] != "#" for m in CSS_URL_PREFIX_RE.finditer(val)
    ):
        problems.append(f"<{tag}> attribute '{name}' loads a non-fragment URL; use local #id references only")
    elif low in CSS_PRES_ATTRS and _has_unsafe_css(val):
        problems.append(
            f"<{tag}> attribute '{name}' uses unsafe CSS escapes or image-set; use local #id references only"
        )
    return problems


def _check_font_sizes(tag: str, sizes: list[tuple[str, str]]) -> list[str]:
    problems: list[str] = []
    for num_s, unit in sizes:
        try:
            num = float(num_s)
        except ValueError:
            problems.append(f"<{tag}> uses invalid font-size '{num_s}'")
            continue
        px = num * (4.0 / 3.0) if unit.lower() == "pt" else num
        if px < MIN_FONT_PX:
            problems.append(f"<{tag}> uses font-size {px:g}px, below {MIN_FONT_PX:g}px")
    return problems


def _extract_attr_css(tag: str, node: _Node) -> tuple[list[str], list[tuple[str, str]], list[str]]:
    problems: list[str] = []
    css_parts: list[str] = []
    sizes: list[tuple[str, str]] = []
    for raw_name, val in node.attrs.items():
        ns, name = _split_expat_name(raw_name)
        if ns:
            continue
        if name.lower() == "style" and val:
            if _has_unsafe_css(val):
                problems.append(f"<{tag}> style attribute imports, escapes, embeds fonts, or loads non-fragment URLs")
            css_parts.append(val)
        elif name.lower() == "font-size" and (m := FONT_SIZE_ATTR_RE.match(val)):
            sizes.append((m.group(1), m.group(2) or ""))
    return css_parts, sizes, problems


def _check_styles(tag: str, node: _Node) -> list[str]:
    css_parts, sizes, problems = _extract_attr_css(tag, node)
    if tag.lower() == "style" and (style_text := _iter_text(node)):
        if _has_unsafe_css(style_text):
            problems.append("<style> imports, escapes, embeds fonts, or loads non-fragment URLs; <img> drops them")
        css_parts.append(style_text)
    css = CSS_COMMENT_RE.sub("", "\n".join(css_parts))
    for m in FONT_SIZE_DECL_RE.finditer(css):
        if m.end() < len(css) and css[m.end()] not in ";}! \t\r\n":
            continue
        sizes.append((m.group(1), m.group(2) or ""))
    return problems + _check_font_sizes(tag, sizes)


def _walk_svg(root: _Node, problems: list[str]) -> None:
    stack: list[_Node] = [root]
    while stack:
        node = stack.pop()
        if node.ns and node.ns != SVG_NS:
            problems.append(f"<{node.local}> uses non-SVG namespace '{node.ns}'; remove foreign XML content")
        if node.local.lower() in FORBIDDEN_TAGS:
            problems.append(f"<{node.local}> is ignored or unsafe when the SVG is embedded through <img>")
        for k, v in node.attrs.items():
            problems.extend(_check_attr(node.local, k, v))
        problems.extend(_check_styles(node.local, node))
        stack.extend(reversed(node.children))


def _validate_svg_text(text: str, expected_width: float) -> tuple[list[str], tuple[float, float] | None, _Node | None]:
    """Validate SVG markup text and return findings, viewBox dimensions, and parsed root."""
    problems: list[str] = []
    try:
        root = _parse_svg_tree(text)
    except (expat.ExpatError, _UnsafeXMLError) as exc:
        return [f"not well-formed XML: {exc}"], None, None
    if root.local != "svg":
        return [f"root element is <{root.local}>, not <svg>"], None, None
    if root.ns != SVG_NS:
        problems.append(f'root <svg> needs xmlns="{SVG_NS}"')
    problems.extend(_check_root_a11y(root, expected_width))
    _walk_svg(root, problems)
    return problems, _parse_viewbox(_plain_attr(root, "viewBox") or ""), root


def check_svg_text(text: str, expected_width: float) -> tuple[list[str], tuple[float, float] | None]:
    """Validate SVG markup text and return findings plus parsed viewBox dimensions."""
    problems, vb, _ = _validate_svg_text(text, expected_width)
    return problems, vb


def _is_system_symlink(parent: Path) -> bool:
    return str(parent) in SYSTEM_SYMLINKS or (
        sys.platform == "darwin" and parent.parent == Path("/") and parent.name == "tmp"
    )


def _check_svg_stat(path: Path) -> str | None:
    try:
        st = path.lstat()
    except FileNotFoundError:
        return "file not found"
    except OSError as exc:
        return f"unreadable file: {exc}"
    msg: str | None = None
    if stat.S_ISLNK(st.st_mode):
        msg = "refusing symlinked SVG file"
    elif any(not _is_system_symlink(p) and p.is_symlink() for p in _non_system_parents(path)):
        msg = "refusing symlinked SVG ancestor"
    elif stat.S_ISDIR(st.st_mode):
        msg = "expected a file, got a directory"
    elif not stat.S_ISREG(st.st_mode):
        msg = "file not found"
    elif st.st_size > MAX_SVG_BYTES:
        msg = f"file exceeds {MAX_SVG_BYTES} bytes limit"
    return msg


def _non_system_parents(path: Path) -> list[Path]:
    normalized = Path(os.path.abspath(path))  # noqa: PTH100 - resolve() would follow symlinked ancestors
    out: list[Path] = []
    for parent in normalized.parents:
        if _is_system_symlink(parent):
            break
        out.append(parent)
    return out


def _read_svg(path: Path) -> tuple[str | None, list[str]]:
    if err := _check_svg_stat(path):
        return None, [err]
    flags = os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0)
    try:
        fd = os.open(path, flags)
        with os.fdopen(fd, "rb") as fh:
            data = fh.read(MAX_SVG_BYTES + 1)
    except OSError as exc:
        return None, [f"unreadable file: {exc}"]
    if len(data) > MAX_SVG_BYTES:
        return None, [f"file exceeds {MAX_SVG_BYTES} bytes limit"]
    try:
        return data.decode("utf-8"), []
    except UnicodeDecodeError:
        return None, ["not valid UTF-8"]


def _check_render_dir(out_dir: Path) -> None:
    if any(not _is_system_symlink(p) and p.is_symlink() for p in _non_system_parents(out_dir)):
        raise ValueError(f"refusing symlinked render ancestor: {out_dir}")
    try:
        st = out_dir.lstat()
    except FileNotFoundError:
        return
    except OSError as exc:
        raise ValueError(f"cannot inspect render directory {out_dir}: {exc}") from exc
    if stat.S_ISLNK(st.st_mode):
        raise ValueError(f"refusing symlinked render directory: {out_dir}")
    if not stat.S_ISDIR(st.st_mode):
        raise ValueError(f"render path is not a directory: {out_dir}")


def _is_exec(path: Path) -> bool:
    try:
        st = path.stat()
    except OSError:
        return False
    return stat.S_ISREG(st.st_mode) and bool(st.st_mode & 0o111)


def _resolve_chrome() -> str:
    raw = os.environ.get("CHROME", "")
    if raw:
        cand = Path(raw)
        if _is_exec(cand):
            return str(cand)
        found = shutil.which(raw)
        if found and _is_exec(Path(found)):
            return found
        raise ValueError(f'CHROME="{raw}" is not an executable file; fix or unset CHROME')
    for name in CHROME_NAMES:
        found = shutil.which(name)
        if found and _is_exec(Path(found)):
            return found
    if _is_exec(MAC_CHROME):
        return str(MAC_CHROME)
    raise ValueError(
        "no Chrome or Chromium found; set CHROME, use web-frontend/chrome-devtools, or run ephemeral uvx playwright"
    )


def _screenshot(binary: str, source: Path, out: Path, size: tuple[int, int], profile: Path) -> None:
    prefs = profile / "Default" / "Preferences"
    prefs.parent.mkdir(parents=True, exist_ok=True)
    prefs.write_text('{"profile":{"default_content_setting_values":{"javascript":2}}}', encoding="utf-8")
    argv = [
        binary,
        "--headless=new",
        "--password-store=basic",
        "--hide-scrollbars",
        "--disable-gpu",
        "--host-resolver-rules=MAP * ~NOTFOUND",
        "--no-proxy-server",
        f"--user-data-dir={profile}",
        f"--window-size={size[0]},{size[1]}",
        f"--screenshot={out.resolve()}",
        source.resolve().as_uri(),
    ]
    res = subprocess.run(argv, stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=60, check=False)
    if res.returncode != 0 or not out.is_file() or out.stat().st_size == 0:
        tail = (res.stderr or res.stdout).strip().splitlines()[-1:] or ["empty screenshot output"]
        raise RuntimeError(f"failed to render {source.name}: {tail[0]}")


def _render_svg(
    path: Path, out_dir: Path, payload: tuple[str, tuple[float, float] | None, _Node], binary: str
) -> list[str]:
    text, vb, root = payload
    _check_render_dir(out_dir)
    out_dir.mkdir(parents=True, exist_ok=True)
    w, h = vb if vb is not None else (960.0, 540.0)
    size = (max(1, min(math.ceil(w), MAX_VIEWBOX_DIM)), max(1, min(math.ceil(h), MAX_VIEWBOX_DIM)))
    stem = path.stem
    fallback_text = _serialize_svg(root, strip_brand=True)
    fb_problems, _ = check_svg_text(fallback_text, 0.0)
    if fb_problems:
        raise RuntimeError(f"fallback SVG failed safety validation: {fb_problems[0]}")
    rendered: list[str] = []
    with tempfile.TemporaryDirectory(prefix=".svg-preview-", dir=out_dir) as tmp:
        tmp_dir = Path(tmp)
        for suffix, content in (("", text), (".fallback", fallback_text)):
            src = tmp_dir / f"{stem}{suffix or '.brand'}.svg"
            src.write_text(content, encoding="utf-8")
            staged = tmp_dir / f"{stem}{suffix}.png"
            _screenshot(binary, src, staged, size, tmp_dir / f"profile-{stem}{suffix}")
            dest = out_dir / f"{stem}{suffix}.png"
            if dest.is_symlink():
                raise ValueError(f"refusing symlinked output: {dest}")
            staged.replace(dest)
            rendered.append(str(dest))
    return rendered


def _parse_width(value: str) -> float:
    try:
        num = float(value)
    except ValueError as exc:
        raise argparse.ArgumentTypeError("--width must be a finite number >= 0") from exc
    if not math.isfinite(num) or num < 0:
        raise argparse.ArgumentTypeError("--width must be a finite number >= 0")
    return num


def _check_duplicate_stems(files: list[str]) -> str | None:
    counts: dict[str, int] = {}
    for item in files:
        stem = Path(item).stem
        counts[stem] = counts.get(stem, 0) + 1
    dupes = sorted(k for k, v in counts.items() if v > 1)
    if dupes:
        return f"render error: duplicate SVG stem(s) would overwrite PNG output: {', '.join(dupes)}"
    return None


def _run_render_step(
    path: Path,
    render_dir: Path,
    payload: tuple[str, tuple[float, float] | None, _Node],
    chrome_cache: list[str],
    *,
    as_json: bool,
) -> tuple[bool, list[str], list[str]]:
    try:
        if not chrome_cache:
            chrome_cache.append(_resolve_chrome())
        shots = _render_svg(path, render_dir, payload, chrome_cache[0])
        if not as_json:
            for shot in shots:
                sys.stdout.write(f"{path}: rendered {shot}\n")
        return True, [], shots
    except (OSError, RuntimeError, ValueError, subprocess.TimeoutExpired) as exc:
        if not as_json:
            sys.stderr.write(f"{path}: render error: {exc}\n")
        return False, [f"render error: {exc}"], []


def _check_one_file(
    item: str, width: float, render_dir: Path | None, chrome_cache: list[str], *, as_json: bool
) -> dict[str, Any]:
    path = Path(item)
    text, problems = _read_svg(path)
    vb: tuple[float, float] | None = None
    root: _Node | None = None
    if text is not None:
        problems, vb, root = _validate_svg_text(text, width)
    rec: dict[str, Any] = {"path": item, "passed": not problems, "findings": problems}
    if problems:
        if not as_json:
            for prob in problems:
                sys.stdout.write(f"{item}: {prob}\n")
        return rec
    if not as_json:
        sys.stdout.write(f"{item}: ok\n")
    if render_dir is None or text is None or root is None:
        return rec
    ok, findings, shots = _run_render_step(path, render_dir, (text, vb, root), chrome_cache, as_json=as_json)
    rec["passed"] = ok
    if findings:
        rec["findings"] = findings
    if shots:
        rec["rendered"] = shots
    return rec


def main(argv: Sequence[str] | None = None) -> int:
    """Validate SVG files and optionally render isolated Chrome previews."""
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("files", nargs="+", help="SVG file(s) to check")
    parser.add_argument("--width", type=_parse_width, default=960.0, help="Expected viewBox width; 0 skips")
    parser.add_argument("--render", type=Path, help="Write brand and fallback-font PNGs to DIR")
    parser.add_argument("--json", action="store_true", help="Emit structured JSON")
    try:
        args = parser.parse_args(argv)
        if args.render is not None and (dup := _check_duplicate_stems(args.files)):
            if args.json:
                sys.stdout.write(json.dumps({"passed": False, "error": dup, "files": []}) + "\n")
                sys.stdout.flush()
            else:
                sys.stderr.write(f"{dup}\n")
            return 1
        chrome_cache: list[str] = []
        reports = [
            _check_one_file(item, args.width, args.render, chrome_cache, as_json=args.json) for item in args.files
        ]
        failed = any(not rec["passed"] for rec in reports)
        if args.json:
            sys.stdout.write(json.dumps({"passed": not failed, "files": reports}) + "\n")
        sys.stdout.flush()
        return 1 if failed else 0
    except BrokenPipeError:
        if sys.stdout is not None and sys.stdout is sys.__stdout__:
            with contextlib.suppress(OSError, ValueError), Path(os.devnull).open("wb") as devnull:
                os.dup2(devnull.fileno(), sys.stdout.fileno())
        return 0
    except KeyboardInterrupt:
        return 130


if __name__ == "__main__":
    raise SystemExit(main())
