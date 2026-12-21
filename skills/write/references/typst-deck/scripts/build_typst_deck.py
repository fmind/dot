#!/usr/bin/env python3
"""Compile and export Typst 16:9 slide decks and figure cards to PDF, PNG, SVG, and PPTX."""

from __future__ import annotations

import argparse
import json
import os
import re
import shutil
import subprocess
import sys
from pathlib import Path
from typing import Any

# Keep sibling pptx_builder importable without leaving __pycache__ in the skill directory.
sys.dont_write_bytecode = True
_SCRIPTS_DIR = str(Path(__file__).resolve().parent)
if _SCRIPTS_DIR not in sys.path:
    sys.path.insert(0, _SCRIPTS_DIR)

import pptx_builder  # noqa: E402 - sibling module added to sys.path above

ALLOWED_FIGURE_FORMATS = frozenset({"svg", "png"})
_AUTO_PPTX = object()


def discover_font_paths(deck_path: Path, extra_paths: list[Path] | None = None) -> list[Path]:
    deck_dir = deck_path.resolve().parent
    candidates: list[Path] = [*(extra_paths or []), deck_dir / "assets/fonts", deck_dir / "fonts"]
    for parent in deck_dir.parents:
        candidates.append(parent / "assets/fonts")
        if (parent / ".git").exists():
            break
    home = Path.home()
    candidates.extend([home / ".local/share/fonts", home / "Library/Fonts"])
    return list(dict.fromkeys(p.resolve() for p in candidates if p.is_dir()))


def discover_package_path(extra_path: Path | None = None) -> Path | None:
    if extra_path is not None:
        resolved = extra_path.resolve()
        if not resolved.is_dir():
            raise ValueError(f"--package-path must be an existing directory: {extra_path}")
        return resolved
    if os.environ.get("TYPST_PACKAGE_PATH"):
        return None
    parents = Path(__file__).resolve().parents
    candidates = [
        Path.home() / ".agents/typst/packages",
        *([parents[5] / "dot_agents/typst/packages"] if len(parents) > 5 else []),
    ]
    return next((c.resolve() for c in candidates if (c / "local/fmind").is_dir()), None)


def typst_input_args(inputs: list[str] | None) -> list[str]:
    args: list[str] = []
    for item in inputs or []:
        key, sep, _ = item.partition("=")
        if not sep or not key:
            raise ValueError(f"--input expects KEY=VALUE, got: {item!r}")
        args.extend(["--input", item])
    return args


def _common_typst_args(
    source: Path, args: argparse.Namespace, extra_fonts: list[Path] | None = None
) -> tuple[list[Path], list[str]]:
    fonts = discover_font_paths(source, [*(args.font_path or []), *(extra_fonts or [])] or None)
    pkg = discover_package_path(getattr(args, "package_path", None))
    flags = [
        *[a for p in fonts for a in ("--font-path", str(p))],
        *(["--package-path", str(pkg)] if pkg is not None else []),
        *typst_input_args(getattr(args, "inputs", None)),
    ]
    return fonts, flags


def run_typst(args: list[str]) -> subprocess.CompletedProcess[str]:
    if typst := shutil.which("typst"):
        cmd, timeout = [typst], 120
    elif mise := shutil.which("mise"):
        cmd, timeout = [mise, "exec", "--quiet", "typst", "--", "typst"], 180
    else:
        raise RuntimeError("Neither `typst` nor `mise` is on PATH; install typst before running.")
    return subprocess.run(
        [*cmd, *args], stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=timeout, check=False
    )


def _collect_warnings(stderr: str, prefix: str = "") -> list[tuple[str, str]]:
    out: list[tuple[str, str]] = []
    for line in stderr.splitlines():
        low = line.lower()
        if "warning:" not in low:
            continue
        kind = "syn" if "no text within stars" in low else "font" if "unknown font family" in low else "other"
        out.append((kind, f"{prefix}{line}"))
    return out


def _typst_compile(
    src: Path,
    out: Path,
    *,
    root: Path,
    typst_args: list[str],
    fmt: str | None = None,
    ppi: int | None = None,
    pdf_standard: str | None = None,
    label: str,
    check_file: bool = True,
) -> str:
    cmd = [
        "compile",
        "--root",
        str(root),
        *typst_args,
        *(["--format", fmt] if fmt else []),
        *(["--ppi", str(ppi)] if fmt == "png" and ppi is not None else []),
        *(["--pdf-standard", pdf_standard] if fmt is None and pdf_standard else []),
        str(src),
        str(out),
    ]
    proc = run_typst(cmd)
    if proc.returncode != 0 or (check_file and (not out.is_file() or out.stat().st_size == 0)):
        raise RuntimeError(f"{label}: {' '.join((proc.stderr or proc.stdout).split())[-400:]}")
    return proc.stderr or ""


