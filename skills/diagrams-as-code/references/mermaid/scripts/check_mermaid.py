#!/usr/bin/env python3
"""Validate standalone Mermaid files and fenced Markdown Mermaid blocks via Mermaid CLI (>= 13)."""

from __future__ import annotations

import argparse
import fnmatch
import re
import shlex
import shutil
import subprocess
import sys
import tempfile
from collections.abc import Sequence
from dataclasses import dataclass
from pathlib import Path

DEFAULT_MERMAID_VERSION = "13.0.0"
MARKDOWN_SUFFIXES = frozenset({".md", ".mdx", ".markdown"})
MERMAID_SUFFIXES = frozenset({".mmd", ".mermaid"})
SKIP_DIRS = frozenset(
    {
        ".git",
        ".hg",
        ".jj",
        ".venv",
        ".cache",
        "__pycache__",
        "node_modules",
        "site",
        "dist",
        "build",
        "vendor",
        "target",
    }
)
V13_ONLY_HEADERS = frozenset(
    {
        "swimlane",
        "c4-beta",
        "usecase",
        "agentflow",
        "eventmodeling",
        "treeView",
        "venn",
        "venn-beta",
        "wardley",
        "cynefin",
        "ishikawa",
        "ishikawa-beta",
        "railroad",
        "railroad-ebnf",
        "railroad-abnf",
        "railroad-peg",
        "json",
        "yaml",
    }
)
BETA_ALIAS_HEADERS = {
    "architecture": "architecture-beta",
    "block": "block-beta",
    "xychart": "xychart-beta",
    "sankey": "sankey-beta",
    "packet": "packet-beta",
    "radar": "radar-beta",
    "treemap": "treemap-beta",
}

_FENCE_OPEN_RE = re.compile(r"^ {0,3}(`{3,}|~{3,})[ \t]*([^\r\n]*)$")
_FENCE_CLOSE_RE = re.compile(r"^ {0,3}(`{3,}|~{3,})[ \t]*$")
_TEMP_PATH_RE = re.compile(r"^.*?:\s*")
_HEADER_TOKEN_RE = re.compile(r"^[A-Za-z][A-Za-z0-9-]*")


@dataclass(frozen=True)
class Block:
    """One Mermaid source unit extracted from a standalone file or Markdown fence."""

    path: Path
    line: int
    source: str
    is_markdown: bool = True


@dataclass(frozen=True)
class CheckOptions:
    """Execution settings passed to Mermaid block validation."""

    output_format: str = "svg"
    strict_warnings: bool = False
    allow_v13_only: bool = False
    timeout: float = 30.0


def _is_mermaid_info(info: str) -> bool:
    token = info.strip().split(maxsplit=1)[0] if info.strip() else ""
    return token.lower() == "mermaid"


def extract_markdown_blocks(path: Path) -> tuple[list[Block], list[str]]:
    """Extract fenced Mermaid blocks and report unclosed Mermaid fences with 1-indexed line numbers."""
    text = path.read_text(encoding="utf-8")
    blocks: list[Block] = []
    errors: list[str] = []

    fence_char = ""
    fence_len = 0
    in_mermaid = False
    start_line = 0
    buf: list[str] = []

    for lineno, line in enumerate(text.splitlines(), start=1):
        if not fence_char:
            if match := _FENCE_OPEN_RE.match(line):
                marker, info = match.group(1), match.group(2)
                fence_char, fence_len = marker[0], len(marker)
                if _is_mermaid_info(info):
                    in_mermaid = True
                    start_line = lineno + 1
                    buf = []
            continue

        if close := _FENCE_CLOSE_RE.match(line):
            marker = close.group(1)
            if marker[0] == fence_char and len(marker) >= fence_len:
                if in_mermaid:
                    blocks.append(Block(path=path, line=start_line, source="\n".join(buf) + "\n", is_markdown=True))
                fence_char = ""
                fence_len = 0
                in_mermaid = False
                start_line = 0
                buf = []
                continue

        if in_mermaid:
            buf.append(line)

    if in_mermaid:
        errors.append(f"{path}:{max(1, start_line - 1)}: error: unclosed mermaid fence")
    return blocks, errors


