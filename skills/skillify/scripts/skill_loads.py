#!/usr/bin/env python3
"""Count the sessions that loaded each skill from local agy, Copilot CLI, and Pi transcripts.

A load is a file-read tool call touching a catalog skill's SKILL.md, references/, scripts/, assets/, or templates/;
catalog text injected at startup and quoted prompts are not tool calls, so they never count. Only names and counts
leave the transcripts: no prompt, path, or message text is printed.

Limits: path matching also counts repo edits reading `skills/<name>/...` inside a dotfiles checkout (not only
`~/.agents/skills/`).
"""

from __future__ import annotations

import argparse
import json
import re
import shutil
import sqlite3
import subprocess
import sys
import time
from collections import Counter
from collections.abc import Callable, Iterator, Sequence
from contextlib import closing
from datetime import date, datetime, timezone
from pathlib import Path
from urllib.parse import quote

_SKILL_PATH = re.compile(
    r"(?:^|[/\"'])skills/([a-z0-9][a-z0-9-]*)/(?:SKILL\.md|references/|scripts/|assets/|templates/)"
)
_CREATED_RE = re.compile(r"^\s*created:\s*[\"']?(\d{4}-\d{2}-\d{2})[\"']?\s*$", re.MULTILINE)
_AGY_READS = frozenset({"read_file", "view_file"})
_COPILOT_READS = frozenset({"view", "read", "read_file", "view_file"})
_PI_READS = frozenset({"read"})


def _loads_line(line: bytes) -> dict[str, object] | None:
    try:
        record = json.loads(line)
    except UnicodeDecodeError:
        try:
            record = json.loads(line.decode("utf-8", errors="replace"))
        # Keep Python 3.10+ tuple parens (Ruff py314 target otherwise strips them per PEP 758).
        except (ValueError, RecursionError):  # fmt: skip
            return None
    except (ValueError, RecursionError):  # fmt: skip
        return None
    if not isinstance(record, dict):
        return None
    return {str(key): value for key, value in record.items()}


def agy_loads(path: Path) -> set[str]:
    """Skills read through agy's file tools in one conversation transcript."""
    loads: set[str] = set()
    with path.open("rb") as stream:
        for line in stream:
            if b"skills/" not in line or (b"read_file" not in line and b"view_file" not in line):
                continue
            if (record := _loads_line(line)) is None or not isinstance(calls := record.get("tool_calls"), list):
                continue
            for call in calls:
                if isinstance(call, dict) and call.get("name") in _AGY_READS:
                    loads.update(_SKILL_PATH.findall(json.dumps(call.get("args"))))
    return loads


def copilot_loads(path: Path) -> set[str]:
    """Skills read through Copilot CLI file tools in one session events.jsonl file."""
    loads: set[str] = set()
    with path.open("rb") as stream:
        for line in stream:
            if b"skills/" not in line or (b"toolRequests" not in line and b"tool.execution_start" not in line):
                continue
            if (record := _loads_line(line)) is None or not isinstance(data := record.get("data"), dict):
                continue
            rtype = record.get("type")
            if rtype == "assistant.message" and isinstance(reqs := data.get("toolRequests"), list):
                for req in reqs:
                    if isinstance(req, dict) and req.get("name") in _COPILOT_READS:
                        raw_args = req.get("arguments") if "arguments" in req else req.get("args")
                        loads.update(_SKILL_PATH.findall(json.dumps(raw_args)))
            elif rtype == "tool.execution_start" and data.get("toolName") in _COPILOT_READS:
                loads.update(_SKILL_PATH.findall(json.dumps(data.get("arguments"))))
    return loads


def pi_loads(path: Path) -> set[str]:
    """Skills read through Pi's file read tool calls in one session JSONL file."""
    loads: set[str] = set()
    with path.open("rb") as stream:
        for line in stream:
            if b"skills/" not in line or b"toolCall" not in line:
                continue
            if (record := _loads_line(line)) is None or record.get("type") != "message":
                continue
            msg = record.get("message")
            content = msg.get("content") if isinstance(msg, dict) else record.get("content")
            if not isinstance(content, list):
                continue
            for item in content:
                if isinstance(item, dict) and item.get("type") == "toolCall" and item.get("name") in _PI_READS:
                    loads.update(_SKILL_PATH.findall(json.dumps(item.get("arguments"))))
    return loads


def _file_mtime(path: Path) -> float | None:
    try:
        return path.stat().st_mtime if path.is_file() else None
    except OSError:
        return None


def _iter_glob_files(root: Path, pattern: str, *, since: float) -> list[list[Path]]:
    if not root.is_dir():
        return []
    try:
        candidates = list(root.glob(pattern))
    except OSError:
        return []
    return [[path] for path in candidates if (mtime := _file_mtime(path)) is not None and mtime >= since]


