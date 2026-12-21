"""Unit tests for the headless agy review runner."""

from __future__ import annotations

import json
import os
import subprocess
from pathlib import Path
from types import ModuleType

import pytest

from repo_helpers import ROOT, load_script

SCRIPT = ROOT / "skills/agent-harnesses/references/headless-review/scripts/run_review.py"


def _mod() -> ModuleType:
    return load_script("headless_run_review", SCRIPT)


def test_preflight_refuses_shadowing_configs_and_plugins(tmp_path: Path) -> None:
    mod = _mod()
    repo = tmp_path / "repo"
    sub = repo / "pkg"
    sub.mkdir(parents=True)
    mod.preflight_check(sub, repo)

    for rel in (".agents/hooks.json", ".agents/mcp_config.json", ".agents/plugins-local"):
        target = repo / rel
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text("{}", encoding="utf-8")
        with pytest.raises(RuntimeError, match="refusing untrusted repo agent path"):
            mod.preflight_check(sub, repo)
        target.unlink()


def test_factcheck_settings_merges_existing_deny_rules(tmp_path: Path) -> None:
    mod = _mod()
    settings = tmp_path / "settings.json"
    settings.write_text(json.dumps({"permissions": {"deny": ["custom_deny(x)"]}}), encoding="utf-8")
    merged = json.loads(mod.build_factcheck_settings(settings))
    assert merged["allowNonWorkspaceAccess"] is False
    deny = set(merged["permissions"]["deny"])
    assert "custom_deny(x)" in deny
    assert "read_url(169.254.169.254)" in deny
    assert "execute_url(metadata.google.internal)" in deny


def test_validate_review_payload_fails_closed() -> None:
    mod = _mod()
    ok = json.dumps({"status": "SUCCESS", "finished_reason": None, "structured_output": {"verdict": "PASS"}})
    assert mod.validate_review_payload(ok) == {"verdict": "PASS"}
    with pytest.raises(TypeError, match="not a JSON object"):
        mod.validate_review_payload("[]")
    with pytest.raises(RuntimeError, match="status"):
        mod.validate_review_payload(json.dumps({"status": "ERROR", "structured_output": {"verdict": "PASS"}}))
    with pytest.raises(RuntimeError, match="abnormally"):
        mod.validate_review_payload(
            json.dumps(
                {"status": "SUCCESS", "finished_reason": "print_timeout", "structured_output": {"verdict": "PASS"}}
            )
        )
    with pytest.raises(RuntimeError, match=r"structured_output\.verdict"):
        mod.validate_review_payload(json.dumps({"status": "SUCCESS", "structured_output": {"verdict": "MAYBE"}}))


def test_capture_evidence_handles_unborn_repo(tmp_path: Path) -> None:
    mod = _mod()
    repo = tmp_path / "unborn"
    repo.mkdir()
    git_env = {**os.environ, "GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_NOSYSTEM": "1"}
    subprocess.run(["git", "init", "-q", str(repo)], env=git_env, check=True, timeout=15)
    (repo / "a.txt").write_text("hello\n", encoding="utf-8")
    subprocess.run(["git", "-C", str(repo), "add", "a.txt"], env=git_env, check=True, timeout=15)
    out_dir = tmp_path / "out"
    out_dir.mkdir()
    mod.capture_evidence(repo, out_dir)
    assert "hello" in (out_dir / "working.diff").read_text(encoding="utf-8")
    assert "a.txt" in (out_dir / "files.txt").read_text(encoding="utf-8")