def _raise_on_warnings(warnings: list[tuple[str, str]], *, strict_fonts: bool) -> None:
    if any(k == "syn" for k, _ in warnings):
        raise ValueError("Typst markup warning: found empty bold stars (`**...**`). Typst uses single `*bold*`.")
    if strict_fonts and (fonts := [line for k, line in warnings if k == "font"]):
        raise RuntimeError(
            f"Typst font warning: missing required font family ({'; '.join(fonts)}). Pass --font-path or --allow-font-warnings."
        )
    if others := [line for k, line in warnings if k == "other"]:
        raise RuntimeError("Typst emitted unexpected warnings: " + "; ".join(others))


def _is_macos_system_symlink(parent: Path) -> bool:
    return sys.platform == "darwin" and parent.is_symlink() and parent.resolve() == Path(f"/private{parent}")


def _validate_output_path(raw: Path, *, boundary: Path | None, label: str, forbid_source: Path | None = None) -> Path:
    candidate = raw if raw.is_absolute() else (Path.cwd() / raw)
    if candidate.is_symlink() or (candidate.parent.is_symlink() and not _is_macos_system_symlink(candidate.parent)):
        raise ValueError(f"Refusing symlinked {label}: {raw}")
    resolved = candidate.parent.resolve() / candidate.name
    if boundary is not None and not resolved.is_relative_to(boundary.resolve()):
        raise ValueError(f"{label} escapes root directory ({boundary.resolve()}): {raw}")
    if forbid_source is not None and (resolved == forbid_source or resolved.suffix.lower() == ".typ"):
        raise ValueError(f"{label} must differ from Typst source files: {raw}")
    return resolved


def _emit(payload: dict[str, Any], *, json_output: bool, state: dict[str, bool] | None) -> None:
    if json_output:
        sys.stdout.write(json.dumps(payload, indent=2) + "\n")
    else:
        for k, v in payload.items():
            sys.stdout.write(f"{k}: {v}\n")
    if state is not None:
        state["emitted_json"] = bool(json_output)


def _query_deck_info(
    deck: Path, deck_dir: Path, typst_args: list[str]
) -> tuple[dict[int, str], str | None, dict[int, int], set[int], bool]:
    expr = "(notes: query(<fmind-speaker-note>).map(it => it.value), meta: query(<fmind-deck-meta>).map(it => it.value), words: query(<fmind-slide-words>).map(it => it.value), draft: query(<fmind-draft-mode>).map(it => it.value))"
    proc = run_typst(["eval", expr, "--root", str(deck_dir), *typst_args, "--in", str(deck), "--format", "json"])
    if proc.returncode != 0:
        raise RuntimeError(f"Typst metadata query failed: {' '.join((proc.stderr or proc.stdout).split())[-300:]}")
    payload = json.loads(proc.stdout.strip()) if proc.stdout.strip() else {}
    notes_map: dict[int, list[str]] = {}
    words_map: dict[int, int] = {}
    appendix: set[int] = set()
    title: str | None = None
    is_draft = False
    if isinstance(payload, dict):
        for e in payload.get("notes") or []:
            if (
                isinstance(e, dict)
                and isinstance(e.get("page"), int)
                and isinstance(e.get("note"), str)
                and e["note"].strip()
            ):
                notes_map.setdefault(e["page"], []).append(e["note"].strip())
        for e in payload.get("meta") or []:
            if isinstance(e, dict) and isinstance(e.get("title"), str) and e["title"].strip():
                title = e["title"].strip()
        for e in payload.get("words") or []:
            if isinstance(e, dict) and isinstance(e.get("page"), int) and isinstance(e.get("words"), int):
                words_map[e["page"]] = e["words"]
                if e.get("appendix") is True:
                    appendix.add(e["page"])
        is_draft = any(e is True for e in payload.get("draft") or [])
    return (
        {p: "\n\n".join(v) for p, v in sorted(notes_map.items())},
        title,
        dict(sorted(words_map.items())),
        appendix,
        is_draft,
    )


