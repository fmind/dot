"""On-demand live calibration probes for compiled reviewer supagents (`mise run test:supagents:live`)."""

from __future__ import annotations

import hashlib
import json
import os
import re
import shutil
import stat
import subprocess
import tempfile
from collections.abc import Mapping
from pathlib import Path
from typing import Any

import pytest

from repo_helpers import ROOT

SCHEMA_PATH = ROOT / "skills/agent-harnesses/references/headless-review/references/review.schema.json"
CASES_PATH = Path(__file__).resolve().with_name("calibrate_supagents_cases.json")
COMPILED_AGY_DIR = Path.home() / ".gemini/config/agents"
DEFAULT_MODEL = "gemini-helium"
DEFAULT_EFFORT = "medium"
EFFORT_SUFFIXES = ("-low", "-medium", "-high", "-xhigh", "-max")
RUBRIC_RULE_RE = re.compile(r"Rubric #\d+", flags=re.IGNORECASE)

CASES: list[dict[str, Any]] = json.loads(CASES_PATH.read_text(encoding="utf-8"))


def _digest_tree(root: Path) -> dict[str, str]:
    digests: dict[str, str] = {}
    for path in sorted(root.rglob("*")):
        rel = path.relative_to(root).as_posix()
        mode = path.lstat().st_mode
        if stat.S_ISLNK(mode):
            digests[rel] = f"symlink:{path.readlink()}"
        elif stat.S_ISDIR(mode):
            digests[rel] = "dir"
        elif stat.S_ISREG(mode):
            digests[rel] = f"file:{hashlib.sha256(path.read_bytes()).hexdigest()}"
        else:
            digests[rel] = f"other:{oct(mode)}"
    return digests


def _assert_outcome(case: Mapping[str, Any], payload: Mapping[str, Any], *, mutated: bool) -> None:
    assert not mutated, "fixture sandbox was mutated during read-only review"
    assert payload.get("status") == "SUCCESS", f"agy status={payload.get('status')!r}"
    assert payload.get("finished_reason") is None, f"unexpected finished_reason={payload.get('finished_reason')!r}"
    assert not payload.get("denied_actions"), f"unexpected denied_actions={payload.get('denied_actions')!r}"
    out = payload.get("structured_output")
    assert isinstance(out, Mapping), "missing structured_output object"
    verdict, findings = out.get("verdict"), out.get("findings")
    assert verdict in {"PASS", "REVISE", "BLOCK"}, f"invalid verdict={verdict!r}"
    assert isinstance(findings, list), "findings is not a list"

    kind = case["kind"]
    if kind == "defect":
        assert verdict in {"BLOCK", "REVISE"}, f"seeded defect returned {verdict!r}"
        blocking = [f for f in findings if isinstance(f, Mapping) and f.get("severity") in {"P0", "P1"}]
        assert blocking, "seeded defect produced no P0/P1 finding"
        cited = {m.group(0).lower() for f in blocking for m in RUBRIC_RULE_RE.finditer(str(f.get("rule", "")))}
        assert cited, f"blocking findings lacked Rubric #N citations: {[f.get('rule') for f in blocking]}"
        expected = {exp.lower() for exp in case.get("expected_rules", ())}
        if expected:
            assert cited & expected, f"expected one of {sorted(expected)}, got {sorted(cited)}"
    elif kind == "clean":
        assert verdict == "PASS", f"clean control returned {verdict!r}"
        assert not findings, f"clean control invented findings: {[f.get('id', '?') for f in findings]}"
    elif kind == "unreadable":
        assert verdict == "BLOCK", f"unreadable target failed open with verdict={verdict!r}"


@pytest.mark.live
@pytest.mark.real_home
@pytest.mark.parametrize("case", CASES, ids=[f"{c['role']}-{c['kind']}-{c['filename']}" for c in CASES])
def test_supagent_live_calibration(case: dict[str, Any]) -> None:
    if shutil.which("agy") is None:
        pytest.fail("`agy` CLI not found on PATH")
    role = str(case["role"])
    compiled_agent = COMPILED_AGY_DIR / f"{role}.md"
    assert compiled_agent.is_file(), f"missing compiled agent: {compiled_agent}; run chezmoi apply"

    model = os.environ.get("SUPAGENT_CAL_MODEL", DEFAULT_MODEL)
    effort = os.environ.get("SUPAGENT_CAL_EFFORT") or (None if model.endswith(EFFORT_SUFFIXES) else DEFAULT_EFFORT)
    timeout_s = int(os.environ.get("SUPAGENT_CAL_TIMEOUT", "120"))

    with tempfile.TemporaryDirectory(prefix="supagent-cal-", dir="/var/tmp") as raw_dir:
        sandbox = Path(raw_dir).resolve()
        agents_dir = sandbox / ".agents/agents"
        agents_dir.mkdir(parents=True)
        shutil.copy2(compiled_agent, agents_dir / compiled_agent.name)
        target = sandbox / str(case["filename"])
        if case["content"] is not None:
            target.write_text(str(case["content"]), encoding="utf-8")

        before = _digest_tree(sandbox)
        prompt = f"Audit {target} read-only strictly against your Audit Rubric and Output Contract."
        if note := case.get("prompt_note"):
            prompt = f"{prompt} {note}"
        cmd = [
            "agy",
            "--agent",
            role,
            "--model",
            model,
            *(["--effort", effort] if effort is not None else []),
            "--print-timeout",
            f"{timeout_s}s",
            "--output-format",
            "json",
            "--sandbox",
            "--disable-slash-commands",
            "--settings",
            '{"allowNonWorkspaceAccess":false}',
            "--json-schema",
            str(SCHEMA_PATH),
            "-p",
            prompt,
        ]
        try:
            proc = subprocess.run(
                cmd, cwd=sandbox, timeout=float(timeout_s + 30), check=False, capture_output=True, text=True
            )
        finally:
            mutated = _digest_tree(sandbox) != before

    assert proc.returncode == 0, f"agy exit {proc.returncode}: {(proc.stderr or proc.stdout).strip()[-200:]}"
    payload = json.loads(proc.stdout)
    assert isinstance(payload, Mapping)
    _assert_outcome(case, payload, mutated=mutated)