def _is_excluded(path: Path, excludes: Sequence[str]) -> bool:
    posix = path.as_posix()
    return any(fnmatch.fnmatch(posix, pat) or path.match(pat) for pat in excludes)


def collect_targets(paths: Sequence[Path], excludes: Sequence[str] = ()) -> tuple[list[Path], list[str]]:
    """Expand files and directories into sorted Mermaid and Markdown file paths."""
    found: list[Path] = []
    errors: list[str] = []
    seen: set[Path] = set()

    for target in paths:
        if not target.exists():
            errors.append(f"{target}: error: path not found")
            continue
        if target.is_file():
            if not _is_excluded(target, excludes) and target not in seen:
                seen.add(target)
                found.append(target)
            continue
        for child in sorted(target.rglob("*")):
            if not child.is_file():
                continue
            rel_parts = child.relative_to(target).parts[:-1]
            if any(part in SKIP_DIRS for part in rel_parts):
                continue
            if _is_excluded(child, excludes):
                continue
            if child.suffix.lower() in (MARKDOWN_SUFFIXES | MERMAID_SUFFIXES) and child not in seen:
                seen.add(child)
                found.append(child)
    return found, errors


def _collect_blocks(paths: Sequence[Path], excludes: Sequence[str] = ()) -> tuple[list[Block], set[Path], list[str]]:
    files, errors = collect_targets(paths, excludes=excludes)
    blocks: list[Block] = []
    files_with_blocks: set[Path] = set()
    for path in files:
        suffix = path.suffix.lower()
        if suffix in MERMAID_SUFFIXES:
            blocks.append(Block(path=path, line=1, source=path.read_text(encoding="utf-8"), is_markdown=False))
            files_with_blocks.add(path)
        elif suffix in MARKDOWN_SUFFIXES:
            extracted, fence_errors = extract_markdown_blocks(path)
            errors.extend(fence_errors)
            if extracted:
                blocks.extend(extracted)
                files_with_blocks.add(path)
        else:
            errors.append(f"{path}: error: unsupported file extension (expected .md, .mdx, .mmd, or .mermaid)")
    return blocks, files_with_blocks, errors


def _skip_frontmatter(lines: Sequence[str]) -> int | None:
    """Return index of the first line after optional YAML frontmatter, or None if unclosed."""
    idx = 0
    while idx < len(lines) and not lines[idx].strip():
        idx += 1
    if idx < len(lines) and lines[idx].strip() == "---":
        idx += 1
        while idx < len(lines) and lines[idx].strip() != "---":
            idx += 1
        return None if idx >= len(lines) else idx + 1
    return idx


def extract_diagram_header(source: str) -> str | None:
    """Return the first Mermaid diagram header token after frontmatter and comments."""
    lines = source.lstrip("\ufeff").splitlines()
    idx = _skip_frontmatter(lines)
    if idx is None:
        return None

    in_directive = False
    for line in lines[idx:]:
        stripped = line.strip()
        if not stripped:
            continue
        if in_directive:
            in_directive = "}%%" not in stripped
            continue
        if stripped.startswith("%%{"):
            in_directive = "}%%" not in stripped
            continue
        if stripped.startswith("%%"):
            continue
        match = _HEADER_TOKEN_RE.match(stripped)
        return match.group(0) if match else None
    return None