def _compile_figures(
    deck_dir: Path, typst_args: list[str], *, fmt: str, ppi: int
) -> tuple[list[str], list[tuple[str, str]]]:
    fig_dir = deck_dir / "figures"
    if fig_dir.is_symlink():
        raise ValueError(f"Refusing symlinked figures directory: {fig_dir}")
    sources = sorted(p for p in fig_dir.glob("*.typ") if p.is_file()) if fig_dir.is_dir() else []
    if not sources:
        raise ValueError(f"--render-figures specified, but no figures/*.typ files found under {deck_dir}")
    rendered: list[str] = []
    warnings: list[tuple[str, str]] = []
    for src in sources:
        if src.is_symlink():
            raise ValueError(f"Refusing symlinked figure source: {src}")
        out = _validate_output_path(src.with_suffix(f".{fmt}"), boundary=deck_dir, label="figure output")
        err = _typst_compile(
            src, out, root=deck_dir, typst_args=typst_args, fmt=fmt, ppi=ppi, label=f"Error compiling figure {src.name}"
        )
        warnings.extend(_collect_warnings(err, prefix=f"{src.name}: "))
        rendered.append(str(out))
    return rendered, warnings


def run_render(args: argparse.Namespace, *, state: dict[str, bool] | None = None) -> dict[str, Any]:
    src = args.source.resolve()
    if not src.is_file() or src.suffix.lower() != ".typ":
        raise ValueError(f"Typst source file must be an existing .typ file: {args.source}")
    if args.format not in ALLOWED_FIGURE_FORMATS or not 72 <= args.ppi <= 600:
        raise ValueError("Invalid --format or --ppi (72-600).")
    root_dir = (
        args.root.resolve()
        if args.root is not None
        else (
            src.parent.parent
            if src.parent.name == "figures" and any(p.is_file() for p in src.parent.parent.glob("*.typ"))
            else src.parent
        )
    )
    if not src.is_relative_to(root_dir):
        raise ValueError(f"Typst source must reside inside --root ({root_dir}): {src}")
    out = _validate_output_path(
        args.output or src.with_suffix(f".{args.format}"),
        boundary=None if args.output else root_dir,
        label="Output path",
        forbid_source=src,
    )
    extra_fonts = [root_dir / "fonts"] if root_dir != src.parent and (root_dir / "fonts").is_dir() else []
    fonts, typst_args = _common_typst_args(src, args, extra_fonts)
    out.parent.mkdir(parents=True, exist_ok=True)
    err = _typst_compile(
        src,
        out,
        root=root_dir,
        typst_args=typst_args,
        fmt=args.format,
        ppi=args.ppi,
        label=f"Error rendering {src.name}",
    )
    warnings = _collect_warnings(err)
    strict = not args.allow_font_warnings
    payload = {
        "ok": not any(k != "font" or strict for k, _ in warnings),
        "source": str(src),
        "output": str(out),
        "format": args.format,
        "ppi": args.ppi if args.format == "png" else None,
        "root": str(root_dir),
        "font_paths": [str(p) for p in fonts],
        "warnings": [line for _, line in warnings],
    }
    _emit(payload, json_output=args.json_output, state=state)
    _raise_on_warnings(warnings, strict_fonts=strict)
    return payload


def _resolve_check_outputs(args: argparse.Namespace, deck: Path, deck_dir: Path) -> tuple[Path, Path | None, Path]:
    pdf_path = _validate_output_path(
        args.output or deck.with_suffix(".pdf"),
        boundary=None if args.output else deck_dir,
        label="Output PDF path",
        forbid_source=deck,
    )
    pptx_target: Path | None = None
    if args.pptx is not None:
        raw_pptx = pdf_path.with_suffix(".pptx") if args.pptx is _AUTO_PPTX else args.pptx
        pptx_target = _validate_output_path(
            raw_pptx,
            boundary=deck_dir if (args.pptx is _AUTO_PPTX and args.output is None) else None,
            label="Output PPTX path",
            forbid_source=deck,
        )
    preview_dir = _validate_output_path(
        args.png_dir or (deck_dir / "_preview"), boundary=None if args.png_dir else deck_dir, label="preview directory"
    )
    return pdf_path, pptx_target, preview_dir


