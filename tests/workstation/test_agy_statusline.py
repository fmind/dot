"""Check agy statusline rendering, sanitization, width fitting, and subprocess contract."""

from __future__ import annotations

import json
import os
import runpy
import subprocess
import unicodedata
from pathlib import Path
from typing import Any

import pytest

from repo_helpers import ROOT

SCRIPT = ROOT / "private_dot_gemini/private_antigravity-cli/executable_statusline.py"


@pytest.fixture(scope="module")
def statusline() -> dict[str, Any]:
    assert SCRIPT.is_file(), f"missing statusline script: {SCRIPT}"
    return runpy.run_path(str(SCRIPT))


def _state() -> dict[str, object]:
    return {
        "cwd": "/private/owner/dot",
        "vcs": {"branch": "main", "dirty": True},
        "agent_state": "working",
        "context_window": {"used_percentage": 24.3, "context_window_size": 1048576},
        "task_count": 2,
        "quota": {
            "gemini-5h": {"remaining_fraction": 0.25, "reset_in_seconds": 60},
            "gemini-weekly": {"remaining_fraction": 0.6, "reset_in_seconds": 7500},
        },
        "model": {"display_name": "Flash High"},
        "terminal_width": 140,
        "email": "private@example.test",
        "conversation_id": "private-conversation",
        "transcript_path": "/private/transcript.jsonl",
        "vim": {"mode": "-- INSERT --"},
    }


def test_minimal_statusline_renders_core_signal_and_omits_sensitive_fields(statusline: dict[str, Any]) -> None:
    render = statusline["render"]
    text = render(_state())
    assert text == (
        "\uf07b dot · \ue0a0 main* · \uf110 working · \uf2db Flash High"
        " · \uf0e4 24% · \uf242 60% ↻ 2h05m · \uf0ae 2 tasks · \ue62b INSERT"
    )
    for secret in ("private", "example.test", "transcript", "conversation"):
        assert secret not in text


@pytest.mark.parametrize("width", [1, 2, 20, 40])
def test_narrow_rendering_fits_terminal_columns(statusline: dict[str, Any], width: int) -> None:
    payload = _state()
    payload.update(terminal_width=width, cwd="/some/界界界")
    text = statusline["render"](payload)
    measured = sum(2 if c == "界" else 1 for c in text)
    assert measured <= max(1, width - 1)


@pytest.mark.parametrize(
    ("text", "width", "expected"),
    [
        ("feature/very-long-branch-name", 20, "feature/very-long-b…"),
        ("abcdefghij", 5, "abcd…"),
        ("日本語テキスト", 5, "日本…"),
        ("abc", 1, "…"),
        ("abc", 0, ""),
        ("fits", 4, "fits"),
    ],
)
def test_clip_keeps_prefix_within_columns(statusline: dict[str, Any], text: str, width: int, expected: str) -> None:
    assert statusline["clip"](text, width) == expected


def test_untrusted_strings_cannot_emit_terminal_controls(statusline: dict[str, Any]) -> None:
    payload = _state()
    payload.update(
        cwd="/" + "long/" * 100 + "dot",
        vcs={"branch": "\x1b]52;c;private\x07main\n\x1b[31m", "dirty": True},
        model={"display_name": "Flash\x1b[0m\u202e\x07"},
    )
    text = statusline["render"](payload)
    assert text.startswith("\uf07b dot · \ue0a0 main*")
    assert "private" not in text
    assert all(c.isprintable() or unicodedata.category(c) == "Co" for c in text)


@pytest.mark.parametrize("bad", [None, True, "20", -1, float("nan"), float("inf"), 10**1000])
def test_invalid_metrics_are_omitted(statusline: dict[str, Any], bad: object) -> None:
    payload = {
        "context_window": {
            "used_percentage": bad,
            "total_input_tokens": bad,
            "total_output_tokens": bad,
        },
        "cost": {"total_usd": bad},
        "quota": {"gemini-weekly": {"remaining_fraction": bad}},
    }
    assert statusline["render"](payload) == "\uf07b agy · \uf110 starting"


