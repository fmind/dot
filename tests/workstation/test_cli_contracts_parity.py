"""Verify live compiled dot and with-secret --json outputs match skills/dot-cli/references/contracts.md."""

from __future__ import annotations

import json
import os
import subprocess
from pathlib import Path

from repo_helpers import ROOT, native_binary


def _build_with_secret(tmp_path: Path) -> Path:
    go = native_binary("go")
    assert go is not None, "`go` toolchain not found"
    out = tmp_path / "with-secret"
    env = dict(os.environ) | {"GOTOOLCHAIN": "local"}
    res = subprocess.run(
        [str(go), "-C", str(ROOT / "dot"), "build", "-o", str(out), "./cmd/with-secret"],
        env=env,
        stdin=subprocess.DEVNULL,
        capture_output=True,
        text=True,
        timeout=120,
        check=False,
    )
    assert res.returncode == 0, res.stdout + res.stderr
    return out


def _run(cmd: list[str], home: Path) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        cmd,
        env={"HOME": str(home), "PATH": os.defpath, "NO_COLOR": "1"},
        stdin=subprocess.DEVNULL,
        capture_output=True,
        text=True,
        timeout=30,
        check=False,
    )


def test_dot_and_with_secret_json_match_contracts_md(tmp_path: Path, dot_binary: Path) -> None:
    contracts = (ROOT / "skills/dot-cli/references/contracts.md").read_text(encoding="utf-8")
    for schema in (
        "dot.config/v1",
        "dot.diagnostics/v1",
        "dot.login/v1",
        "dot.context/v6",
        "dot.privacy/v1",
        "dot.sync/v1",
        "dot.trust/v1",
        "dot.secret/v1",
    ):
        assert schema in contracts

    home = tmp_path / "home"
    cfg_dot = home / ".config/dot"
    sec_dir = cfg_dot / "secrets"
    sec_dir.mkdir(parents=True)
    cfg_dot.chmod(0o700)
    sec_dir.chmod(0o700)
    secret_file = sec_dir / "SAMPLE_KEY"
    secret_file.write_text("value\n", encoding="utf-8")
    secret_file.chmod(0o600)
    proj = tmp_path / "proj"
    proj.mkdir()

    cfg = json.loads(_run([str(dot_binary), "config", "--json"], home).stdout)
    assert cfg["schema"] == "dot.config/v1"
    assert {"path", "source", "config"} <= set(cfg)
    assert cfg["source"] in {"file", "defaults"}

    ctx_res = _run([str(dot_binary), "context", "--source", str(ROOT), "--project", str(ROOT), "--json"], home)
    ctx_doc = json.loads(ctx_res.stdout)
    assert ctx_doc["schema"] == "dot.context/v6"
    assert {
        "budgets",
        "subagent_budgets",
        "totals",
        "duplicates",
        "duplicate_subagents",
        "passed",
    } <= set(ctx_doc)

    priv = json.loads(_run([str(dot_binary), "privacy", "--json", str(proj)], home).stdout)
    assert priv["schema"] == "dot.privacy/v1"
    assert {"targets", "passed"} <= set(priv)
    assert {"path", "passed", "findings"} <= set(priv["targets"][0])

    sync_res = _run([str(dot_binary), "sync", "--source", str(ROOT), "--check", "--json"], home)
    sync_doc = json.loads(sync_res.stdout)
    assert sync_doc["schema"] == "dot.sync/v1"
    assert {"source", "changed", "results"} <= set(sync_doc)

    trust_doc = json.loads(_run([str(dot_binary), "trust", "--dry-run", "--json", "all"], home).stdout)
    assert trust_doc["schema"] == "dot.trust/v1"
    assert trust_doc["mode"] == "dry_run"
    assert {"passed", "harnesses", "folders", "skipped"} <= set(trust_doc)
    assert isinstance(trust_doc["folders"], list)

    ws = _build_with_secret(tmp_path)
    ws_res = _run([str(ws), "--list", "--json"], home)
    assert ws_res.returncode == 0, ws_res.stderr
    list_doc = json.loads(ws_res.stdout)
    assert list_doc["schema"] == "dot.secret/v1"
    assert list_doc["mode"] == "list"
    assert list_doc["passed"] is True
    assert list_doc["secrets"][0]["name"] == "SAMPLE_KEY"
    assert {"name", "status", "mode"} <= set(list_doc["secrets"][0])

    check_res = _run([str(ws), "--check", "--json", "SAMPLE_KEY"], home)
    assert check_res.returncode == 0, check_res.stderr
    check_doc = json.loads(check_res.stdout)
    assert check_doc["schema"] == "dot.secret/v1"
    assert check_doc["mode"] == "check"
    assert check_doc["passed"] is True
    assert {"name", "status", "source"} <= set(check_doc["secrets"][0])
