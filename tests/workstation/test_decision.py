"""Unit and contract tests for `decision` (`fmind_dot.decision`)."""

from __future__ import annotations

import base64
import io
import json
import os
import shutil
import subprocess
import sys
import types
from pathlib import Path
from typing import Any

import pytest

from fmind_dot.decision import (
    FISH_COMPLETION,
    OperationalError,
    ResolvedRequest,
    UsageError,
    _call_decisions_api,
    _classify_api_error,
    _read_active_gcloud_project,
    build_parser,
    format_text_output,
    main,
    resolve_project,
)
from repo_helpers import ROOT


class FakeStdin(io.StringIO):
    def __init__(self, text: str = "", *, tty: bool = False) -> None:
        super().__init__(text)
        self._tty = tty

    def isatty(self) -> bool:
        return self._tty


class FakeStdout(io.StringIO):
    def __init__(self, *, tty: bool = False) -> None:
        super().__init__()
        self._tty = tty

    def isatty(self) -> bool:
        return self._tty


class BrokenPipeStdout(io.StringIO):
    def write(self, _s: str) -> int:
        raise BrokenPipeError("broken pipe")


def _stub_response(
    request: Any,
    answers: dict[str, Any] | None = None,
    *,
    prompt_feedback: dict[str, Any] | None = None,
    usage: dict[str, Any] | None = None,
) -> dict[str, Any]:
    return {
        "schema": "fmind.decision/v1",
        "model": request.model,
        "project": request.project,
        "location": request.location,
        "answers": answers if answers is not None else {"q1": {"type": "noul", "noul": 0.92, "confidence": 0.88}},
        "prompt_feedback": prompt_feedback,
        "usage": usage if usage is not None else {"total_input_tokens": 42, "total_cached_tokens": 0},
    }


def test_help_and_version_have_no_side_effects(capsys: pytest.CaptureFixture[str]) -> None:
    def boom() -> str:
        raise AssertionError("gcloud should not be called")

    def boom_api(_req: Any) -> dict[str, Any]:
        raise AssertionError("API should not be called")

    assert main(["--version"], env={}, gcloud_project_fn=boom, call_fn=boom_api) == 0
    captured = capsys.readouterr()
    assert captured.out.startswith("decision ")
    assert captured.err == ""

    assert main(["--help"], env={}, gcloud_project_fn=boom, call_fn=boom_api) == 0
    captured = capsys.readouterr()
    assert "DECISION_MODEL_PROJECT" in captured.out
    assert "--yes-no" in captured.out
    assert "--request" in captured.out
    assert captured.err == ""

    out = FakeStdout()
    err = io.StringIO()
    assert main(["--completion", "fish"], stdout=out, stderr=err, env={}, gcloud_project_fn=boom, call_fn=boom_api) == 0
    script = out.getvalue()
    assert err.getvalue() == ""
    assert "complete -c decision" in script
    for flag in ("request", "questions", "yes-no", "choice", "score", "mime-type", "project", "model", "text"):
        assert f"-l {flag}" in script
    fish_bin = shutil.which("fish")
    if fish_bin is not None:
        check = subprocess.run(
            [fish_bin, "--no-config", "--no-execute"],
            input=script,
            capture_output=True,
            text=True,
            timeout=10,
            check=False,
        )
        assert check.returncode == 0, check.stderr


def test_project_resolution_precedence() -> None:
    assert (
        resolve_project(
            "cli-project-123",
            spec_project="spec-project-123",
            env={"DECISION_MODEL_PROJECT": "env-project-123"},
            gcloud_project_fn=lambda: "gcloud-project-123",
        )
        == "cli-project-123"
    )
    assert (
        resolve_project(
            None,
            spec_project="spec-project-123",
            env={"DECISION_MODEL_PROJECT": "env-project-123"},
            gcloud_project_fn=lambda: "gcloud-project-123",
        )
        == "env-project-123"
    )
    assert (
        resolve_project(
            None,
            spec_project="spec-project-123",
            env={},
            gcloud_project_fn=lambda: "gcloud-project-123",
        )
        == "gcloud-project-123"
    )
    assert (
        resolve_project(
            None,
            spec_project="spec-project-123",
            env={},
            gcloud_project_fn=lambda: None,
        )
        == "spec-project-123"
    )
    assert resolve_project(None, env={}, gcloud_project_fn=lambda: "gcloud-project-123") == "gcloud-project-123"


