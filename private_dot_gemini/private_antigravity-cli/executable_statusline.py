#!/usr/bin/env -S python3 -I -S
"""Render agy's state JSON payload as a minimal ANSI status line."""

from __future__ import annotations

import json
import math
import os
import posixpath
import re
import shutil
import subprocess
import sys
import unicodedata
from collections.abc import Mapping
from contextlib import suppress
from pathlib import Path

ANSI = re.compile(r"\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\))")
SESSION_RE = re.compile(r"^[A-Za-z0-9._-]+$")
PANE_RE = re.compile(r"^[0-9]+$")
UUID_RE = re.compile(r"^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")
SEPARATOR = " · "
STATES = {
    "error": ("\uf06a", "1;31"),
    "needs input": ("\uf071", "1;33"),
    "thinking": ("\uf0eb", "33"),
    "background": ("\uf017", "33"),
    "idle": ("\uf00c", "32"),
}
VIM_COLORS = {"N": "34", "I": "32", "V": "35"}
Segment = tuple[str, str, int]


def clean(value: object) -> str:
    """Strip terminal controls and constrain each untrusted display field."""
    if not isinstance(value, str):
        return ""
    return " ".join("".join(c for c in ANSI.sub("", value[:2048]) if c.isprintable()).split())[:80]


def record(value: object) -> Mapping[str, object]:
    """Return `value` when it is a dict, otherwise an empty mapping."""
    return value if isinstance(value, dict) else {}


def number(value: object, maximum: float) -> float | None:
    """Parse a finite non-boolean number bounded by `[0, maximum]`, or return None."""
    if isinstance(value, bool) or not isinstance(value, (int, float)):
        return None
    try:
        result = float(value)
    except OverflowError:
        return None
    return result if math.isfinite(result) and 0 <= result <= maximum else None


def _cols(text: str) -> int:
    return sum(0 if unicodedata.combining(c) else 2 if unicodedata.east_asian_width(c) in "WF" else 1 for c in text)


def clip(text: str, width: int) -> str:
    """Fit terminal columns, including wide characters and combining marks."""
    if _cols(text) <= width:
        return text
    if width < 1:
        return ""
    kept: list[str] = []
    used = 0
    for char in text:
        used += _cols(char)
        if used > width - 1:
            break
        kept.append(char)
    return "".join(kept) + "…"


def fit(segments: list[Segment], width: int) -> list[Segment]:
    """Drop lower-priority optional segments before clipping project or activity."""
    gap = _cols(SEPARATOR)
    while sum(_cols(s[0]) for s in segments) + gap * (len(segments) - 1) > width:
        optional = [(s[2], i) for i, s in enumerate(segments) if s[2] > 0]
        if not optional:
            break
        segments.pop(max(optional)[1])
    if len(segments) == 2 and sum(_cols(s[0]) for s in segments) + gap > width:
        project, activity = segments
        available = width - _cols(activity[0]) - gap
        if available > 0:
            return [(clip(project[0], available), project[1], 0), activity]
        return [(clip(activity[0], width), activity[1], 0)]
    return segments


def duration(seconds: float) -> str:
    """Format a duration in seconds as compact minutes, hours, or days."""
    minutes = math.ceil(seconds / 60)
    if minutes < 60:
        return f"{minutes}m"
    hours, minutes = divmod(minutes, 60)
    if hours < 24:
        return f"{hours}h{minutes:02d}m"
    days, hours = divmod(hours, 24)
    return f"{days}d{hours}h"


def compact(count: float) -> str:
    """Format a token count as compact units."""
    if count >= 999_500:
        return f"{count / 1_000_000:.2f}M" if count < 9_995_000 else f"{count / 1_000_000:.1f}M"
    if count >= 1_000:
        return f"{count / 1_000:.1f}k" if count < 99_950 else f"{count / 1_000:.0f}k"
    return f"{count:.0f}"


def location(workspace: Mapping[str, object], cwd: object) -> tuple[str, str]:
    """Return the project name and subdirectory when agy runs below its root."""
    project_dir, current_dir = workspace.get("project_dir"), workspace.get("current_dir")
    path = next((p for p in (project_dir, current_dir, cwd) if isinstance(p, str) and p), "")
    base = posixpath.basename(posixpath.normpath(path))
    name = ("" if base == "." else clean(base)) or "agy"
    if isinstance(project_dir, str) and project_dir and isinstance(current_dir, str) and current_dir:
        root, current = posixpath.normpath(project_dir), posixpath.normpath(current_dir)
        if root.startswith("/") == current.startswith("/"):
            rel = posixpath.relpath(current, root)
            if rel not in {".", ".."} and not rel.startswith("../") and (sub := clean(rel)):
                return name, "/" + sub
    return name, ""