def agy_transcripts(root: Path) -> Iterator[Path]:
    """Yield the preferred JSONL transcript file inside each agy conversation directory."""
    try:
        directories = list(root.iterdir()) if root.is_dir() else []
    except OSError:
        return
    for directory in directories:
        logs = directory / ".system_generated" / "logs"
        try:
            found = next(
                (logs / name for name in ("transcript.jsonl", "transcript_full.jsonl") if (logs / name).is_file()),
                None,
            )
        except OSError:
            continue
        if found is not None:
            yield found


def _agy_parents(db_path: Path) -> dict[str, str]:
    if not db_path.is_file():
        return {}
    try:
        with closing(sqlite3.connect(f"file:{quote(str(db_path))}?mode=ro", uri=True)) as conn:
            rows = conn.execute(
                "SELECT conversation_id, parent_conversation_id FROM conversation_summaries "
                "WHERE parent_conversation_id IS NOT NULL AND parent_conversation_id != ''"
            ).fetchall()
    # Keep Python 3.10+ tuple parens (PEP 758 under py314 target).
    except (sqlite3.Error, OSError):  # fmt: skip
        return {}
    return {
        cid: pid for cid, pid in rows if isinstance(cid, str) and isinstance(pid, str) and cid and pid and cid != pid
    }


def _agy_groups(app_dir: Path, *, since: float) -> list[list[Path]]:
    parents = _agy_parents(app_dir / "conversation_summaries.db")
    groups: dict[str, list[tuple[float, Path]]] = {}
    for path in agy_transcripts(app_dir / "brain"):
        try:
            mtime = path.stat().st_mtime
        except OSError:
            continue
        cid = path.parents[2].name
        seen = {cid}
        while (parent := parents.get(cid)) and parent not in seen:
            seen.add(parent)
            cid = parent
        groups.setdefault(cid, []).append((mtime, path))
    return [[path for _, path in entries] for entries in groups.values() if max(mtime for mtime, _ in entries) >= since]


def _safe_loads(loader: Callable[[Path], set[str]], path: Path) -> set[str] | None:
    try:
        return loader(path)
    except OSError:
        return None


def count(home: Path, catalog: set[str], *, since: float, audit: int) -> tuple[int, int, list[tuple[str, int]]]:
    """Return sessions seen, audit sessions excluded, and per-skill session counts, most loaded first."""
    loads: Counter[str] = Counter()
    sessions = audits = 0
    sources: list[tuple[Callable[[Path], set[str]], list[list[Path]]]] = [
        (agy_loads, _agy_groups(home / ".gemini/antigravity-cli", since=since)),
        (copilot_loads, _iter_glob_files(home / ".copilot/session-state", "*/events.jsonl", since=since)),
        (pi_loads, _iter_glob_files(home / ".pi/agent/sessions", "**/*.jsonl", since=since)),
    ]
    for loader, groups in sources:
        for group in groups:
            found: set[str] = set()
            readable = False
            for path in group:
                if (loaded := _safe_loads(loader, path)) is not None:
                    found |= loaded
                    readable = True
            if not readable:
                continue
            matched = found & catalog
            sessions += 1
            if len(matched) >= audit:
                audits += 1
            else:
                loads.update(matched)
    rows = [(name, loads[name]) for name in catalog]
    rows.sort(key=lambda row: (-row[1], row[0]))
    return sessions, audits, rows


def _repo_created_dates(git: str, parent_dir: Path, entries: list[tuple[str, Path]]) -> dict[str, str]:
    try:
        top = subprocess.run(
            [git, "-C", str(parent_dir), "rev-parse", "--show-toplevel"],
            capture_output=True,
            text=True,
            check=False,
            timeout=5,
        )
        if top.returncode != 0 or not top.stdout.strip():
            return {}
        repo_root = Path(top.stdout.strip()).resolve()
        rel_to_name = {resolved.relative_to(repo_root).as_posix(): name for name, resolved in entries}
        log = subprocess.run(
            [
                git,
                "-C",
                str(repo_root),
                "-c",
                "core.quotepath=false",
                "log",
                "--no-renames",
                "--diff-filter=A",
                "--name-only",
                "--format=%cs",
                "--",
                *rel_to_name,
            ],
            capture_output=True,
            text=True,
            encoding="utf-8",
            errors="replace",
            check=False,
            timeout=10,
        )
    except (OSError, ValueError, subprocess.SubprocessError):  # fmt: skip
        return {}
    if log.returncode != 0:
        return {}
    dates: dict[str, str] = {}
    current_date = ""
    for line in log.stdout.splitlines():
        stripped = line.strip()
        if len(stripped) == 10 and stripped[4:5] == "-" and stripped[7:8] == "-":
            current_date = stripped
        elif current_date and (name := rel_to_name.get(stripped)):
            dates[name] = current_date
    return dates


