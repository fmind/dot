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


def discover_font_paths(deck_path: Path, extra_paths: list[Path] | None = None) -> list[Path]:
    """Discover existing font directories near the deck, repo root, or standard user font dirs."""
    candidates: list[Path] = list(extra_paths) if extra_paths else []
    deck_dir = deck_path.resolve().parent
    candidates.extend([deck_dir / "assets" / "fonts", deck_dir / "fonts"])
    for parent in deck_dir.parents:
        candidates.append(parent / "assets" / "fonts")
        if (parent / ".git").exists():
            break

    home = Path.home()
    candidates.extend([home / ".local" / "share" / "fonts", home / "Library" / "Fonts"])

    seen: set[Path] = set()
    resolved: list[Path] = []
    for candidate in candidates:
        path = candidate.resolve()
        if path not in seen and path.is_dir():
            seen.add(path)
            resolved.append(path)
    return resolved


def typst_font_args(font_paths: list[Path]) -> list[str]:
    return [arg for path in font_paths for arg in ("--font-path", str(path))]


def discover_package_path(extra_path: Path | None = None) -> Path | None:
    """Resolve an explicit --package-path or auto-discover the installed @local/fmind package root."""
    if extra_path is not None:
        resolved = extra_path.resolve()
        if not resolved.is_dir():
            raise ValueError(f"--package-path must be an existing directory: {extra_path}")
        return resolved
    if os.environ.get("TYPST_PACKAGE_PATH"):
        return None
    candidates = [Path.home() / ".agents" / "typst" / "packages"]
    script_parents = Path(__file__).resolve().parents
    if len(script_parents) > 5:
        candidates.append(script_parents[5] / "dot_agents" / "typst" / "packages")
    for candidate in candidates:
        if (candidate / "local" / "fmind").is_dir():
            return candidate.resolve()
    return None


def typst_package_args(package_path: Path | None) -> list[str]:
    return ["--package-path", str(package_path)] if package_path is not None else []


def typst_input_args(inputs: list[str] | None) -> list[str]:
    if not inputs:
        return []
    args: list[str] = []
    for item in inputs:
        key, sep, _value = item.partition("=")
        if not sep or not key:
            raise ValueError(f"--input expects KEY=VALUE, got: {item!r}")
        args.extend(["--input", item])
    return args


def query_deck_info(
    deck_path: Path,
    deck_dir: Path,
    typst_args: list[str],
) -> tuple[dict[int, str], str | None, dict[int, int], set[int], bool]:
    """Extract speaker notes, deck title, per-slide visible word counts, appendix flags, and draft mode."""
    expr = (
        "(notes: query(<fmind-speaker-note>).map(it => it.value), "
        "meta: query(<fmind-deck-meta>).map(it => it.value), "
        "words: query(<fmind-slide-words>).map(it => it.value), "
        "draft: query(<fmind-draft-mode>).map(it => it.value))"
    )
    proc = run_typst(["eval", expr, "--root", str(deck_dir), *typst_args, "--in", str(deck_path), "--format", "json"])
    if proc.returncode != 0:
        detail = " ".join((proc.stderr or proc.stdout).split())[-300:]
        raise RuntimeError(f"Typst metadata query failed: {detail}")
    raw = proc.stdout.strip()
    payload = json.loads(raw) if raw else {}
    notes_by_page: dict[int, list[str]] = {}
    deck_title: str | None = None
    words_by_page: dict[int, int] = {}
    appendix_pages: set[int] = set()
    is_draft = False
    if isinstance(payload, dict):
        for entry in payload.get("notes") or []:
            if isinstance(entry, dict) and isinstance(entry.get("page"), int) and isinstance(entry.get("note"), str):
                text = entry["note"].strip()
                if text:
                    notes_by_page.setdefault(entry["page"], []).append(text)
        for entry in payload.get("meta") or []:
            if isinstance(entry, dict) and isinstance(entry.get("title"), str):
                candidate = entry["title"].strip()
                if candidate:
                    deck_title = candidate
        for entry in payload.get("words") or []:
            if isinstance(entry, dict) and isinstance(entry.get("page"), int) and isinstance(entry.get("words"), int):
                words_by_page[entry["page"]] = entry["words"]
                if entry.get("appendix") is True:
                    appendix_pages.add(entry["page"])
        is_draft = any(entry is True for entry in payload.get("draft") or [])
    notes = {page: "\n\n".join(parts) for page, parts in sorted(notes_by_page.items())}
    return notes, deck_title, dict(sorted(words_by_page.items())), appendix_pages, is_draft