def _context_segment(payload: Mapping[str, object]) -> Segment | None:
    ctx = number(record(payload.get("context_window")).get("used_percentage"), 100)
    if ctx is None:
        return None
    # Warn early (35% / 50%) so long sessions compact before context bloat.
    return (f"\uf0e4 {ctx:.0f}%", "31" if ctx >= 50 else "33" if ctx >= 35 else "36", 1)


def _usage_segments(payload: Mapping[str, object]) -> list[Segment]:
    segs: list[Segment] = []
    ctx = record(payload.get("context_window"))
    inp = number(ctx.get("total_input_tokens"), 10**12)
    out = number(ctx.get("total_output_tokens"), 10**12)
    if (tokens := (inp or 0.0) + (out or 0.0)) > 0:
        segs.append((f"\uf201 {compact(tokens)} tok", "90", 3))
    cost = record(payload.get("cost"))
    if (usd := number(cost.get("total_usd"), 1_000_000)) and usd > 0:
        prefix = "~" if cost.get("estimated") is True else ""
        label = f"{prefix}<$0.01" if usd < 0.01 else f"{prefix}${usd:.2f}"
        segs.append((label, "31" if usd >= 20 else "33" if usd >= 5 else "90", 2))
    return segs


def _quota_segment(payload: Mapping[str, object]) -> Segment | None:
    # Report only the global Gemini weekly bucket; ignore 5-hour and 3P buckets.
    quota = next(
        (record(raw) for key, raw in record(payload.get("quota")).items() if str(key).lower() == "gemini-weekly"),
        {},
    )
    frac = None if quota.get("disabled") is True else number(quota.get("remaining_fraction"), 1)
    if frac is None:
        return None
    left = frac * 100
    # Battery glyphs run full (U+F240) to empty (U+F244).
    text = f"{chr(0xF244 - round(frac * 4))} {left:.0f}%"
    if reset := number(quota.get("reset_in_seconds"), 10**8):
        text += f" ↻ {duration(reset)}"
    return (text, "31" if left <= 5 else "33" if left <= 20 else "90", 3)


def _alert_segments(payload: Mapping[str, object], tasks: float | None) -> list[Segment]:
    segs: list[Segment] = []
    raw_subs = payload.get("subagents")
    running = (
        sum(isinstance(x, dict) and x.get("status") == "running" for x in raw_subs) if isinstance(raw_subs, list) else 0
    )
    if running:
        segs.append((f"\uf0c0 {running} {'agent' if running == 1 else 'agents'}", "36", 1))
    if tasks:
        count = int(tasks)
        segs.append((f"\uf0ae {count} {'task' if count == 1 else 'tasks'}", "36", 1))
    if queued := number(payload.get("pending_input_count"), 10000):
        segs.append((f"\uf086 {queued:.0f} queued", "33", 1))
    sandbox = record(payload.get("sandbox"))
    if sandbox.get("enabled") is True:
        net = sandbox.get("allow_network") is True
        segs.append((f"\uf023 sandbox{' +net' if net else ''}", "33" if net else "32", 1))
    return segs


def render(payload: Mapping[str, object], *, color: bool = False) -> str:
    """Render an agy statusline string from state JSON."""
    vcs = record(payload.get("vcs"))
    branch, dirty = clean(vcs.get("branch")), vcs.get("dirty") is True
    state = "needs input" if payload.get("tool_confirmation_pending") is True else clean(payload.get("agent_state"))
    tasks = number(payload.get("task_count"), 10000)
    if state == "idle" and tasks:
        state = "background"
    state = state.replace("tool_use", "working").replace("initializing", "starting") or "starting"
    name, subdir = location(record(payload.get("workspace")), payload.get("cwd"))

    # Standard 16 ANSI slots inherit fmind/theme through Ghostty without hard-coded RGB values.
    icon, activity_color = STATES.get(state, ("\uf110", "34"))
    segments: list[Segment] = [(f"\uf07b {clip(name + subdir, 40)}{'*' if dirty and not branch else ''}", "1;34", 0)]
    if branch:
        segments.append((f"\ue0a0 {clip(branch, 20)}{'*' if dirty else ''}", "33" if dirty else "90", 4))
    segments.append((f"{icon} {state}", activity_color, 0))
    model = record(payload.get("model"))
    if model_name := clean(model.get("display_name")) or clean(model.get("id")):
        segments.append((f"\uf2db {clip(model_name, 40)}", "35", 2))
    if ctx_seg := _context_segment(payload):
        segments.append(ctx_seg)
    segments.extend(_usage_segments(payload))
    if quota_seg := _quota_segment(payload):
        segments.append(quota_seg)
    segments.extend(_alert_segments(payload, tasks))
    if vim_mode := clean(record(payload.get("vim")).get("mode")).strip("- "):
        segments.append((f"\ue62b {vim_mode}", VIM_COLORS.get(vim_mode[:1], "90"), 5))

    width = number(payload.get("terminal_width"), 10000)
    fitted = fit(segments, max(1, int(width) - 1) if width else 120)
    if not color:
        return SEPARATOR.join(text for text, _shade, _prio in fitted)
    return f"\x1b[90m{SEPARATOR}\x1b[0m".join(f"\x1b[{shade}m{text}\x1b[0m" for text, shade, _prio in fitted)