@pytest.mark.parametrize(
    "raw",
    ["{", "[]", "null", '{"email":"private@example.test"}', " " * 131073],
    ids=["malformed", "array", "null", "private", "oversized"],
)
def test_executable_handles_invalid_or_oversized_input_quietly(raw: str) -> None:
    assert SCRIPT.is_file()
    result = subprocess.run(
        [str(SCRIPT)],
        input=raw,
        env={**os.environ, "NO_COLOR": "1"},
        capture_output=True,
        text=True,
        check=False,
        timeout=30,
    )
    assert result.returncode == 0
    assert result.stdout == "\uf07b agy · \uf110 starting\n"
    assert result.stderr == ""


@pytest.mark.parametrize("environment", [{"NO_COLOR": "1"}, {"TERM": "dumb"}])
def test_plain_terminal_overrides_disable_ansi(environment: dict[str, str]) -> None:
    assert SCRIPT.is_file()
    result = subprocess.run(
        [str(SCRIPT)],
        input=json.dumps(_state()),
        env={**os.environ, **environment},
        capture_output=True,
        text=True,
        check=True,
        timeout=30,
    )
    assert "\x1b" not in result.stdout
    assert "dot" in result.stdout


def test_colors_are_owned_by_renderer(statusline: dict[str, Any]) -> None:
    payload = _state()
    payload.update(model={"display_name": "Gemini 4 Neon (High)\x1b]52;c;private\x07"}, pending_input_count=1)
    colored = statusline["render"](payload, color=True)
    assert statusline["ANSI"].sub("", colored) == statusline["render"](payload)
    assert "\x1b[1;34m\uf07b dot\x1b[0m" in colored
    assert "\x1b[90m · \x1b[0m" in colored
    assert "Gemini 4 Neon (High)" in colored
    assert "1 queued" in colored
    assert "private" not in colored


def test_location_alerts_and_sandbox_details(statusline: dict[str, Any]) -> None:
    render = statusline["render"]
    payload = _state()
    payload.update(
        workspace={"project_dir": "/private/owner/dot/", "current_dir": "/private/owner/dot/skills/agy/"},
        subagents=[{"status": "running"}, {"status": "done"}],
        task_count=1,
        sandbox={"enabled": True, "allow_network": True},
        terminal_width=400,
    )
    text = render(payload)
    assert text.startswith("\uf07b dot/skills/agy ·")
    assert "\uf0c0 1 agent" in text
    assert "\uf0ae 1 task" in text
    assert "\uf023 sandbox +net" in text

    for current in ("/elsewhere", "/private/owner/dot-other", "/private/owner/dot/x/../../other"):
        payload.update(workspace={"project_dir": "/private/owner/dot", "current_dir": current})
        assert render(payload).startswith("\uf07b dot ·")


def test_activity_states_map_idle_background_and_confirmation(statusline: dict[str, Any]) -> None:
    render = statusline["render"]
    assert "\uf00c idle" in render({"agent_state": "idle"})
    assert "\uf017 background" in render({"agent_state": "idle", "task_count": 1})
    assert "\uf071 needs input" in render({"agent_state": "working", "tool_confirmation_pending": True})
    assert "\uf110 working" in render({"agent_state": "tool_use"})
    assert "\uf06a error" in render({"agent_state": "error"})


@pytest.mark.parametrize(("percent", "shade"), [(34.9, "36"), (35.0, "33"), (49.9, "33"), (50.0, "31")])
def test_context_warning_shades_alert_early(statusline: dict[str, Any], percent: float, shade: str) -> None:
    payload = _state()
    payload.update(context_window={"used_percentage": percent}, terminal_width=400)
    assert f"\x1b[{shade}m\uf0e4 {percent:.0f}%\x1b[0m" in statusline["render"](payload, color=True)