def collect_typst_warnings(stderr: str) -> tuple[list[str], list[str], list[str], list[str]]:
    """Split Typst warning lines into `(all_warnings, syntax_warnings, font_warnings, other_warnings)`."""
    warnings = [line for line in stderr.splitlines() if "warning:" in line.lower()]
    syntax_warnings: list[str] = []
    font_warnings: list[str] = []
    other_warnings: list[str] = []
    for warning in warnings:
        lowered = warning.lower()
        if "no text within stars" in lowered:
            syntax_warnings.append(warning)
        elif "unknown font family" in lowered:
            font_warnings.append(warning)
        else:
            other_warnings.append(warning)
    return warnings, syntax_warnings, font_warnings, other_warnings


def raise_on_typst_warnings(
    syntax_warnings: list[str],
    font_warnings: list[str],
    other_warnings: list[str],
    *,
    strict_fonts: bool,
) -> None:
    if syntax_warnings:
        raise ValueError("Typst markup warning: found empty bold stars (`**...**`). Typst uses single `*bold*`.")
    if font_warnings and strict_fonts:
        msg = (
            "Typst font warning: missing required font family ("
            + "; ".join(font_warnings)
            + "). Pass --font-path or install the theme fonts (or use --allow-font-warnings explicitly)."
        )
        raise RuntimeError(msg)
    if other_warnings:
        raise RuntimeError("Typst emitted unexpected warnings: " + "; ".join(other_warnings))


def _validate_output_path(raw: Path, *, boundary: Path | None, label: str) -> Path:
    """Reject symlinked outputs or symlink traversal inside ``boundary`` before writing."""
    candidate = raw if raw.is_absolute() else (Path.cwd() / raw)
    if candidate.is_symlink():
        raise ValueError(f"Refusing symlinked {label}: {raw}")
    if boundary is not None:
        resolved_boundary = boundary.resolve()
        if candidate.is_relative_to(boundary):
            cur = boundary
            for part in candidate.relative_to(boundary).parts:
                cur = cur / part
                if cur.is_symlink():
                    raise ValueError(f"Refusing symlinked {label}: {cur}")
        resolved = candidate.parent.resolve() / candidate.name
        if not resolved.is_relative_to(resolved_boundary):
            raise ValueError(f"{label} escapes root directory ({resolved_boundary}): {raw}")
        return resolved
    if candidate.parent.is_symlink():
        raise ValueError(f"Refusing symlinked {label} directory: {candidate.parent}")
    return candidate.parent.resolve() / candidate.name


def compile_deck_figures(
    deck_dir: Path,
    typst_args: list[str],
    *,
    figure_format: str,
    ppi: int,
) -> tuple[list[str], list[str], list[str], list[str], list[str]]:
    figures_dir = deck_dir / "figures"
    if figures_dir.is_symlink():
        raise ValueError(f"Refusing symlinked figures directory: {figures_dir}")
    fig_sources = sorted(p for p in figures_dir.glob("*.typ") if p.is_file()) if figures_dir.is_dir() else []
    if not fig_sources:
        raise ValueError(f"--render-figures specified, but no figures/*.typ files found under {deck_dir}")
    all_w: list[str] = []
    syn_w: list[str] = []
    font_w: list[str] = []
    other_w: list[str] = []
    rendered: list[str] = []
    for fig_src in fig_sources:
        if fig_src.is_symlink():
            raise ValueError(f"Refusing symlinked figure source: {fig_src}")
        fig_out = _validate_output_path(
            fig_src.with_suffix(f".{figure_format}"), boundary=deck_dir, label="figure output"
        )
        cmd = ["compile", "--root", str(deck_dir), *typst_args, "--format", figure_format]
        if figure_format == "png":
            cmd.extend(["--ppi", str(ppi)])
        proc = run_typst([*cmd, str(fig_src), str(fig_out)])
        if proc.returncode != 0 or not fig_out.is_file() or fig_out.stat().st_size == 0:
            detail = " ".join((proc.stderr or proc.stdout).split())[-400:]
            raise RuntimeError(f"Error compiling figure {fig_src.name}: {detail or 'output missing or empty'}")
        fw, f_syn, f_font, f_other = collect_typst_warnings(proc.stderr or "")
        all_w.extend(f"{fig_src.name}: {w}" for w in fw)
        syn_w.extend(f"{fig_src.name}: {w}" for w in f_syn)
        font_w.extend(f"{fig_src.name}: {w}" for w in f_font)
        other_w.extend(f"{fig_src.name}: {w}" for w in f_other)
        rendered.append(str(fig_out))
    return rendered, all_w, syn_w, font_w, other_w


