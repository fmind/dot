"""Render agy's state payload as a compact status line or plain terminal title."""

from __future__ import annotations

import json
import math
import os
import posixpath
import re
import sys
import unicodedata
from collections.abc import Mapping

ANSI = re.compile(r"\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\))")
# Ghostty supplies GoogleSansCode Nerd Font Mono, so private-use glyphs render one column wide.
SEPARATOR = " \ue0b1 "
STATES = {
    "error": ("\uf06a", "1;31"),
    "needs input": ("\uf071", "1;33"),
    "thinking": ("\uf0eb", "33"),
    "background": ("\uf017", "33"),
    "idle": ("\uf00c", "32"),
}
TITLE_GLYPHS = {"idle": "✳", "needs input": "⚠", "background": "◷", "error": "✖"}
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
    kept, used = [], 0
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


def tokens(count: float) -> str:
    """Format a token count compactly using `k` or `M` suffixes."""
    if count >= 999_500:
        return f"{count / 1_000_000:.1f}".removesuffix(".0") + "M"
    return f"{count / 1000:.0f}k" if count >= 999.5 else f"{count:.0f}"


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


def _metrics_segments(payload: Mapping[str, object]) -> tuple[Segment | None, Segment | None]:
    window = record(payload.get("context_window"))
    ctx_seg: Segment | None = None
    if (ctx := number(window.get("used_percentage"), 100)) is not None:
        # Warn early (~180k/256k on 512k windows) so long sessions compact before context bloat.
        text = f"\uf0e4 context {ctx:.0f}%"
        if size := number(window.get("context_window_size"), 10**9):
            text += f" · {tokens(size * ctx / 100)}/{tokens(size)}"
        ctx_seg = (text, "31" if ctx >= 50 else "33" if ctx >= 35 else "36", 2)

    # Report only the global Gemini weekly bucket; ignore 5-hour and 3P buckets.
    quota = next(
        (record(raw) for key, raw in record(payload.get("quota")).items() if str(key).lower() == "gemini-weekly"),
        {},
    )
    quota_seg: Segment | None = None
    frac = None if quota.get("disabled") is True else number(quota.get("remaining_fraction"), 1)
    if frac is not None:
        left = frac * 100
        # Battery glyphs run full (U+F240) to empty (U+F244).
        text = f"{chr(0xF244 - round(frac * 4))} quota {left:.0f}% left"
        if reset := number(quota.get("reset_in_seconds"), 10**8):
            text += f" ↻ {duration(reset)}"
        quota_seg = (text, "31" if left <= 5 else "33" if left <= 20 else "90", 4)
    return ctx_seg, quota_seg


def _detail_segments(payload: Mapping[str, object], tasks: float | None) -> list[Segment]:
    segs: list[Segment] = []
    model = record(payload.get("model"))
    if model_name := clean(model.get("display_name")) or clean(model.get("id")):
        segs.append((f"\uf2db {clip(model_name, 48)}", "35", 3))
    if agent_name := clean(record(payload.get("agent")).get("name")):
        segs.append((f"\uf007 {clip(agent_name, 32)}", "36", 3))
    if cycle := clean(payload.get("cycle_mode")) or clean(payload.get("execution_mode")):
        segs.append((f"\uf013 {clip(cycle, 16)}", "90", 6))
    ctx_seg, quota_seg = _metrics_segments(payload)
    if ctx_seg:
        segs.append(ctx_seg)
    raw_subs = payload.get("subagents")
    running = (
        sum(isinstance(x, dict) and x.get("status") == "running" for x in raw_subs) if isinstance(raw_subs, list) else 0
    )
    if running:
        segs.append((f"\uf0c0 {running} {'subagent' if running == 1 else 'subagents'}", "36", 1))
    if tasks:
        segs.append((f"\uf0ae {tasks:.0f} tasks", "36", 1))
    if queued := number(payload.get("pending_input_count"), 10000):
        segs.append((f"\uf086 {queued:.0f} queued", "33", 1))
    if artifacts := number(payload.get("artifact_count"), 10000):
        segs.append((f"\uf15b {artifacts:.0f} artifacts", "90", 7))
    if quota_seg:
        segs.append(quota_seg)
    if vim_mode := clean(record(payload.get("vim")).get("mode")):
        segs.append((f"\ue62b {vim_mode}", VIM_COLORS.get(vim_mode.strip("- ")[:1], "90"), 6))
    sandbox = record(payload.get("sandbox"))
    if sandbox.get("enabled") is True:
        net = sandbox.get("allow_network") is True
        segs.append((f"\uf023 sandbox{' +net' if net else ''}", "33" if net else "32", 1))
    return segs


def render(payload: Mapping[str, object], mode: str, *, color: bool = False) -> str:
    """Render an agy statusline or terminal title string from hook JSON."""
    vcs = record(payload.get("vcs"))
    branch, dirty = clean(vcs.get("branch")), vcs.get("dirty") is True
    state = "needs input" if payload.get("tool_confirmation_pending") is True else clean(payload.get("agent_state"))
    tasks = number(payload.get("task_count"), 10000)
    if state == "idle" and tasks:
        state = "background"
    state = state.replace("tool_use", "working").replace("initializing", "starting") or "starting"
    name, subdir = location(record(payload.get("workspace")), payload.get("cwd"))
    if mode == "title":
        topic = clean(payload.get("conversation_title")) or name + ("*" if dirty else "")
        return clip(f"{TITLE_GLYPHS.get(state, '◐')} {topic}{f' · {tasks:.0f} tasks' if tasks else ''}", 80)
    # ANSI slots inherit fmind/theme through Ghostty; avoid hard-coded RGB colors.
    icon, activity_color = STATES.get(state, ("\uf110", "34"))
    segments: list[Segment] = [(f"\uf07b {clip(name + subdir, 40)}{'*' if dirty and not branch else ''}", "1;34", 0)]
    if branch:
        segments.append((f"\ue0a0 {clip(branch, 20)}{'*' if dirty else ''}", "33" if dirty else "90", 5))
    segments.append((f"{icon} {state}", activity_color, 0))
    segments.extend(_detail_segments(payload, tasks))
    width = number(payload.get("terminal_width"), 10000)
    fitted = fit(segments, max(1, int(width) - 1) if width else 120)
    if not color:
        return SEPARATOR.join(text for text, _shade, _prio in fitted)
    return f"\x1b[90m{SEPARATOR}\x1b[0m".join(f"\x1b[{shade}m{text}\x1b[0m" for text, shade, _prio in fitted)


def main() -> None:
    """Read bounded JSON from stdin and write the requested statusline or title."""
    mode = sys.argv[1] if len(sys.argv) == 2 else ""
    if mode not in {"statusline", "title"}:
        sys.stderr.write("Usage: display.py statusline|title\n")
        raise SystemExit(2)
    # Display failures stay quiet and cannot leak input, account details, or exception locals.
    try:
        raw = sys.stdin.read(131073)
        payload = json.loads(raw) if len(raw) <= 131072 else None
    except (ValueError, RecursionError, OSError):
        payload = None
    color = "NO_COLOR" not in os.environ and os.environ.get("TERM") != "dumb"
    sys.stdout.write(render(record(payload), mode, color=color) + "\n")


if __name__ == "__main__":
    main()