def test_project_resolution_fails_closed_when_unset_or_invalid() -> None:
    with pytest.raises(OperationalError, match="No GCP project configured"):
        resolve_project(None, env={}, gcloud_project_fn=lambda: None)

    with pytest.raises(OperationalError, match="No GCP project configured"):
        resolve_project(None, env={}, gcloud_project_fn=lambda: "(unset)")

    with pytest.raises(OperationalError, match="invalid GCP project ID"):
        resolve_project("INVALID_PROJECT!", env={}, gcloud_project_fn=lambda: None)

    with pytest.raises(OperationalError, match="empty"):
        resolve_project(None, env={"DECISION_MODEL_PROJECT": "   "}, gcloud_project_fn=lambda: "gcloud-project-123")


def test_gcloud_probe_uses_devnull_stdin(monkeypatch: pytest.MonkeyPatch) -> None:
    recorded: dict[str, Any] = {}

    def fake_run(cmd: list[str], **kwargs: Any) -> subprocess.CompletedProcess[str]:
        recorded["cmd"] = cmd
        recorded["kwargs"] = kwargs
        return subprocess.CompletedProcess(cmd, 0, stdout="active-proj-123\n", stderr="")

    monkeypatch.setattr(shutil, "which", lambda _name: "/usr/bin/gcloud")
    monkeypatch.setattr(subprocess, "run", fake_run)
    assert _read_active_gcloud_project() == "active-proj-123"
    assert recorded["kwargs"]["stdin"] is subprocess.DEVNULL


def test_inline_questions_from_stdin_and_json_compact_vs_tty() -> None:
    seen: list[Any] = []

    def fake_call(req: Any) -> dict[str, Any]:
        seen.append(req)
        return _stub_response(
            req,
            answers={
                "damaged": {"type": "noul", "noul": 0.96, "confidence": 0.94},
                "q1": {"type": "noul", "noul": 0.12, "confidence": 0.80},
                "queue": {
                    "type": "choice",
                    "choice": "replacements",
                    "confidence": 0.95,
                    "probabilities": {"billing": 0.03, "replacements": 0.95, "general": 0.02},
                },
                "urgency": {
                    "type": "score",
                    "score": 1.8,
                    "confidence": 0.85,
                    "legend": {"0": "Low", "1": "Medium", "2": "High"},
                    "probabilities": {"0": 0.05, "1": 0.15, "2": 0.80},
                },
            },
        )

    out = FakeStdout(tty=False)
    err = io.StringIO()
    rc = main(
        [
            "--yes-no",
            "damaged=Did the mug arrive broken?",
            "--yes-no",
            "Does x = 1 in this message?",
            "--choice",
            "queue=Pick support queue::billing=Payment issues|replacements=Broken items|general",
            "--score",
            "urgency=Rate urgency::Low|Medium|High",
            "--verbose",
        ],
        stdin=FakeStdin("The mug arrived cracked."),
        stdout=out,
        stderr=err,
        env={"DECISION_MODEL_PROJECT": "demo-project-123"},
        call_fn=fake_call,
    )
    assert rc == 0
    assert len(seen) == 1
    req = seen[0]
    assert req.project == "demo-project-123"
    assert req.model == "gemini-decision-1"
    assert req.location == "global"
    assert req.decision_input == "The mug arrived cracked."
    assert req.questions == {
        "damaged": {"type": "noul", "instructions": "Did the mug arrive broken?"},
        "q1": {"type": "noul", "instructions": "Does x = 1 in this message?"},
        "queue": {
            "type": "choice",
            "instructions": "Pick support queue",
            "criteria": {"billing": "Payment issues", "replacements": "Broken items", "general": ""},
        },
        "urgency": {
            "type": "score",
            "instructions": "Rate urgency",
            "criteria": ["Low", "Medium", "High"],
        },
    }
    raw = out.getvalue()
    assert raw.count("\n") == 1
    parsed = json.loads(raw)
    assert parsed["schema"] == "fmind.decision/v1"
    assert parsed["answers"]["queue"]["choice"] == "replacements"
    assert "decision: model=gemini-decision-1 project=demo-project-123" in err.getvalue()
    assert "cracked" not in err.getvalue()

    tty_out = FakeStdout(tty=True)
    rc_tty = main(
        ["--yes-no", "damaged=Damaged?"],
        stdin=FakeStdin("Cracked mug."),
        stdout=tty_out,
        stderr=io.StringIO(),
        env={"DECISION_MODEL_PROJECT": "demo-project-123"},
        call_fn=fake_call,
    )
    assert rc_tty == 0
    assert "\n  " in tty_out.getvalue()