def emit_payload(payload: dict[str, Any], *, json_output: bool) -> None:
    if json_output:
        sys.stdout.write(json.dumps(payload, indent=2) + "\n")
        return
    for key, value in payload.items():
        sys.stdout.write(f"{key}: {value}\n")


_AUTO_PPTX = object()


def _typst_command() -> tuple[list[str], int]:
    """Return the Typst CLI command and timeout: `typst` on PATH, else `mise exec typst`."""
    if typst := shutil.which("typst"):
        return [typst], 120
    if mise := shutil.which("mise"):
        return [mise, "exec", "--quiet", "typst", "--", "typst"], 180
    msg = "Neither `typst` nor `mise` is on PATH; install typst (e.g. `mise install typst`) before running check."
    raise RuntimeError(msg)


def run_typst(args: list[str]) -> subprocess.CompletedProcess[str]:
    command, timeout = _typst_command()
    return subprocess.run(  # noqa: S603 - fixed CLI command and validated local paths
        [*command, *args],
        stdin=subprocess.DEVNULL,
        capture_output=True,
        text=True,
        timeout=timeout,
        check=False,
    )


def run_render(args: argparse.Namespace, *, state: dict[str, bool] | None = None) -> dict[str, Any]:
    """Compile a standalone .typ visual card to PNG/SVG and fail closed on warnings."""
    source_arg: Path = args.source
    source_path = source_arg.resolve()
    if not source_path.is_file() or source_path.suffix.lower() != ".typ":
        raise ValueError(f"Typst source file must be an existing .typ file: {source_arg}")
    if args.format not in ALLOWED_FIGURE_FORMATS:
        raise ValueError(f"--format must be one of {sorted(ALLOWED_FIGURE_FORMATS)}")
    if not 72 <= args.ppi <= 600:
        raise ValueError("--ppi must be between 72 and 600")

    if args.root is not None:
        root_dir = args.root.resolve()
    elif source_path.parent.name == "figures" and any(p.is_file() for p in source_path.parent.parent.glob("*.typ")):
        root_dir = source_path.parent.parent
    else:
        root_dir = source_path.parent
    if not source_path.is_relative_to(root_dir):
        raise ValueError(f"Typst source must reside inside --root ({root_dir}): {source_path}")
    out_path = _validate_output_path(
        args.output or source_path.with_suffix(f".{args.format}"),
        boundary=None if args.output is not None else root_dir,
        label="render output",
    )
    if out_path == source_path or out_path.suffix.lower() == ".typ":
        raise ValueError(f"Output path must differ from Typst source files: {args.output or out_path}")

    extra_fonts = list(args.font_path) if args.font_path else []
    if root_dir != source_path.parent and (root_dir / "fonts").is_dir():
        extra_fonts.append(root_dir / "fonts")
    fonts = discover_font_paths(source_path, extra_fonts or None)
    package_path = discover_package_path(getattr(args, "package_path", None))
    typst_args = [
        *typst_font_args(fonts),
        *typst_package_args(package_path),
        *typst_input_args(getattr(args, "inputs", None)),
    ]
    out_path.parent.mkdir(parents=True, exist_ok=True)
    cmd = ["compile", "--root", str(root_dir), *typst_args, "--format", args.format]
    if args.format == "png":
        cmd.extend(["--ppi", str(args.ppi)])
    cmd.extend([str(source_path), str(out_path)])
    proc = run_typst(cmd)
    if proc.returncode != 0 or not out_path.is_file() or out_path.stat().st_size == 0:
        detail = " ".join((proc.stderr or proc.stdout).split())[-400:]
        raise RuntimeError(f"Error rendering {source_path.name}: {detail}")

    warnings, syntax_warnings, font_warnings, other_warnings = collect_typst_warnings(proc.stderr or "")
    strict_fonts = not args.allow_font_warnings
    payload: dict[str, Any] = {
        "ok": not syntax_warnings and not other_warnings and (not font_warnings or not strict_fonts),
        "source": str(source_path),
        "output": str(out_path),
        "format": args.format,
        "ppi": args.ppi if args.format == "png" else None,
        "root": str(root_dir),
        "font_paths": [str(p) for p in fonts],
        "warnings": warnings,
    }
    emit_payload(payload, json_output=args.json_output)
    if state is not None:
        state["emitted_json"] = bool(args.json_output)
    raise_on_typst_warnings(syntax_warnings, font_warnings, other_warnings, strict_fonts=strict_fonts)
    return payload