def _compile_deck(
    deck: Path,
    deck_dir: Path,
    typst_args: list[str],
    *,
    pdf_path: Path,
    preview_dir: Path,
    ppi: int,
    pdf_standard: str | None = None,
) -> tuple[list[Path], str, str]:
    pdf_path.parent.mkdir(parents=True, exist_ok=True)
    preview_dir.mkdir(parents=True, exist_ok=True)
    pat = re.compile(rf"^{re.escape(deck.stem)}-(\d+)\.png$")
    for stale in preview_dir.iterdir():
        if not stale.is_symlink() and stale.is_file() and pat.match(stale.name):
            stale.unlink()
    pdf_err = _typst_compile(
        deck,
        pdf_path,
        root=deck_dir,
        typst_args=typst_args,
        pdf_standard=pdf_standard,
        label="Typst PDF compile failed",
        check_file=False,
    )
    png_err = _typst_compile(
        deck,
        preview_dir / f"{deck.stem}-{{p}}.png",
        root=deck_dir,
        typst_args=typst_args,
        fmt="png",
        ppi=ppi,
        label="Typst PNG render failed",
        check_file=False,
    )
    pairs = [(int(m.group(1)), p) for p in preview_dir.iterdir() if p.is_file() and (m := pat.match(p.name))]
    pngs = [p for _, p in sorted(pairs)]
    if not pngs:
        raise RuntimeError(f"Typst produced zero PNG preview slides in {preview_dir}")
    return pngs, pdf_err, png_err


def run_check(args: argparse.Namespace, *, state: dict[str, bool] | None = None) -> dict[str, Any]:
    deck = args.deck.resolve()
    if not deck.is_file() or deck.suffix.lower() != ".typ":
        raise ValueError(f"Deck source must be an existing .typ file: {args.deck}")
    if (
        (args.expected_slides is not None and args.expected_slides < 1)
        or (args.max_words is not None and args.max_words < 1)
        or not 72 <= args.ppi <= 600
    ):
        raise ValueError("Invalid --expected-slides, --max-words, or --ppi.")
    deck_dir = deck.parent
    fonts, typst_args = _common_typst_args(deck, args)
    strict = not args.allow_font_warnings
    rendered_figs, fig_warnings = (
        _compile_figures(deck_dir, typst_args, fmt=args.figure_format, ppi=args.ppi)
        if args.render_figures
        else ([], [])
    )
    pdf_path, pptx_target, preview_dir = _resolve_check_outputs(args, deck, deck_dir)
    pngs, pdf_err, png_err = _compile_deck(
        deck,
        deck_dir,
        typst_args,
        pdf_path=pdf_path,
        preview_dir=preview_dir,
        ppi=args.ppi,
        pdf_standard=getattr(args, "pdf_standard", None),
    )
    notes, meta_title, slide_words, appendix, is_draft = _query_deck_info(deck, deck_dir, typst_args)
    if args.max_words is not None and not slide_words:
        raise ValueError("No <fmind-slide-words> metadata found; import @local/fmind:0.1.0 to enforce --max-words.")
    word_violations = {
        p: c for p, c in slide_words.items() if args.max_words is not None and c > args.max_words and p not in appendix
    }
    deck_warnings = list(dict.fromkeys([*_collect_warnings(pdf_err), *_collect_warnings(png_err)]))
    warnings = [*fig_warnings, *deck_warnings]
    overflow = args.expected_slides is not None and len(pngs) != args.expected_slides
    draft_blocked = is_draft and not bool(getattr(args, "allow_draft", False))
    ok = not (overflow or draft_blocked or word_violations or any(k != "font" or strict for k, _ in warnings))
    pptx_path = (
        pptx_builder.build_pptx(
            pngs,
            pptx_target,
            title=(meta_title or deck.stem),
            speaker_notes=notes,
            lang=args.lang,
            theme_name=args.theme_name,
        )
        if ok and pptx_target is not None
        else None
    )
    payload: dict[str, Any] = {
        "ok": ok,
        "deck": str(deck),
        "pdf": str(pdf_path),
        "draft": is_draft,
        "slide_count": len(pngs),
        "expected_slides": args.expected_slides,
        "png_dir": str(preview_dir),
        "png_files": [str(p) for p in pngs],
        "font_paths": [str(p) for p in fonts],
        "rendered_figures": rendered_figs,
        "warnings": [line for _, line in warnings],
        **({"pptx": str(pptx_path), "speaker_notes_slides": sorted(notes)} if pptx_path else {}),
        **({"slide_words": slide_words} if slide_words else {}),
        **({"appendix_slides": sorted(appendix)} if appendix else {}),
        **({"max_words": args.max_words, "word_violations": word_violations} if args.max_words is not None else {}),
    }
    _emit(payload, json_output=args.json_output, state=state)
    _raise_on_warnings(warnings, strict_fonts=strict)
    if draft_blocked:
        raise ValueError("Deck is still in draft mode (`draft: true`); set `draft: false` or pass `--allow-draft`.")
    if word_violations:
        raise ValueError(
            "Slide word limit exceeded: "
            + ", ".join(f"slide {p}: {c} words" for p, c in sorted(word_violations.items()))
        )
    if overflow:
        raise ValueError(
            f"Overflow/mismatch: expected {args.expected_slides} slides, compiled {len(pngs)}. Inspect {preview_dir}."
        )
    return payload