def test_text_output_formatting() -> None:
    payload = {
        "schema": "fmind.decision/v1",
        "model": "gemini-decision-1",
        "project": "demo-project-123",
        "location": "global",
        "answers": {
            "damaged": {"type": "noul", "noul": 0.96, "confidence": 0.94},
            "refund": {"type": "noul", "noul": 0.15, "confidence": 0.72},
            "queue": {
                "type": "choice",
                "choice": "replacements",
                "confidence": 0.95,
                "probabilities": {"replacements": 0.95, "billing": 0.05},
            },
            "urgency": {"type": "score", "score": 1.85, "confidence": 0.88},
        },
        "prompt_feedback": {"block_reason": "SAFETY"},
        "usage": {"total_input_tokens": 120, "total_cached_tokens": 30},
    }
    rendered = format_text_output(payload)
    assert "damaged: yes (0.96) (confidence 0.94)" in rendered
    assert "refund: no (0.15) (confidence 0.72)" in rendered
    assert "queue: replacements (0.95) (confidence 0.95)" in rendered
    assert "urgency: score 1.85 (confidence 0.88)" in rendered
    assert "prompt_feedback: SAFETY" in rendered
    assert "tokens: 120 input, cached 30" in rendered


def test_multimodal_files_bracketed_paths_and_mime_override(tmp_path: Path) -> None:
    note = tmp_path / "note [draft].md"
    note.write_text("Invoice total: 100 EUR\n", encoding="utf-8")
    pdf = tmp_path / "invoice.pdf"
    pdf_bytes = b"%PDF-1.7\n1 0 obj\n<<>>\nendobj\n"
    pdf.write_bytes(pdf_bytes)
    png = tmp_path / "receipt"
    png_bytes = b"\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"
    png.write_bytes(png_bytes)
    raw_blob = tmp_path / "scan.raw"
    raw_blob.write_bytes(b"\x01\x02\x03\x04")

    seen: list[Any] = []

    def fake_call(req: Any) -> dict[str, Any]:
        seen.append(req)
        return _stub_response(req)

    rc = main(
        ["--yes-no", "valid=Matches receipt?", str(note), str(pdf), str(png)],
        stdin=FakeStdin("", tty=True),
        stdout=FakeStdout(),
        stderr=io.StringIO(),
        env={"DECISION_MODEL_PROJECT": "demo-project-123"},
        call_fn=fake_call,
    )
    assert rc == 0
    blocks = seen[0].decision_input
    assert isinstance(blocks, list)
    assert blocks[0] == {"type": "text", "text": "Invoice total: 100 EUR\n"}
    assert blocks[1] == {
        "type": "document",
        "mime_type": "application/pdf",
        "data": base64.b64encode(pdf_bytes).decode("ascii"),
    }
    assert blocks[2] == {
        "type": "image",
        "mime_type": "image/png",
        "data": base64.b64encode(png_bytes).decode("ascii"),
    }

    rc_override = main(
        ["--yes-no", "valid=Readable?", "--mime-type", "image/png", str(raw_blob)],
        stdin=FakeStdin("", tty=True),
        stdout=FakeStdout(),
        stderr=io.StringIO(),
        env={"DECISION_MODEL_PROJECT": "demo-project-123"},
        call_fn=fake_call,
    )
    assert rc_override == 0
    assert seen[1].decision_input == [
        {"type": "image", "mime_type": "image/png", "data": base64.b64encode(b"\x01\x02\x03\x04").decode("ascii")}
    ]