def _validate_check_args(args: argparse.Namespace) -> Path:
    deck_arg: Path = args.deck
    deck_path = deck_arg.resolve()
    if not deck_path.is_file() or deck_path.suffix.lower() != ".typ":
        raise ValueError(f"Deck source must be an existing .typ file: {deck_arg}")
    if args.figure_format not in ALLOWED_FIGURE_FORMATS:
        raise ValueError(f"--figure-format must be one of {sorted(ALLOWED_FIGURE_FORMATS)}")
    if args.expected_slides is not None and args.expected_slides < 1:
        raise ValueError("--expected-slides must be >= 1")
    if args.max_words is not None and args.max_words < 1:
        raise ValueError("--max-words must be >= 1")
    if not 72 <= args.ppi <= 600:
        raise ValueError("--ppi must be between 72 and 600")
    return deck_path


def _compile_pdf_and_pngs(
    deck_path: Path, deck_dir: Path, typst_args: list[str], pdf_path: Path, preview_dir: Path, *, ppi: int
) -> tuple[list[Path], str, str]:
    pdf_path.parent.mkdir(parents=True, exist_ok=True)
    preview_dir.mkdir(parents=True, exist_ok=True)
    stem = deck_path.stem
    slide_png_re = re.compile(rf"^{re.escape(stem)}-(\d+)\.png$")
    for stale_png in preview_dir.iterdir():
        if not stale_png.is_symlink() and stale_png.is_file() and slide_png_re.match(stale_png.name):
            stale_png.unlink()
    pdf_proc = run_typst(["compile", "--root", str(deck_dir), *typst_args, str(deck_path), str(pdf_path)])
    if pdf_proc.returncode != 0:
        raise RuntimeError(f"Typst PDF compile failed: {' '.join((pdf_proc.stderr or pdf_proc.stdout).split())[-400:]}")
    png_pattern = preview_dir / f"{stem}-{{p}}.png"
    png_proc = run_typst(
        [
            "compile",
            "--root",
            str(deck_dir),
            *typst_args,
            "--format",
            "png",
            "--ppi",
            str(ppi),
            str(deck_path),
            str(png_pattern),
        ]
    )
    if png_proc.returncode != 0:
        raise RuntimeError(f"Typst PNG render failed: {' '.join((png_proc.stderr or png_proc.stdout).split())[-400:]}")
    png_pairs = [
        (int(m.group(1)), p) for p in preview_dir.iterdir() if p.is_file() and (m := slide_png_re.match(p.name))
    ]
    png_files = [path for _, path in sorted(png_pairs, key=lambda pair: pair[0])]
    if not png_files:
        raise RuntimeError(f"Typst produced zero PNG preview slides in {preview_dir}")
    return png_files, pdf_proc.stderr or "", png_proc.stderr or ""


def _resolve_outputs(args: argparse.Namespace, deck_path: Path, deck_dir: Path) -> tuple[Path, Path | None, Path]:
    pdf_path = _validate_output_path(
        args.output or deck_path.with_suffix(".pdf"),
        boundary=None if args.output is not None else deck_dir,
        label="output PDF",
    )
    if pdf_path == deck_path or pdf_path.suffix.lower() == ".typ":
        raise ValueError(f"Output PDF path must differ from Typst source files: {args.output or pdf_path}")
    pptx_target: Path | None = None
    if args.pptx is not None:
        raw_pptx = pdf_path.with_suffix(".pptx") if args.pptx is _AUTO_PPTX else args.pptx
        pptx_target = _validate_output_path(
            raw_pptx,
            boundary=deck_dir if (args.pptx is _AUTO_PPTX and args.output is None) else None,
            label="output PPTX",
        )
        if pptx_target == deck_path or pptx_target.suffix.lower() == ".typ":
            raise ValueError(f"Output PPTX path must differ from Typst source files: {pptx_target}")
    preview_dir = _validate_output_path(
        args.png_dir or (deck_dir / "_preview"),
        boundary=None if args.png_dir is not None else deck_dir,
        label="preview directory",
    )
    return pdf_path, pptx_target, preview_dir


def _check_word_violations(
    slide_words: dict[int, int], appendix_slides: set[int], max_words: int | None
) -> dict[int, int]:
    if max_words is None:
        return {}
    if not slide_words:
        raise ValueError("No <fmind-slide-words> metadata found; import @local/fmind:0.1.0 to enforce --max-words.")
    return {p: c for p, c in slide_words.items() if c > max_words and p not in appendix_slides}