def check_markdown_portability(block: Block) -> str | None:
    """Reject v13-only diagram types and un-suffixed beta aliases in Markdown fences."""
    if not block.is_markdown:
        return None
    header = extract_diagram_header(block.source)
    if header in V13_ONLY_HEADERS:
        return (
            f"{block.path}:{block.line}: error: diagram type '{header}' is Mermaid v13-only and not portable "
            "to GitHub/Zensical (pre-render from a .mmd file, or pass --allow-v13-only)"
        )
    if header in BETA_ALIAS_HEADERS:
        return (
            f"{block.path}:{block.line}: error: diagram type '{header}' is not portable to GitHub/Zensical v12; "
            f"use '{BETA_ALIAS_HEADERS[header]}' instead (or pass --allow-v13-only)"
        )
    return None


def resolve_mermaid_cmd(mermaid_version: str) -> list[str]:
    """Return a working Mermaid CLI command prefix, refusing unpinned downloads."""
    if mermaid := shutil.which("mermaid"):
        try:
            probe = subprocess.run([mermaid, "--version"], capture_output=True, text=True, timeout=10, check=False)
        except (OSError, subprocess.TimeoutExpired):
            probe = None
        if probe is not None and probe.returncode == 0:
            return [mermaid]

    if mise := shutil.which("mise"):
        return [mise, "x", f"npm:mermaid@{mermaid_version}", "--", "mermaid"]

    msg = (
        f"no working 'mermaid' CLI found (pin npm:mermaid@{mermaid_version} via mise, "
        "or pass --mermaid-cmd to specify a command)"
    )
    raise RuntimeError(msg)


def _format_diag(block: Block, tmp_file: Path, raw_stderr: str) -> list[str]:
    prefix = str(tmp_file)
    lines: list[str] = []
    for line in raw_stderr.splitlines():
        if not line.strip():
            continue
        cleaned = line.replace(prefix, f"{block.path}:{block.line}")
        if cleaned == line and line.startswith("/"):
            cleaned = f"{block.path}:{block.line}: {_TEMP_PATH_RE.sub('', line)}"
        elif not cleaned.startswith(f"{block.path}:{block.line}"):
            cleaned = f"{block.path}:{block.line}: {cleaned}"
        lines.append(cleaned)
    return lines


def validate_block(
    block: Block,
    cmd_prefix: Sequence[str],
    opts: CheckOptions,
    tmp_dir: Path,
    index: int,
) -> tuple[bool, bool, list[str], str]:
    """Render one block via Mermaid CLI and return (failed, warned, diagnostics, stdout)."""
    if not block.source.strip():
        return True, False, [f"{block.path}:{block.line}: error: empty mermaid block"], ""
    if not opts.allow_v13_only and (portability_err := check_markdown_portability(block)):
        return True, False, [portability_err], ""

    tmp_file = tmp_dir / f"{index:04d}.mmd"
    tmp_file.write_text(block.source, encoding="utf-8")
    try:
        proc = subprocess.run(
            [*cmd_prefix, "render", str(tmp_file), "--format", opts.output_format, "--warnings"],
            capture_output=True,
            text=True,
            timeout=opts.timeout,
            check=False,
        )
    except subprocess.TimeoutExpired:
        return True, False, [f"{block.path}:{block.line}: error: mermaid render timed out after {opts.timeout:g}s"], ""
    except OSError as exc:
        return True, False, [f"{block.path}:{block.line}: error: failed to run mermaid CLI: {exc}"], ""

    diags = _format_diag(block, tmp_file, proc.stderr)
    warned = proc.returncode == 0 and bool(diags)
    failed = proc.returncode != 0 or (opts.strict_warnings and warned)
    if proc.returncode != 0 and not diags:
        diags = [f"{block.path}:{block.line}: error: mermaid render exited with status {proc.returncode}"]
    return failed, warned, diags, proc.stdout