def test_mime_detection_covers_overrides_stdlib_and_magic_bytes() -> None:
    from fmind_dot.decision.inputs import _detect_mime_type as detect

    expected = {
        "clip.3gp": ("video", "video/3gpp"),
        "sound.aiff": ("audio", "audio/aiff"),
        "clip.avi": ("video", "video/avi"),
        "tmpl.dotx": ("document", "application/vnd.openxmlformats-officedocument.wordprocessingml.template"),
        "track.flac": ("audio", "audio/flac"),
        "clip.flv": ("video", "video/x-flv"),
        "photo.heic": ("image", "image/heic"),
        "voice.m4a": ("audio", "audio/m4a"),
        "note.md": ("text", "text/markdown"),
        "clip.mov": ("video", "video/mov"),
        "song.mp3": ("audio", "audio/mp3"),
        "clip.mpg": ("video", "video/mpg"),
        "voice.opus": ("audio", "audio/opus"),
        "cfg.toml": ("text", "application/toml"),
        "clip.wav": ("audio", "audio/wav"),
        "photo.webp": ("image", "image/webp"),
        "cfg.yaml": ("text", "application/yaml"),
    }
    for filename, want in expected.items():
        assert detect(Path(filename), b"placeholder", None) == want, filename
    assert detect(Path("blob.bin"), b"RIFF\x00\x00\x00\x00WEBP", None) == ("image", "image/webp")
    assert detect(Path("blob.bin"), b"\x00\x00\x00\x18ftypheic", None) == ("image", "image/heic")
    assert detect(Path("blob.bin"), b"\x00\x00\x00\x18ftypisom", None) == ("video", "video/mp4")
    assert detect(Path("blob.bin"), b"ID3\x04\x00", None) == ("audio", "audio/mp3")
    assert detect(Path("blob.bin"), b"\xff\xfb\x90\x00", None) == ("audio", "audio/mp3")
    for bad_magic in (b"\xff\xfeA\x00", b"\xff\xf1\x50\x80", b"\xff\xff\x00\x00"):
        with pytest.raises(UsageError, match="unrecognized binary"):
            detect(Path("blob.bin"), bad_magic, None)


def test_request_yaml_spec_and_questions_file(tmp_path: Path) -> None:
    doc = tmp_path / "policy.txt"
    doc.write_text("Customer requested deletion under GDPR.\n", encoding="utf-8")
    spec = tmp_path / "spec.yaml"
    spec.write_text(
        "project: spec-project-123\n"
        "model: gemini-decision-1\n"
        "input_file: policy.txt\n"
        "questions:\n"
        "  gdpr:\n"
        "    type: yes_no\n"
        "    instructions: Is this a GDPR request?\n"
        "    criteria:\n"
        "      true_description: Explicitly invokes GDPR or data erasure.\n"
        "      false_description: General inquiry.\n",
        encoding="utf-8",
    )

    seen: list[Any] = []

    def fake_call(req: Any) -> dict[str, Any]:
        seen.append(req)
        return _stub_response(req)

    out = FakeStdout()
    err = io.StringIO()
    rc = main(
        ["--request", str(spec), "--text"],
        stdin=FakeStdin("", tty=True),
        stdout=out,
        stderr=err,
        env={"DECISION_MODEL_PROJECT": "env-project-123"},
        call_fn=fake_call,
    )
    assert rc == 0, err.getvalue()
    # DECISION_MODEL_PROJECT takes precedence over untrusted request.project; request.project works when unset.
    assert seen[0].project == "env-project-123"
    assert seen[0].decision_input == "Customer requested deletion under GDPR.\n"
    assert seen[0].questions["gdpr"]["type"] == "noul"
    assert "q1: yes" in out.getvalue()

    rc_spec_proj = main(
        ["--request", str(spec), "--text"],
        stdin=FakeStdin("", tty=True),
        stdout=FakeStdout(),
        stderr=io.StringIO(),
        env={},
        gcloud_project_fn=lambda: None,
        call_fn=fake_call,
    )
    assert rc_spec_proj == 0
    assert seen[1].project == "spec-project-123"

    qfile = tmp_path / "rubric.json"
    qfile.write_text(
        json.dumps({"questions": {"ok": {"type": "noul", "instructions": "Valid?"}}}),
        encoding="utf-8",
    )
    out2 = FakeStdout()
    rc2 = main(
        ["--questions", str(qfile), str(doc)],
        stdin=FakeStdin("", tty=True),
        stdout=out2,
        stderr=io.StringIO(),
        env={"DECISION_MODEL_PROJECT": "env-project-123"},
        call_fn=fake_call,
    )
    assert rc2 == 0
    assert list(seen[2].questions) == ["ok"]