def _collect_merged_warnings(
    rendered: tuple[list[str], list[str], list[str], list[str]], pdf_err: str, png_err: str
) -> tuple[list[str], list[str], list[str], list[str]]:
    dw, d_syn, d_font, d_other = collect_typst_warnings(pdf_err)
    pw, p_syn, p_font, p_other = collect_typst_warnings(png_err)
    return (
        [*rendered[0], *dict.fromkeys([*dw, *pw])],
        [*rendered[1], *dict.fromkeys([*d_syn, *p_syn])],
        [*rendered[2], *dict.fromkeys([*d_font, *p_font])],
        [*rendered[3], *dict.fromkeys([*d_other, *p_other])],
    )


def run_check(args: argparse.Namespace, *, state: dict[str, bool] | None = None) -> dict[str, Any]:
    """Compile figures/PDF/PNGs (+ optional .pptx) and enforce slide-count, word-cap, and warning gates."""
    deck_path = _validate_check_args(args)
    deck_dir = deck_path.parent
    fonts = discover_font_paths(deck_path, args.font_path)
    package_path = discover_package_path(getattr(args, "package_path", None))
    typst_args = [
        *typst_font_args(fonts),
        *typst_package_args(package_path),
        *typst_input_args(getattr(args, "inputs", None)),
    ]
    strict_fonts = not args.allow_font_warnings
    rendered_figures, fig_all, fig_syn, fig_font, fig_other = (
        compile_deck_figures(deck_dir, typst_args, figure_format=args.figure_format, ppi=args.ppi)
        if args.render_figures
        else ([], [], [], [], [])
    )
    pdf_path, pptx_target, preview_dir = _resolve_outputs(args, deck_path, deck_dir)
    png_files, pdf_err, png_err = _compile_pdf_and_pngs(
        deck_path, deck_dir, typst_args, pdf_path, preview_dir, ppi=args.ppi
    )
    slide_count = len(png_files)
    notes, meta_title, slide_words, appendix_slides, is_draft = query_deck_info(deck_path, deck_dir, typst_args)
    word_violations = _check_word_violations(slide_words, appendix_slides, args.max_words)
    all_warnings, syntax_warnings, font_warnings, other_warnings = _collect_merged_warnings(
        (fig_all, fig_syn, fig_font, fig_other), pdf_err, png_err
    )
    overflow = args.expected_slides is not None and slide_count != args.expected_slides
    draft_blocked = is_draft and not bool(getattr(args, "allow_draft", False))
    ok = not (
        overflow
        or draft_blocked
        or word_violations
        or syntax_warnings
        or other_warnings
        or (font_warnings and strict_fonts)
    )
    pptx_path = (
        pptx_builder.build_pptx(
            png_files,
            pptx_target,
            title=(meta_title or deck_path.stem),
            speaker_notes=notes,
            lang=getattr(args, "lang", "en-US"),
            theme_name=getattr(args, "theme_name", "Fmind"),
        )
        if ok and pptx_target is not None
        else None
    )
    payload: dict[str, Any] = {
        "ok": ok,
        "deck": str(deck_path),
        "pdf": str(pdf_path),
        "draft": is_draft,
        "slide_count": slide_count,
        "expected_slides": args.expected_slides,
        "png_dir": str(preview_dir),
        "png_files": [str(p) for p in png_files],
        "font_paths": [str(p) for p in fonts],
        "rendered_figures": rendered_figures,
        "warnings": all_warnings,
    }
    if pptx_path is not None:
        payload["pptx"], payload["speaker_notes_slides"] = str(pptx_path), sorted(notes)
    if slide_words:
        payload["slide_words"] = slide_words
    if appendix_slides:
        payload["appendix_slides"] = sorted(appendix_slides)
    if args.max_words is not None:
        payload["max_words"], payload["word_violations"] = args.max_words, word_violations
    emit_payload(payload, json_output=args.json_output)
    if state is not None:
        state["emitted_json"] = bool(args.json_output)
    raise_on_typst_warnings(syntax_warnings, font_warnings, other_warnings, strict_fonts=strict_fonts)
    if draft_blocked:
        raise ValueError(
            "Deck is still in draft mode (`draft: true` / `--input draft=true`); "
            "set `draft: false` for final builds or pass `--allow-draft`."
        )
    if word_violations:
        details = ", ".join(f"slide {p}: {c} words" for p, c in sorted(word_violations.items()))
        raise ValueError(f"Slide word limit exceeded (max {args.max_words}): {details}")
    if overflow:
        raise ValueError(
            f"Overflow/mismatch: expected {args.expected_slides} slides, compiled {slide_count}. "
            f"Inspect {preview_dir} for clipped or spilled content."
        )
    return payload


