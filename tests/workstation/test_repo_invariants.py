"""Repository-level invariants for caches, uv configuration, mise locks, and skill sync."""

from __future__ import annotations

import json
import os
import shutil
import subprocess
import sys
import tomllib
from pathlib import Path

import yaml

from repo_helpers import ROOT, native_binary


def test_ruff_cache_lives_outside_chezmoi_source_tree(tmp_path: Path) -> None:
    ruff_cfg = tomllib.loads((ROOT / "ruff.toml").read_text(encoding="utf-8"))
    cache_dir = ruff_cfg.get("cache-dir")
    assert isinstance(cache_dir, str), ruff_cfg
    assert cache_dir.startswith("~/"), cache_dir

    repo = tmp_path / "chezmoi"
    sub = repo / "tests"
    sub.mkdir(parents=True)
    (repo / "dot_config/ruff").mkdir(parents=True)
    shutil.copy2(ROOT / "dot_config/ruff/ruff.toml", repo / "dot_config/ruff/ruff.toml")
    shutil.copy2(ROOT / "ruff.toml", repo / "ruff.toml")
    shutil.copy2(ROOT / "tests/pyproject.toml", sub / "pyproject.toml")
    (repo / "sample.py").write_text('"""Sample module."""\n\nVALUE = 1\n', encoding="utf-8")
    (sub / "nested.py").write_text('"""Nested module."""\n\nVALUE = 2\n', encoding="utf-8")

    home = tmp_path / "home"
    home.mkdir()
    ruff_bin = Path(sys.executable).parent / "ruff"
    assert ruff_bin.is_file(), ruff_bin
    env = {k: v for k, v in os.environ.items() if k != "RUFF_CACHE_DIR"} | {"HOME": str(home)}
    for cwd in (repo, sub):
        subprocess.run([str(ruff_bin), "check", "."], cwd=cwd, env=env, check=True, timeout=30)
        subprocess.run([str(ruff_bin), "format", "--check", "."], cwd=cwd, env=env, check=True, timeout=30)

    assert not (repo / ".ruff_cache").exists()
    assert not (sub / ".ruff_cache").exists()
    assert (home / cache_dir.removeprefix("~/")).is_dir()


def test_global_uv_config_does_not_poison_project_lockfiles() -> None:
    uv_cfg = tomllib.loads((ROOT / "dot_config/uv/uv.toml").read_text(encoding="utf-8"))
    assert "exclude-newer" not in uv_cfg
    assert "exclude-newer-package" not in uv_cfg

    project_uv = (
        tomllib.loads((ROOT / "tests/pyproject.toml").read_text(encoding="utf-8")).get("tool", {}).get("uv", {})
    )
    uv_lock = tomllib.loads((ROOT / "tests/uv.lock").read_text(encoding="utf-8"))
    lock_options = uv_lock.get("options", {})
    assert isinstance(lock_options, dict)
    assert lock_options.get("exclude-newer-package") == project_uv.get("exclude-newer-package")


def test_mise_locks_are_valid() -> None:
    go = native_binary("go")
    assert go is not None, "`go` toolchain not found"
    env = dict(os.environ)
    env["GOTOOLCHAIN"] = "local"
    res = subprocess.run(
        [str(go), "-C", str(ROOT / "dot"), "run", "./cmd/dot-tasks", "mise-refresh", "--check"],
        cwd=ROOT,
        env=env,
        capture_output=True,
        text=True,
        timeout=60,
        check=False,
    )
    assert res.returncode == 0, res.stdout + res.stderr


def test_repository_skills_sync_directly_without_chezmoi_link_templates(tmp_path: Path, dot_binary: Path) -> None:
    assert not (ROOT / ".chezmoitemplates").exists()
    assert not (ROOT / "dot_agents/skills").exists()
    packages = {p.parent.name for p in (ROOT / "skills").glob("*/SKILL.md")}
    assert packages
    res = subprocess.run(
        [str(dot_binary), "sync", "--source", str(ROOT), "--check", "--json"],
        env={"HOME": str(tmp_path), "PATH": os.defpath, "NO_COLOR": "1"},
        capture_output=True,
        text=True,
        timeout=60,
        check=False,
    )
    assert res.returncode in {0, 1}, res.stderr
    payload = json.loads(res.stdout)
    skill_specs = {
        r["spec"].removeprefix("skills/")
        for r in payload["results"]
        if r["spec"].startswith("skills/") and r["spec"] != "skills/.gemini"
    }
    assert skill_specs == packages


def test_cd_workflow_and_privacy_root_invariants() -> None:
    cd = yaml.safe_load((ROOT / ".github/workflows/cd.yml").read_text(encoding="utf-8"))
    release_steps = cd["jobs"]["release"]["steps"]
    setup = next(s for s in release_steps if s.get("uses", "").startswith("fmind/.github/actions/setup-mise@"))
    assert setup["with"]["tools"] == "go goreleaser"
    assert setup["with"]["version"] == "2026.12.12"
    verify = next(s for s in release_steps if "source digest" in s.get("name", "").lower())
    assert "source-digest" in verify["run"]

    mise_cfg = tomllib.loads((ROOT / "mise.toml").read_text(encoding="utf-8"))
    assert "go -C dot run ./cmd/dot privacy -q .." in mise_cfg["tasks"]["check:security"]["run"]
    lefthook = yaml.safe_load((ROOT / "lefthook.yml").read_text(encoding="utf-8"))
    safety = next(j for j in lefthook["pre-commit"]["jobs"] if j.get("name") == "safety checks")
    priv_job = next(j for j in safety["group"]["jobs"] if j.get("name") == "check privacy")
    assert "privacy --staged -q .." in priv_job["run"]