def _resurrect_cwd(payload: Mapping[str, object]) -> str | None:
    """Return the first existing absolute workspace directory from payload."""
    ws = record(payload.get("workspace"))
    for candidate in (ws.get("project_dir"), ws.get("current_dir"), payload.get("cwd")):
        if isinstance(candidate, str) and os.path.isabs(candidate) and os.path.isdir(candidate):
            return candidate
    return None


def _write_pane_state(state_dir: Path, pane_id: str, target: str) -> None:
    """Persist active pane state atomically with 0700/0600 permissions."""
    state_dir.mkdir(mode=0o700, parents=True, exist_ok=True)
    for folder in (state_dir.parent.parent, state_dir.parent, state_dir):
        folder.chmod(0o700)
    tmp = state_dir / f".{pane_id}.{os.getpid()}.tmp"
    fd = os.open(str(tmp), os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    try:
        os.chmod(fd, 0o600)
        os.write(fd, target.encode("utf-8"))
    finally:
        os.close(fd)
    os.replace(tmp, state_dir / pane_id)


def sync_zellij_pane(payload: Mapping[str, object]) -> None:
    """Record the pane's active conversation and arm Zellij resurrection on change."""
    if os.environ.get("ANTIGRAVITY_AGENT") == "1":
        return
    session = os.environ.get("ZELLIJ_SESSION_NAME", "")
    pane_id = os.environ.get("ZELLIJ_PANE_ID", "")
    cid = payload.get("conversation_id")
    if (
        not isinstance(cid, str)
        or not UUID_RE.fullmatch(cid)
        or session in {"", ".", ".."}
        or not SESSION_RE.fullmatch(session)
        or not PANE_RE.fullmatch(pane_id)
    ):
        return
    cache_root = os.environ.get("XDG_CACHE_HOME") or os.path.join(os.path.expanduser("~"), ".cache")
    if not os.path.isabs(cache_root):
        return
    state_dir = Path(cache_root, "antigravity-cli", "zellij-panes", session)
    state_file = state_dir / pane_id
    target = f"active {cid}\n"
    if state_file.is_file() and state_file.read_text(encoding="utf-8") == target:
        return
    _write_pane_state(state_dir, pane_id, target)
    zellij_bin = shutil.which("zellij")
    if not zellij_bin or not os.path.isabs(zellij_bin):
        return
    shims_fish = os.path.join(os.path.expanduser("~"), ".local", "share", "mise", "shims", "fish")
    fish_bin = shims_fish if os.access(shims_fish, os.X_OK) else (shutil.which("fish") or "fish")
    argv = [zellij_bin, "action", "set-resurrect-command", "-p", f"terminal_{pane_id}"]
    if cwd := _resurrect_cwd(payload):
        argv.extend(["--cwd", cwd])
    argv.extend(["--", fish_bin, "-c", f"agy --conversation {cid}; exec fish"])
    subprocess.run(
        argv,
        stdin=subprocess.DEVNULL,
        stdout=subprocess.DEVNULL,
        stderr=subprocess.DEVNULL,
        timeout=1.0,
        check=False,
    )


def main() -> None:
    """Read bounded JSON from stdin and print the formatted statusline."""
    # Failures stay quiet and never leak input, account details, or exception locals.
    try:
        raw = sys.stdin.read(131073)
        payload = json.loads(raw) if len(raw) <= 131072 else None
    except (ValueError, RecursionError, OSError):
        payload = None
    data = record(payload)
    with suppress(OSError, subprocess.SubprocessError):
        sync_zellij_pane(data)
    color = "NO_COLOR" not in os.environ and os.environ.get("TERM") != "dumb"
    sys.stdout.write(render(data, color=color) + "\n")


if __name__ == "__main__":
    main()