def _git_created_dates(skills_dir: Path) -> dict[str, str]:
    """Resolve earliest Git add dates for skills whose SKILL.md lives in a Git repo."""
    git = shutil.which("git")
    if git is None:
        return {}
    by_repo: dict[Path, list[tuple[str, Path]]] = {}
    for skill_md in skills_dir.glob("*/SKILL.md"):
        if not skill_md.is_file():
            continue
        try:
            resolved = skill_md.resolve(strict=True)
        except OSError:
            continue
        by_repo.setdefault(resolved.parent.parent, []).append((skill_md.parent.name, resolved))
    dates: dict[str, str] = {}
    for parent_dir, entries in by_repo.items():
        dates.update(_repo_created_dates(git, parent_dir, entries))
    return dates


def _created_dates(skills_dir: Path, days: int) -> tuple[dict[str, str], set[str]]:
    """Return all `{skill_name: YYYY-MM-DD}` created dates and the subset created within `days` days."""
    today = datetime.now(tz=timezone.utc).date()
    all_dates: dict[str, str] = _git_created_dates(skills_dir)
    for skill_md in skills_dir.glob("*/SKILL.md"):
        if not skill_md.is_file():
            continue
        try:
            text = skill_md.read_text(encoding="utf-8", errors="replace")[:1500]
        except OSError:
            continue
        if not text.startswith(("---\n", "---\r\n")):
            continue
        end = text.find("\n---", 3)
        if end == -1:
            continue
        match = _CREATED_RE.search(text[3:end])
        if not match:
            continue
        all_dates[skill_md.parent.name] = match.group(1)
    recent: set[str] = set()
    valid_dates: dict[str, str] = {}
    for name, raw in all_dates.items():
        try:
            created = date.fromisoformat(raw)
        except ValueError:
            continue
        valid_dates[name] = raw
        if (today - created).days <= days:
            recent.add(name)
    return valid_dates, recent


def main(argv: Sequence[str] | None = None) -> int:
    """Parse CLI arguments and report skill load counts from local agent transcripts."""
    parser = argparse.ArgumentParser(
        description=__doc__,
        formatter_class=argparse.RawDescriptionHelpFormatter,
        allow_abbrev=False,
    )
    if sys.version_info >= (3, 14):
        parser.suggest_on_error = True
    parser.add_argument("--days", type=int, default=30, metavar="N", help="Observation window in days (default: 30)")
    parser.add_argument(
        "--skills",
        type=Path,
        default=Path.home() / ".agents/skills",
        metavar="DIR",
        help="Catalog to measure: each <name>/SKILL.md below it (default: ~/.agents/skills)",
    )
    parser.add_argument(
        "--audit",
        type=int,
        default=8,
        metavar="N",
        help="Exclude a session that loaded N skills or more: a catalog review, not a task (default: 8)",
    )
    parser.add_argument("-j", "--json", action="store_true", help="Emit one JSON document")
    args = parser.parse_args(argv)
    if args.days < 1 or args.audit < 2:
        parser.error("--days must be at least 1 and --audit at least 2")
    try:
        catalog = {path.parent.name for path in args.skills.glob("*/SKILL.md") if path.is_file()}
    except OSError as error:
        sys.stderr.write(f"skill_loads: unreadable skills directory {args.skills} ({type(error).__name__})\n")
        return 1
    if not catalog:
        parser.error(f"no skills found under {args.skills}")
    sessions, audits, rows = count(Path.home(), catalog, since=time.time() - args.days * 86400, audit=args.audit)
    all_created, recent = _created_dates(args.skills, args.days)
    if args.json:
        document = {
            "schema": "skillify.skill-loads/v2",
            "days": args.days,
            "sessions": sessions,
            "audit_sessions_excluded": audits,
            "skills": [
                {"skill": name, "loads": total, "created": all_created.get(name), "is_new": name in recent}
                for name, total in rows
            ],
        }
        sys.stdout.write(json.dumps(document, separators=(",", ":")) + "\n")
        return 0

    sys.stdout.write(f"Skill loads over {args.days} days · sessions: {sessions} · audits excluded: {audits}\n")
    loaded = [(name, total) for name, total in rows if total]
    width = max((len(name) for name, _ in loaded), default=0)
    for name, total in loaded:
        sys.stdout.write(f"{name:<{width}}  {total}\n")
    unloaded = [name for name, total in rows if not total]
    unloaded_labels = [f"{name}(new:{all_created[name]})" if name in recent else name for name in unloaded]
    sys.stdout.write(f"No observed load ({len(unloaded)}): {' '.join(unloaded_labels) or '-'}\n")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