def _run_checks(blocks: Sequence[Block], cmd_prefix: Sequence[str], opts: CheckOptions) -> tuple[int, int]:
    err_count = 0
    warn_count = 0
    with tempfile.TemporaryDirectory(prefix="check-mermaid-") as tmp_raw:
        tmp_dir = Path(tmp_raw)
        for index, block in enumerate(blocks):
            is_fail, is_warn, diags, stdout = validate_block(block, cmd_prefix, opts, tmp_dir, index)
            warn_count += int(is_warn)
            err_count += int(is_fail)
            for diag in diags:
                sys.stderr.write(f"{diag}\n")
            if opts.output_format == "ascii" and not is_fail and stdout:
                sys.stdout.write(f"--- {block.path}:{block.line} ---\n{stdout}")
    return err_count, warn_count


def _build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    if sys.version_info >= (3, 14):
        parser.suggest_on_error = True
    parser.add_argument("paths", nargs="+", type=Path, help="Markdown files, .mmd files, or directories to scan")
    parser.add_argument(
        "--mermaid-version",
        default=DEFAULT_MERMAID_VERSION,
        help=f"npm:mermaid version for mise x fallback (default: {DEFAULT_MERMAID_VERSION})",
    )
    parser.add_argument(
        "--mermaid-cmd",
        default="",
        help="Explicit command prefix to invoke mermaid (for example: 'mermaid' or 'node ./cli.js')",
    )
    parser.add_argument("--format", choices=("svg", "ascii"), default="svg", help="Render format (default: svg)")
    parser.add_argument(
        "--strict-warnings",
        action="store_true",
        help="Fail on non-fatal Mermaid warnings such as CONFIG_UNKNOWN_KEY or MARKDOWN_NOT_READ",
    )
    parser.add_argument(
        "--allow-v13-only",
        action="store_true",
        help="Allow Mermaid v13-only diagram types and un-suffixed beta aliases in Markdown fences",
    )
    parser.add_argument(
        "--exclude",
        action="append",
        default=[],
        metavar="GLOB",
        help="Skip file paths matching this glob pattern (repeatable)",
    )
    parser.add_argument("--require-blocks", action="store_true", help="Fail when no Mermaid blocks are found")
    parser.add_argument("--timeout", type=float, default=30.0, help="Per-diagram timeout in seconds (default: 30)")
    return parser


def main(argv: Sequence[str] | None = None) -> int:
    """Validate Mermaid syntax in .mmd/.mermaid files and fenced blocks inside Markdown."""
    parser = _build_parser()
    args = parser.parse_args(argv)
    if args.timeout <= 0:
        parser.error("--timeout must be > 0")

    blocks, files_with_blocks, errors = _collect_blocks(args.paths, excludes=args.exclude)
    for err in errors:
        sys.stderr.write(f"{err}\n")
    if args.require_blocks and not blocks:
        sys.stderr.write("error: no mermaid diagrams found\n")
        return 1
    if not blocks:
        if errors:
            return 1
        sys.stdout.write("Checked 0 mermaid diagram(s) across 0 file(s).\n")
        return 0

    try:
        cmd_prefix = shlex.split(args.mermaid_cmd) if args.mermaid_cmd else resolve_mermaid_cmd(args.mermaid_version)
        if not cmd_prefix:
            msg = "--mermaid-cmd must not be empty"
            raise RuntimeError(msg)
    except RuntimeError as exc:
        sys.stderr.write(f"error: {exc}\n")
        return 1

    opts = CheckOptions(
        output_format=args.format,
        strict_warnings=args.strict_warnings,
        allow_v13_only=args.allow_v13_only,
        timeout=args.timeout,
    )
    block_errs, warn_count = _run_checks(blocks, cmd_prefix, opts)
    total_errs = len(errors) + block_errs
    status = "failed" if total_errs else "all valid"
    sys.stdout.write(
        f"Checked {len(blocks)} mermaid diagram(s) across {len(files_with_blocks)} file(s): "
        f"{status} ({total_errs} error(s), {warn_count} warning(s)).\n"
    )
    return 1 if total_errs else 0


if __name__ == "__main__":
    raise SystemExit(main())