def _add_common_options(sub: argparse.ArgumentParser) -> None:
    sub.add_argument("--ppi", type=int, default=192, help="PNG resolution (72-600, default: 192).")
    sub.add_argument("--font-path", type=Path, action="append", default=None, help="Additional Typst font directory.")
    sub.add_argument("--package-path", type=Path, default=None, help="Typst local package directory.")
    sub.add_argument(
        "--input", dest="inputs", action="append", default=None, help="Pass KEY=VALUE to Typst sys.inputs."
    )
    sub.add_argument("--allow-font-warnings", action="store_true", help="Allow `unknown font family` warnings.")
    sub.add_argument("--json", dest="json_output", action="store_true", help="Emit JSON on stdout.")


def _build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    if sys.version_info >= (3, 14):
        parser.suggest_on_error = True
    subs = parser.add_subparsers(dest="command", required=True)
    cp = subs.add_parser(
        "check", help="Compile figures/PDF/PNGs (+ optional .pptx) and enforce gates.", allow_abbrev=False
    )
    cp.add_argument("deck", type=Path, help="Main Typst deck source (.typ).")
    cp.add_argument("-o", "--output", type=Path, default=None, help="Compiled PDF output path.")
    cp.add_argument(
        "--pptx", nargs="?", const=_AUTO_PPTX, default=None, type=Path, help="Also pack PNGs + notes into .pptx."
    )
    cp.add_argument("--lang", default="en-US", help="BCP-47 language tag for PPTX notes (default: en-US).")
    cp.add_argument(
        "--theme-name", default="Fmind", help="PPTX theme name (default: Fmind; pass 'neutral' for client decks)."
    )
    cp.add_argument("--expected-slides", type=int, default=None, help="Fail if rendered page count differs from N.")
    cp.add_argument("--max-words", type=int, default=None, help="Fail if any non-appendix slide exceeds N words.")
    cp.add_argument("--allow-draft", action="store_true", help="Allow <fmind-draft-mode> decks.")
    cp.add_argument("--png-dir", type=Path, default=None, help="Directory for PNG slide previews.")
    cp.add_argument("--render-figures", action="store_true", help="Compile figures/*.typ before main deck.")
    cp.add_argument(
        "--figure-format", default="svg", choices=sorted(ALLOWED_FIGURE_FORMATS), help="Figure format (default: svg)."
    )
    cp.add_argument(
        "--pdf-standard",
        default=None,
        help="Optional Typst --pdf-standard value for PDF export (for example ua-1 or a-2b,ua-1).",
    )
    _add_common_options(cp)
    rp = subs.add_parser("render", help="Compile a standalone .typ visual card or figure.", allow_abbrev=False)
    rp.add_argument("source", type=Path, help="Standalone Typst visual card (.typ).")
    rp.add_argument("-o", "--output", type=Path, default=None, help="Compiled PNG or SVG output path.")
    rp.add_argument("--format", default="png", choices=sorted(ALLOWED_FIGURE_FORMATS), help="Output image format.")
    rp.add_argument("--root", type=Path, default=None, help="Typst --root directory (default: source parent).")
    _add_common_options(rp)
    return parser


def main(argv: list[str] | None = None) -> int:
    args = _build_parser().parse_args(argv)
    state = {"emitted_json": False}
    try:
        (run_check if args.command == "check" else run_render)(args, state=state)
    except (OSError, RuntimeError, ValueError, json.JSONDecodeError, subprocess.SubprocessError) as exc:
        if getattr(args, "json_output", False):
            err_payload = json.dumps({"ok": False, "error": str(exc)}) + "\n"
            if not state["emitted_json"]:
                sys.stdout.write(err_payload)
            sys.stderr.write(err_payload)
        else:
            sys.stderr.write(f"Error: {exc}\n")
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