def _add_typst_render_options(subparser: argparse.ArgumentParser, *, ppi_help: str) -> None:
    subparser.add_argument("--ppi", type=int, default=192, help=ppi_help)
    subparser.add_argument(
        "--font-path", type=Path, action="append", default=None, help="Additional Typst font directory."
    )
    subparser.add_argument(
        "--package-path",
        type=Path,
        default=None,
        help="Typst local package directory (defaults to TYPST_PACKAGE_PATH or ~/.agents/typst/packages).",
    )
    subparser.add_argument(
        "--input",
        dest="inputs",
        action="append",
        default=None,
        help="Pass a KEY=VALUE pair to Typst sys.inputs (for example, draft=true).",
    )
    subparser.add_argument(
        "--allow-font-warnings",
        action="store_true",
        help="Allow Typst `unknown font family` warnings instead of failing closed.",
    )
    subparser.add_argument("--json", dest="json_output", action="store_true", help="Emit JSON on stdout.")


def _build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    if hasattr(parser, "suggest_on_error"):
        parser.suggest_on_error = True
    subparsers = parser.add_subparsers(dest="command", required=True)

    check_p = subparsers.add_parser(
        "check",
        help="Compile figures/PDF/PNGs (+ optional .pptx) and enforce slide-count, word-cap, and warning gates.",
        allow_abbrev=False,
    )
    check_p.add_argument("deck", type=Path, help="Main Typst deck source (.typ).")
    check_p.add_argument("-o", "--output", type=Path, default=None, help="Compiled PDF output path.")
    check_p.add_argument(
        "--pptx",
        nargs="?",
        const=_AUTO_PPTX,
        default=None,
        type=Path,
        help="Also pack 16:9 PNGs + speaker notes into a .pptx file (default: <pdf_stem>.pptx).",
    )
    check_p.add_argument(
        "--lang",
        default="en-US",
        help="BCP-47 language tag for PPTX speaker notes XML (default: en-US; for example, fr-FR).",
    )
    check_p.add_argument(
        "--theme-name",
        default="Fmind",
        help="PPTX theme name (default: Fmind; pass 'neutral' for unbranded customer decks).",
    )
    check_p.add_argument(
        "--expected-slides", type=int, default=None, help="Fail if rendered page count differs from N."
    )
    check_p.add_argument(
        "--max-words",
        type=int,
        default=None,
        help="Fail if any slide exceeds N visible words reported in <fmind-slide-words>.",
    )
    check_p.add_argument(
        "--allow-draft",
        action="store_true",
        help="Allow <fmind-draft-mode> decks instead of failing closed on final builds.",
    )
    check_p.add_argument("--png-dir", type=Path, default=None, help="Directory for PNG slide previews.")
    check_p.add_argument("--render-figures", action="store_true", help="Compile figures/*.typ before main deck.")
    check_p.add_argument(
        "--figure-format",
        default="svg",
        choices=sorted(ALLOWED_FIGURE_FORMATS),
        help="Figure output format when --render-figures is set (default: svg).",
    )
    _add_typst_render_options(check_p, ppi_help="PNG preview resolution (72-600, default: 192).")

    render_p = subparsers.add_parser(
        "render",
        help="Compile a standalone .typ visual card or figure to PNG/SVG.",
        allow_abbrev=False,
    )
    render_p.add_argument("source", type=Path, help="Standalone Typst visual card (.typ).")
    render_p.add_argument("-o", "--output", type=Path, default=None, help="Compiled PNG or SVG output path.")
    render_p.add_argument(
        "--format",
        default="png",
        choices=sorted(ALLOWED_FIGURE_FORMATS),
        help="Output image format (default: png).",
    )
    render_p.add_argument("--root", type=Path, default=None, help="Typst --root directory (default: source parent).")
    _add_typst_render_options(render_p, ppi_help="PNG resolution (72-600, default: 192).")
    return parser


def main(argv: list[str] | None = None) -> int:
    parser = _build_parser()
    args = parser.parse_args(argv)
    state = {"emitted_json": False}
    try:
        if args.command == "check":
            run_check(args, state=state)
        else:
            run_render(args, state=state)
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