@pytest.mark.parametrize(
    ("mode", "shown", "shade"),
    [
        ("NORMAL", "NORMAL", "34"),
        ("-- INSERT --", "INSERT", "32"),
        ("-- V-LINE --", "V-LINE", "35"),
        ("REPLACE", "REPLACE", "90"),
    ],
)
def test_vim_modes_strip_markers_and_share_family_colors(
    statusline: dict[str, Any], mode: str, shown: str, shade: str
) -> None:
    payload = _state()
    payload.update(vim={"mode": mode}, terminal_width=400)
    assert f"\x1b[{shade}m\ue62b {shown}\x1b[0m" in statusline["render"](payload, color=True)


@pytest.mark.parametrize(
    ("seconds", "expected"), [(1, "1m"), (3599, "1h00m"), (7500, "2h05m"), (90_000, "1d1h"), (86_400 * 6, "6d0h")]
)
def test_reset_durations_round_up(statusline: dict[str, Any], seconds: float, expected: str) -> None:
    assert statusline["duration"](seconds) == expected


def test_quota_reports_only_enabled_gemini_weekly_bucket(statusline: dict[str, Any]) -> None:
    render = statusline["render"]
    payload = _state()
    payload.update(
        quota={
            "3p-5h": {"remaining_fraction": 0.05, "reset_in_seconds": 16_000},
            "3p-weekly": {"remaining_fraction": 0.0, "reset_in_seconds": 213_000},
            "gemini-5h": {"remaining_fraction": 0.15, "reset_in_seconds": 7_500},
            "gemini-weekly": {"remaining_fraction": 0.62, "reset_in_seconds": 480_000},
        },
        terminal_width=200,
    )
    assert "\uf242 62% ↻ 5d13h" in render(payload)

    payload.update(quota={"Gemini-Weekly": {"remaining_fraction": 0.0, "reset_in_seconds": 213_000}})
    assert "\x1b[31m\uf244 0% ↻ 2d11h\x1b[0m" in render(payload, color=True)

    payload.update(quota={"gemini-weekly": {"remaining_fraction": 0.18, "reset_in_seconds": 3600}})
    assert "\x1b[33m\uf243 18% ↻ 1h00m\x1b[0m" in render(payload, color=True)

    payload.update(
        quota={
            "gemini-5h": {"remaining_fraction": 0.4, "reset_in_seconds": 7_500},
            "gemini-weekly": {"remaining_fraction": 0.62, "reset_in_seconds": 480_000, "disabled": True},
        }
    )
    assert "62%" not in render(payload)
    assert "40%" not in render(payload)


@pytest.mark.parametrize(
    ("count", "expected"),
    [
        (850, "850"),
        (1_234, "1.2k"),
        (99_949, "99.9k"),
        (99_950, "100k"),
        (149_318, "149k"),
        (999_499, "999k"),
        (999_500, "1.00M"),
        (3_540_000, "3.54M"),
        (9_995_000, "10.0M"),
    ],
)
def test_compact_formats_token_counts_without_rounding_glitches(
    statusline: dict[str, Any], count: float, expected: str
) -> None:
    assert statusline["compact"](count) == expected


def test_usage_segments_render_session_tokens_and_cost(statusline: dict[str, Any]) -> None:
    render = statusline["render"]
    payload = _state()
    payload.update(
        context_window={
            "used_percentage": 24.3,
            "total_input_tokens": 88_244,
            "total_output_tokens": 61_074,
        },
        cost={"total_usd": 0.4213, "subagent_usd": 0.0, "estimated": False},
        terminal_width=200,
    )
    text = render(payload)
    assert "\uf0e4 24% · \uf201 149k tok · $0.42 · \uf242 60%" in text

    payload.update(cost={"total_usd": 0.004, "estimated": True})
    assert "· ~<$0.01 ·" in render(payload)

    payload.update(
        context_window={"used_percentage": 24.3, "total_input_tokens": 0, "total_output_tokens": 0},
        cost={"total_usd": 0},
    )
    text = render(payload)
    assert "tok" not in text
    assert "$" not in text


@pytest.mark.parametrize(("usd", "shade"), [(0.42, "90"), (4.99, "90"), (5.0, "33"), (19.99, "33"), (20.0, "31")])
def test_cost_warning_shades_escalate_with_session_spend(statusline: dict[str, Any], usd: float, shade: str) -> None:
    payload = _state()
    payload.update(cost={"total_usd": usd}, terminal_width=200)
    assert f"\x1b[{shade}m${usd:.2f}\x1b[0m" in statusline["render"](payload, color=True)


