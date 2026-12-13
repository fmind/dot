"""Optional black-box guard, commit-pinned code links, and run provenance for tests/acceptance/."""

from __future__ import annotations

import functools
import importlib.metadata
import inspect
import os
import platform
import re
import shutil
import subprocess
from collections.abc import Callable
from pathlib import Path
from typing import Any

import allure
import pytest


def _git(*args: str) -> str:
    git = shutil.which("git")
    if not git:
        return ""
    res = subprocess.run([git, *args], capture_output=True, text=True, check=False, timeout=10)
    return res.stdout.strip() if res.returncode == 0 else ""


@functools.cache
def _repo_root() -> Path:
    top = _git("rev-parse", "--show-toplevel")
    return Path(top).resolve() if top else Path.cwd().resolve()


@functools.cache
def _blob_base_url() -> str | None:
    if override := os.environ.get("SPEC_BLOB_BASE_URL"):
        return override.rstrip("/")
    remote, sha = _git("remote", "get-url", "origin"), _git("rev-parse", "HEAD")
    if not remote or not sha:
        return None
    match = re.match(r"^(?:git@([^:]+):|https?://(?:[^/@]+@)?([^/]+)/)(.+?)(?:\.git)?$", remote)
    if not match:
        return None
    host = match.group(1) or match.group(2)
    repo = match.group(3).removesuffix("/")
    blob = "-/blob" if "gitlab" in host else "blob"
    return f"https://{host}/{repo}/{blob}/{sha}"


def _repo_rel(path: Path) -> str | None:
    try:
        return path.resolve().relative_to(_repo_root()).as_posix()
    except ValueError:
        return None


@pytest.fixture
def link_impl() -> Callable[..., None]:
    def _attach(obj: Any, *, label: str | None = None) -> None:
        """Attach a refactor-safe commit-pinned link to a public implementation symbol or module."""
        target = inspect.unwrap(obj)
        src = inspect.getsourcefile(target)
        if not src or not (base := _blob_base_url()) or not (rel := _repo_rel(Path(src))):
            return
        _, start_line = inspect.getsourcelines(target)
        line = max(1, start_line)
        allure.dynamic.link(f"{base}/{rel}#L{line}", name=label or f"Impl: {rel}:{line}")

    return _attach


@pytest.fixture
def monkeypatch() -> None:
    pytest.fail("Do not use monkeypatch in black-box acceptance tests; exercise public boundaries instead.")


@pytest.fixture(autouse=True)
def _link_test_source(request: pytest.FixtureRequest) -> None:
    _, lineno, _ = request.node.location
    if lineno is not None and (base := _blob_base_url()) and (rel := _repo_rel(Path(request.node.path))):
        line = lineno + 1
        allure.dynamic.link(f"{base}/{rel}#L{line}", name=f"Test: {rel}:{line}", link_type="test_case")


def pytest_sessionfinish(session: pytest.Session) -> None:
    if hasattr(session.config, "workerinput"):
        return
    allure_dir = session.config.getoption("--alluredir", default=None)
    if not allure_dir:
        return
    out = Path(allure_dir)
    out.mkdir(parents=True, exist_ok=True)
    sha = _git("rev-parse", "--short", "HEAD") or "uncommitted"
    tree = "dirty" if _git("status", "--porcelain") else "clean"
    markexpr = session.config.option.markexpr or "all"
    lines = [
        f"App.Version={importlib.metadata.version('<slug>')}",
        f"Python={platform.python_version()}",
        f"Git.Commit={sha}",
        f"Git.Tree={tree}",
        f"Pytest.Filter={markexpr}",
    ]
    (out / "environment.properties").write_text("\n".join(lines) + "\n", encoding="utf-8")