def test_usage_errors_exit_2(tmp_path: Path) -> None:
    sample = tmp_path / "a.txt"
    sample.write_text("hello", encoding="utf-8")
    unknown_bin = tmp_path / "blob.bin"
    unknown_bin.write_bytes(b"\x00\x01\x02\x03\xff\xfe")
    req_inline = tmp_path / "inline.yaml"
    req_inline.write_text(
        "input: hello\nquestions:\n  q1:\n    type: noul\n    instructions: Ok?\n",
        encoding="utf-8",
    )
    req_bad_key = tmp_path / "badkey.yaml"
    req_bad_key.write_text(
        "input: hello\nquestions:\n  1:\n    type: noul\n    instructions: Ok?\n",
        encoding="utf-8",
    )
    req_deep = tmp_path / "deep.yaml"
    req_deep.write_text("a: " + "[" * 1500 + "]" * 1500, encoding="utf-8")
    req_unknown = tmp_path / "unknown.yaml"
    req_unknown.write_text(
        "input: hello\nprojects: typo-proj\nquestions:\n  q1:\n    type: noul\n    instructions: Ok?\n",
        encoding="utf-8",
    )
    req_unknown_q = tmp_path / "unknown_q.yaml"
    req_unknown_q.write_text(
        "input: hello\nquestions:\n  q1:\n    type: noul\n    instructions: Ok?\n    extra: 1\n",
        encoding="utf-8",
    )
    req_bad_loc = tmp_path / "bad_loc.yaml"
    req_bad_loc.write_text(
        "input: hello\nlocation: attacker.example/collect\nquestions:\n  q1:\n    type: noul\n    instructions: Ok?\n",
        encoding="utf-8",
    )

    cases: list[tuple[list[str], FakeStdin, str]] = [
        ([str(sample)], FakeStdin("", tty=True), "at least one question"),
        (["--yes-no", "Ok?"], FakeStdin("", tty=True), "no input provided"),
        (["--yes-no", "damaged=", str(sample)], FakeStdin("", tty=True), "instructions cannot be empty"),
        (["--choice", "missing separator", str(sample)], FakeStdin("", tty=True), "expected"),
        (["--choice", "q=Pick::onlyone", str(sample)], FakeStdin("", tty=True), "at least 2 option"),
        (["--score", "q=Rate::onlyone", str(sample)], FakeStdin("", tty=True), "at least 2 ordered levels"),
        (["--yes-no", "dup=A?", "--yes-no", "dup=B?", str(sample)], FakeStdin("", tty=True), "duplicate question"),
        (["--request", str(req_inline), "--yes-no", "A?"], FakeStdin("", tty=True), "cannot be combined"),
        (["--request", str(req_inline), "--mime-type", "text/plain"], FakeStdin("", tty=True), "--mime-type"),
        (["--request", str(req_inline), "--model", ""], FakeStdin("", tty=True), "--model cannot be empty"),
        (["--request", str(req_inline), "--location", "   "], FakeStdin("", tty=True), "--location cannot be empty"),
        (["--yes-no", "A?", "--model", "", str(sample)], FakeStdin("", tty=True), "--model cannot be empty"),
        (["--yes-no", "A?", "--location", "  ", str(sample)], FakeStdin("", tty=True), "--location cannot be empty"),
        (
            ["--yes-no", "A?", "--location", "attacker.example/collect", str(sample)],
            FakeStdin("", tty=True),
            "invalid value",
        ),
        (
            ["--yes-no", "A?", "--model", "../evil/model", str(sample)],
            FakeStdin("", tty=True),
            "invalid value",
        ),
        (["--request", str(req_bad_key)], FakeStdin("", tty=True), "non-empty string"),
        (["--request", str(req_deep)], FakeStdin("", tty=True), "invalid JSON/YAML"),
        (["--request", str(req_unknown)], FakeStdin("", tty=True), "unknown keys projects"),
        (["--request", str(req_unknown_q)], FakeStdin("", tty=True), "unknown keys extra"),
        (["--request", str(req_bad_loc)], FakeStdin("", tty=True), "invalid value"),
        (["--mime-type", "text/plain", str(sample), str(sample), "--yes-no", "A?"], FakeStdin("", tty=True), "single"),
        (["--questions", "-", "--yes-no", "A?"], FakeStdin("{}", tty=False), "both --questions and input"),
        (["--yes-no", "A?", str(unknown_bin)], FakeStdin("", tty=True), "unrecognized binary"),
        (["--yes-no", "A?", str(tmp_path / "missing.txt")], FakeStdin("", tty=True), "cannot read input file"),
    ]
    for argv, fake_in, expected in cases:
        err = io.StringIO()
        rc = main(
            argv,
            stdin=fake_in,
            stdout=FakeStdout(),
            stderr=err,
            env={"DECISION_MODEL_PROJECT": "demo-project-123"},
            call_fn=lambda req: _stub_response(req),
        )
        assert rc == 2, f"argv={argv} err={err.getvalue()!r}"
        assert expected in err.getvalue(), f"argv={argv} err={err.getvalue()!r}"