def test_statusline_tracks_zellij_pane_conversation_and_debounces_resurrect(tmp_path: Path) -> None:
    bin_dir = tmp_path / "bin"
    shims_dir = tmp_path / ".local/share/mise/shims"
    cache_dir = tmp_path / "cache"
    ws_dir = tmp_path / "ws"
    for directory in (bin_dir, shims_dir, cache_dir, ws_dir):
        directory.mkdir(parents=True)
    calls_log = tmp_path / "zellij.log"
    fake_zellij = bin_dir / "zellij"
    fake_zellij.write_text('#!/bin/sh\nprintf \'%s\\n\' "$*" >> "$TEST_ZELLIJ_LOG"\n', encoding="utf-8")
    fake_zellij.chmod(0o755)
    fake_fish = shims_dir / "fish"
    fake_fish.write_text("#!/bin/sh\nexit 0\n", encoding="utf-8")
    fake_fish.chmod(0o755)

    clean_env = {k: v for k, v in os.environ.items() if not k.startswith("ANTIGRAVITY_") and not k.startswith("ZELLIJ")}
    env = {
        **clean_env,
        "HOME": str(tmp_path),
        "XDG_CACHE_HOME": str(cache_dir),
        "PATH": f"{bin_dir}:/usr/bin:/bin",
        "NO_COLOR": "1",
        "TEST_ZELLIJ_LOG": str(calls_log),
        "ZELLIJ_SESSION_NAME": "demo",
        "ZELLIJ_PANE_ID": "3",
    }
    cid = "bfb43f61-3564-4967-a419-ffeec53fdc0f"
    payload = {**_state(), "conversation_id": cid, "workspace": {"project_dir": str(ws_dir)}}

    result = subprocess.run(
        [str(SCRIPT)],
        input=json.dumps(payload),
        env=env,
        capture_output=True,
        text=True,
        check=True,
        timeout=30,
    )
    assert "bfb43f61" not in result.stdout

    state_file = cache_dir / "antigravity-cli/zellij-panes/demo/3"
    assert state_file.is_file()
    assert state_file.read_text(encoding="utf-8") == f"active {cid}\n"
    assert (state_file.stat().st_mode & 0o777) == 0o600
    assert (state_file.parent.stat().st_mode & 0o777) == 0o700
    assert calls_log.read_text(encoding="utf-8").splitlines() == [
        f"action set-resurrect-command -p terminal_3 --cwd {ws_dir} -- {fake_fish} -c agy --conversation {cid}; exec fish"
    ]

    subprocess.run(
        [str(SCRIPT)],
        input=json.dumps(payload),
        env=env,
        capture_output=True,
        text=True,
        check=True,
        timeout=30,
    )
    assert len(calls_log.read_text(encoding="utf-8").splitlines()) == 1

    state_file.write_text(f"idle {cid}\n", encoding="utf-8")
    subprocess.run(
        [str(SCRIPT)],
        input=json.dumps(payload),
        env=env,
        capture_output=True,
        text=True,
        check=True,
        timeout=30,
    )
    assert len(calls_log.read_text(encoding="utf-8").splitlines()) == 2
    assert state_file.read_text(encoding="utf-8") == f"active {cid}\n"

    for bad_env in (
        {**env, "ANTIGRAVITY_AGENT": "1", "ZELLIJ_PANE_ID": "9"},
        {**env, "ZELLIJ_SESSION_NAME": "../evil", "ZELLIJ_PANE_ID": "9"},
    ):
        subprocess.run(
            [str(SCRIPT)],
            input=json.dumps(payload),
            env=bad_env,
            capture_output=True,
            text=True,
            check=True,
            timeout=30,
        )
    assert len(calls_log.read_text(encoding="utf-8").splitlines()) == 2
    assert not (cache_dir / "antigravity-cli/zellij-panes/demo/9").exists()
