"""Count the paths each gitignore-syntax pattern matches in a Git repository.

Reads only: Git attributes every path to the highest-precedence pattern that
decides it, so a pattern with zero hits is unused or shadowed by another one.
"""

from __future__ import annotations

import argparse
import json
import os
import re
import subprocess
import sys
from collections import defaultdict
from collections.abc import Sequence
from pathlib import Path
from typing import Any

SAMPLES = 2
TIMEOUT = 60
_TRAILING_SPACES_RE = re.compile(r"(?<!\\)((?:\\\\)*) +$")


def _safe_str(value: str) -> str:
    return value.encode("utf-8", "replace").decode("utf-8")


def git(root: Path, *args: str, stdin: bytes | None = None, empty_ok: bool = False) -> bytes:
    """Run a bounded git subcommand under root and return raw stdout bytes."""
    result = subprocess.run(
        ["git", "-C", str(root), *args],  # noqa: S607 - git resolves from PATH like every repository task
        input=stdin,
        stdin=subprocess.DEVNULL if stdin is None else None,
        capture_output=True,
        timeout=TIMEOUT,
        check=False,
    )
    # check-ignore (no match) and config --get (unset) exit 1 with a valid, empty answer.
    if result.returncode and not (empty_ok and result.returncode == 1):
        detail = result.stderr.decode("utf-8", "replace").strip()
        raise RuntimeError(f"git {args[0]} failed (exit {result.returncode}): {detail}")
    return result.stdout


def split(output: bytes) -> list[str]:
    """Split NUL-delimited git output using surrogateescape for arbitrary filesystem paths."""
    if not output:
        return []
    return [item.decode("utf-8", "surrogateescape") for item in output.removesuffix(b"\0").split(b"\0")]


def candidate_paths(root: Path) -> tuple[list[str], set[str]]:
    """Tracked and untracked files plus ignored entries, collapsing ignored directories."""
    tracked = split(git(root, "ls-files", "-z", "--cached"))
    untracked = split(git(root, "ls-files", "-z", "--others", "--exclude-standard"))
    ignored = split(git(root, "ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--directory"))
    return sorted({*tracked, *untracked, *ignored}), set(tracked)


def global_excludes(root: Path) -> Path | None:
    """Resolve the active global git excludes file path."""
    raw = git(root, "config", "--path", "--get", "core.excludesFile", empty_ok=True)
    if raw:
        configured = raw.decode("utf-8", "surrogateescape").rstrip("\r\n")
        # All Git probes run from root, including resolution of relative excludes files.
        return root / Path(configured).expanduser() if configured else None
    base = Path(os.environ.get("XDG_CONFIG_HOME") or Path.home() / ".config")
    return base / "git/ignore"


def patterns(path: Path) -> list[tuple[int, str]]:
    """Patterns as git reads them: leading spaces count, and only unescaped trailing spaces drop."""
    text = path.read_text(encoding="utf-8-sig")
    raw_lines = text.split("\n")
    if raw_lines and raw_lines[-1] == "":
        raw_lines.pop()
    lines = [line.removesuffix("\r") for line in raw_lines]
    trimmed = ((number, _TRAILING_SPACES_RE.sub(r"\1", line)) for number, line in enumerate(lines, 1))
    return [(number, line) for number, line in trimmed if line and not line.startswith("#")]


def attribute(root: Path, paths: Sequence[str], extra: Path | None) -> dict[tuple[str, int], list[str]]:
    """Map (source, line) to the paths whose ignore decision that pattern owns."""
    if not paths:
        return {}
    config = ["-c", f"core.excludesFile={extra}"] if extra else []
    stdin = b"\0".join(item.encode("utf-8", "surrogateescape") for item in paths)
    fields = split(
        git(root, *config, "check-ignore", "--no-index", "--verbose", "--stdin", "-z", stdin=stdin, empty_ok=True)
    )
    hits: dict[tuple[str, int], list[str]] = defaultdict(list)
    for source, line, _pattern, path in zip(*(iter(fields),) * 4, strict=True):
        if source and line:
            resolved = str((root / source).resolve()) if not Path(source).is_absolute() else str(Path(source).resolve())
            hits[resolved, int(line)].append(path)
    return hits