def test_inline_size_limits_single_multi_and_request_input_list(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    from fmind_dot.decision import inputs as decision_inputs

    monkeypatch.setattr(decision_inputs, "MAX_INLINE_BYTES", 200)
    big = tmp_path / "big.txt"
    big.write_text("x" * 210, encoding="utf-8")
    p1 = tmp_path / "p1.txt"
    p1.write_text("a" * 120, encoding="utf-8")
    p2 = tmp_path / "p2.txt"
    p2.write_text("b" * 120, encoding="utf-8")
    spec = tmp_path / "list.yaml"
    spec.write_text(
        "input:\n  - file: p1.txt\n  - file: p2.txt\nquestions:\n  q1:\n    type: noul\n    instructions: Ok?\n",
        encoding="utf-8",
    )

    for argv in [
        ["--yes-no", "Ok?", str(big)],
        ["--yes-no", "Ok?", str(p1), str(p2)],
        ["--request", str(spec)],
    ]:
        err = io.StringIO()
        rc = main(
            argv,
            stdin=FakeStdin("", tty=True),
            stdout=FakeStdout(),
            stderr=err,
            env={"DECISION_MODEL_PROJECT": "demo-project-123"},
            call_fn=lambda req: _stub_response(req),
        )
        assert rc == 2, f"argv={argv} err={err.getvalue()!r}"
        assert "inline limit" in err.getvalue()


def test_operational_exit_codes_interrupt_and_broken_pipe(monkeypatch: pytest.MonkeyPatch) -> None:
    def raise_op(_req: Any) -> dict[str, Any]:
        raise OperationalError("API disabled")

    def raise_unexpected(_req: Any) -> dict[str, Any]:
        raise RuntimeError("raw secret=DO_NOT_LEAK")

    def raise_interrupt(_req: Any) -> dict[str, Any]:
        raise KeyboardInterrupt

    out1, err1 = FakeStdout(), io.StringIO()
    assert (
        main(
            ["--yes-no", "Ok?"],
            stdin=FakeStdin("hi"),
            stdout=out1,
            stderr=err1,
            env={"DECISION_MODEL_PROJECT": "demo-project-123"},
            call_fn=raise_op,
        )
        == 1
    )
    assert out1.getvalue() == ""
    assert "API disabled" in err1.getvalue()

    out2, err2 = FakeStdout(), io.StringIO()
    assert (
        main(
            ["--yes-no", "Ok?"],
            stdin=FakeStdin("hi"),
            stdout=out2,
            stderr=err2,
            env={"DECISION_MODEL_PROJECT": "demo-project-123"},
            call_fn=raise_unexpected,
        )
        == 1
    )
    assert out2.getvalue() == ""
    assert "DO_NOT_LEAK" not in err2.getvalue()

    assert (
        main(
            ["--yes-no", "Ok?"],
            stdin=FakeStdin("hi"),
            stdout=FakeStdout(),
            stderr=io.StringIO(),
            env={"DECISION_MODEL_PROJECT": "demo-project-123"},
            call_fn=raise_interrupt,
        )
        == 130
    )

    assert (
        main(
            ["--yes-no", "Ok?"],
            stdin=FakeStdin("hi"),
            stdout=BrokenPipeStdout(),
            stderr=io.StringIO(),
            env={"DECISION_MODEL_PROJECT": "demo-project-123"},
            call_fn=lambda req: _stub_response(req),
        )
        == 0
    )

    monkeypatch.setattr(sys, "stdout", BrokenPipeStdout())
    assert main(["--help"], env={}) == 0


def test_call_decisions_api_neutralizes_ambient_keys_and_maps_response(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    captured: dict[str, Any] = {}

    class FakeAnswer:
        def model_dump(self, *, mode: str, exclude_none: bool) -> dict[str, Any]:
            assert mode == "json"
            assert exclude_none is True
            return {"type": "noul", "noul": 0.91, "confidence": 0.89}

    class FakeUsage:
        def model_dump(self, *, mode: str, exclude_none: bool) -> dict[str, Any]:
            del mode, exclude_none
            return {"total_input_tokens": 17}

    class FakeDecisions:
        def create(self, **kwargs: Any) -> Any:
            captured["create_kwargs"] = kwargs
            return types.SimpleNamespace(
                answers={"q1": FakeAnswer()},
                prompt_feedback=None,
                usage=FakeUsage(),
            )

    class FakeClient:
        def __init__(self, **kwargs: Any) -> None:
            captured["client_kwargs"] = kwargs
            captured["env_during_init"] = {
                "GOOGLE_API_KEY": os.environ.get("GOOGLE_API_KEY"),
                "GEMINI_API_KEY": os.environ.get("GEMINI_API_KEY"),
            }
            self.decisions = FakeDecisions()

    fake_types: Any = types.ModuleType("google.genai.types")
    fake_types.HttpOptions = lambda **kw: kw
    fake_types.HttpRetryOptions = lambda **kw: kw

    fake_genai: Any = types.ModuleType("google.genai")
    fake_genai.Client = FakeClient
    fake_genai.types = fake_types

    fake_google: Any = types.ModuleType("google")
    fake_google.genai = fake_genai

    monkeypatch.setitem(sys.modules, "google", fake_google)
    monkeypatch.setitem(sys.modules, "google.genai", fake_genai)
    monkeypatch.setitem(sys.modules, "google.genai.types", fake_types)
    monkeypatch.setenv("GOOGLE_API_KEY", "ambient-google-key")
    monkeypatch.setenv("GEMINI_API_KEY", "ambient-gemini-key")

    req = ResolvedRequest(
        model="gemini-decision-1",
        project="demo-project-123",
        location="global",
        decision_input="Hello world",
        questions={"q1": {"type": "noul", "instructions": "Greeting?"}},
        timeout=12.5,
        retries=3,
    )
    result = _call_decisions_api(req)

    assert captured["env_during_init"] == {"GOOGLE_API_KEY": None, "GEMINI_API_KEY": None}
    assert os.environ["GOOGLE_API_KEY"] == "ambient-google-key"
    assert os.environ["GEMINI_API_KEY"] == "ambient-gemini-key"
    assert captured["client_kwargs"]["enterprise"] is True
    assert captured["client_kwargs"]["project"] == "demo-project-123"
    assert captured["client_kwargs"]["location"] == "global"
    assert captured["client_kwargs"]["http_options"]["timeout"] == 12500
    assert captured["client_kwargs"]["http_options"]["retry_options"]["attempts"] == 4
    assert captured["create_kwargs"]["timeout"] == 12.5
    assert result["schema"] == "fmind.decision/v1"
    assert result["answers"] == {"q1": {"type": "noul", "noul": 0.91, "confidence": 0.89}}
    assert result["usage"] == {"total_input_tokens": 17}


def test_error_classification_code_and_status_code_redact_secrets() -> None:
    req = ResolvedRequest(
        model="gemini-decision-1",
        project="demo-project-123",
        location="global",
        decision_input="secret payload text",
        questions={"q1": {"type": "noul", "instructions": "Test?"}},
        timeout=15.0,
        retries=1,
    )

    class CodeAPIError(Exception):
        def __init__(self, code: int, message: str) -> None:
            super().__init__(message)
            self.code = code

    class StatusAPIError(Exception):
        def __init__(self, status_code: int, message: str) -> None:
            super().__init__(message)
            self.status_code = status_code

    class DefaultCredentialsError(Exception):
        pass

    class RequestTimeoutError(Exception):
        pass

    disabled_err = str(_classify_api_error(StatusAPIError(403, "API has not been used; token=SECRET"), request=req))
    assert disabled_err == (
        "Agent Platform API (aiplatform.googleapis.com) is disabled in project 'demo-project-123'. "
        "Enable it or select another project via --project / DECISION_MODEL_PROJECT."
    )
    assert "IAM roles" in str(_classify_api_error(CodeAPIError(403, "denied; token=SECRET"), request=req))
    assert "dot login gcp" in str(_classify_api_error(DefaultCredentialsError("ADC missing"), request=req))
    assert "dot login gcp" in str(_classify_api_error(CodeAPIError(401, "unauth"), request=req))
    assert "unavailable" in str(_classify_api_error(CodeAPIError(404, "not found"), request=req))
    assert "rate limit" in str(_classify_api_error(CodeAPIError(429, "quota"), request=req).args[0].lower())
    assert "HTTP 400" in str(_classify_api_error(CodeAPIError(400, "bad"), request=req))
    assert "HTTP 503" in str(_classify_api_error(CodeAPIError(503, "unavailable"), request=req))
    assert "timed out" in str(_classify_api_error(RequestTimeoutError("slow"), request=req))
    assert "Cannot reach" in str(_classify_api_error(ConnectionError("refused"), request=req))
    assert "ValueError" in str(_classify_api_error(ValueError("secret=XYZ"), request=req))
    assert "XYZ" not in str(_classify_api_error(ValueError("secret=XYZ"), request=req))


def test_request_spec_rejects_absolute_traversal_and_symlink_input_files(tmp_path: Path) -> None:
    secret = tmp_path / "secret.txt"
    secret.write_text("TOP_SECRET\n", encoding="utf-8")
    spec_dir = tmp_path / "specdir"
    spec_dir.mkdir()
    (spec_dir / "link.txt").symlink_to(secret)
    questions = {"q1": {"type": "noul", "instructions": "Ok?"}}

    for bad_input in (str(secret), "../secret.txt", "link.txt", "~/secret.txt"):
        spec_file = spec_dir / "req.json"
        spec_file.write_text(json.dumps({"input_file": bad_input, "questions": questions}), encoding="utf-8")
        err = io.StringIO()
        rc = main(["--request", str(spec_file)], stderr=err, env={"DECISION_MODEL_PROJECT": "demo-project-123"})
        assert rc == 2, (bad_input, err.getvalue())

        block_spec = spec_dir / "block.json"
        block_spec.write_text(json.dumps({"input": [{"file": bad_input}], "questions": questions}), encoding="utf-8")
        err_b = io.StringIO()
        rc_b = main(["--request", str(block_spec)], stderr=err_b, env={"DECISION_MODEL_PROJECT": "demo-project-123"})
        assert rc_b == 2, (bad_input, err_b.getvalue())


def test_decision_cli_entrypoint_smoke() -> None:
    env = {**os.environ, "NO_COLOR": "1"}
    env.pop("DECISION_MODEL_PROJECT", None)

    ver = subprocess.run(
        ["uv", "run", "--locked", "--project", str(ROOT / "dot"), "decision", "--version"],
        stdin=subprocess.DEVNULL,
        capture_output=True,
        text=True,
        env=env,
        timeout=30,
        check=False,
    )
    assert ver.returncode == 0, ver.stderr
    assert ver.stdout.startswith("decision ")

    bad = subprocess.run(
        ["uv", "run", "--locked", "--project", str(ROOT / "dot"), "decision"],
        input="hello",
        capture_output=True,
        text=True,
        env=env,
        timeout=30,
        check=False,
    )
    assert bad.returncode == 2
    assert "at least one question" in bad.stderr


def test_fish_completion_covers_every_parser_option() -> None:
    parser = build_parser()
    completion = str(FISH_COMPLETION)
    long_flags = {
        opt.lstrip("-") for action in parser._actions for opt in action.option_strings if opt.startswith("--")
    }
    short_flags = {
        opt.lstrip("-")
        for action in parser._actions
        for opt in action.option_strings
        if opt.startswith("-") and not opt.startswith("--")
    }
    for flag in sorted(long_flags):
        assert f"-l {flag} " in completion, f"missing --{flag} in FISH_COMPLETION"
    for flag in sorted(short_flags):
        assert f"-s {flag} " in completion, f"missing -{flag} in FISH_COMPLETION"