def _audit_target(  # noqa: PLR0913 - internal audit context passed explicitly
    target: Path,
    *,
    root: Path,
    paths: list[str],
    tracked: set[str],
    gitignore_hits: dict[tuple[str, int], list[str]],
    global_patterns: set[str],
) -> dict[str, Any]:
    # Other files such as .ignore are audited as the excludes file, so a
    # .gitignore pattern that already decides a path shadows them. That
    # emulation has two limits: excludes patterns anchor to the repository
    # root, and a negation cannot override .gitignore as it does in search.
    in_repo = target.is_relative_to(root)
    gitignore = target.name == ".gitignore" and in_repo
    hits = gitignore_hits if gitignore else attribute(root, paths, target)
    warnings: list[str] = []
    if not gitignore and not in_repo and target.name == ".gitignore":
        warnings.append(
            "external .gitignore: audited as an excludes file outside the repository; "
            "anchored patterns resolve against the repository root"
        )
    elif not gitignore and in_repo and target.parent != root:
        if target.parent == root / ".git" / "info" and target.name == "exclude":
            pass
        else:
            warnings.append(
                f"nested {target.name}: anchored patterns resolve against the repository root, "
                f"not {target.parent.relative_to(root)}/; verify them with rg or fd"
            )
    seen: dict[str, int] = {}
    entries = []
    for number, pattern in patterns(target):
        matched = hits.get((str(target), number), [])
        notes = []
        if pattern in seen:
            notes.append(f"duplicate of line {seen[pattern]}")
        if gitignore and pattern in global_patterns:
            notes.append("also in global excludes")
        # Never report an unmatched search negation as prunable: it may re-include gitignored paths.
        unmeasured = not gitignore and pattern.startswith("!")
        if unmeasured:
            notes.append("negation: re-includes for search; not measurable here")
        seen.setdefault(pattern, number)
        entries.append(
            {
                "line": number,
                "pattern": pattern,
                "status": "used" if matched else "n/a" if unmeasured else "unused",
                "notes": notes,
                "matches": len(matched),
                "tracked": sum(item in tracked for item in matched),
                "samples": [_safe_str(s) for s in matched[:SAMPLES]],
            }
        )
    name = _safe_str(str(target.relative_to(root)) if in_repo else str(target))
    return {"file": name, "warnings": warnings, "patterns": entries}


def audit(root: Path, files: Sequence[Path]) -> dict[str, Any]:
    """Audit ignore files inside or against a Git repository and return structured hit counts."""
    start = root.parent if root.is_file() else root
    repo_root = Path(
        git(start, "rev-parse", "--show-toplevel").decode("utf-8", "surrogateescape").rstrip("\r\n")
    ).resolve()
    paths, tracked = candidate_paths(repo_root)
    global_file = global_excludes(repo_root)
    global_patterns = {line for _, line in patterns(global_file)} if global_file and global_file.is_file() else set()
    # --exclude-standard skips tool-written .gitignore files inside ignored caches and environments.
    listed = split(
        git(repo_root, "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", ":(glob)**/.gitignore")
    )
    targets = [((start / path) if not path.is_absolute() else path).resolve() for path in files] or [
        resolved for item in listed if (resolved := (repo_root / item).resolve()).is_file()
    ]
    needs_gi = any(t.name == ".gitignore" and t.is_relative_to(repo_root) for t in targets)
    gitignore_hits = attribute(repo_root, paths, None) if needs_gi else {}
    reports = [
        _audit_target(
            target,
            root=repo_root,
            paths=paths,
            tracked=tracked,
            gitignore_hits=gitignore_hits,
            global_patterns=global_patterns,
        )
        for target in targets
    ]
    return {
        "root": _safe_str(str(repo_root)),
        "global_excludes": _safe_str(str(global_file)) if global_file else None,
        "files": reports,
    }


def render(report: dict[str, Any]) -> str:
    """Render an ignore audit report dict as human-readable text."""
    lines = [f"root: {report['root']} · global excludes: {report['global_excludes']}"]
    for item in report["files"]:
        lines.append(f"\n{item['file']}")
        lines.extend(f"  warning: {warning}" for warning in item["warnings"])
        for entry in item["patterns"]:
            count = f"{entry['matches']} ({entry['tracked']} tracked)" if entry["tracked"] else str(entry["matches"])
            notes = f" [{'; '.join(entry['notes'])}]" if entry["notes"] else ""
            sample = f" e.g. {', '.join(entry['samples'])}" if entry["samples"] else ""
            lines.append(f"  {entry['line']:>4} {entry['status']:<6} {count:>14}  {entry['pattern']}{notes}{sample}")
    return "\n".join(lines)


def main(argv: Sequence[str] | None = None) -> int:
    """Parse CLI arguments and run the Git ignore pattern audit."""
    parser = argparse.ArgumentParser(
        description=__doc__,
        formatter_class=argparse.RawDescriptionHelpFormatter,
        allow_abbrev=False,
    )
    if sys.version_info >= (3, 14):
        parser.suggest_on_error = True
    parser.add_argument("files", nargs="*", type=Path, help="ignore files to audit (default: every .gitignore)")
    parser.add_argument("--root", type=Path, default=Path(), help="any path inside the repository")
    parser.add_argument("--json", action="store_true", help="emit structured JSON")
    args = parser.parse_args(argv)
    try:
        report = audit(args.root, args.files)
    except (
        RuntimeError,
        OSError,
        ValueError,
        UnicodeDecodeError,
        UnicodeEncodeError,
        subprocess.TimeoutExpired,
    ) as error:
        if args.json:
            sys.stderr.write(json.dumps({"ok": False, "error": _safe_str(str(error))}) + "\n")
        else:
            sys.stderr.write(f"Ignore audit error: {_safe_str(str(error))}\n")
        return 1
    sys.stdout.write((json.dumps(report, indent=2) if args.json else render(report)) + "\n")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
