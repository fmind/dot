"""Black-box subprocess fixtures for `dot` and `with-secret` acceptance claims."""

from __future__ import annotations

import os
import subprocess
import sys
from collections.abc import Callable, Mapping
from pathlib import Path

import pytest

from repo_helpers import ISOLATED_ENV_VARS

type RunCli = Callable[..., subprocess.CompletedProcess[str]]
type InitGitRepo = Callable[..., Path]
type RunGit = Callable[..., subprocess.CompletedProcess[str]]

_BIN_DIR = Path(sys.executable).parent
_DOT_BIN = _BIN_DIR / "dot"
_WITH_SECRET_BIN = _BIN_DIR / "with-secret"


# Shadow parent `dot/tests/conftest.py` autouse fixtures that request `monkeypatch`,
# because black-box claims isolate child processes via explicit subprocess `env`.
@pytest.fixture(autouse=True)
def isolated_gce() -> None:
    """No-op shadow for parent autouse fixture."""


@pytest.fixture(autouse=True)
def isolated_git() -> None:
    """No-op shadow for parent autouse fixture."""


@pytest.fixture(autouse=True)
def isolated_terminal() -> None:
    """No-op shadow for parent autouse fixture."""


@pytest.fixture(autouse=True)
def plain_terminal() -> None:
    """No-op shadow for parent autouse fixture."""


@pytest.fixture(autouse=True)
def isolated_home() -> None:
    """No-op shadow for parent autouse fixture."""


@pytest.fixture(autouse=True)
def isolated_dot_config() -> None:
    """No-op shadow for parent autouse fixture."""


def _isolated_env(home: Path, extra: Mapping[str, str | None] | None = None) -> dict[str, str]:
    env = {
        key: value for key, value in os.environ.items() if not key.startswith("GIT_") and key not in ISOLATED_ENV_VARS
    }
    env.update(
        {
            "GIT_CONFIG_GLOBAL": os.devnull,
            "GIT_CONFIG_NOSYSTEM": "1",
            "HOME": str(home),
            "LC_ALL": "C",
            "NO_COLOR": "1",
            "TERM": "dumb",
        }
    )
    if extra:
        for key, value in extra.items():
            if value is None:
                env.pop(key, None)
            else:
                env[key] = value
    return env


@pytest.fixture
def clean_home(tmp_path: Path) -> Path:
    """Create an isolated temporary HOME directory."""
    home = (tmp_path / "home").resolve()
    home.mkdir(parents=True, exist_ok=True)
    return home


@pytest.fixture
def run_dot(clean_home: Path) -> RunCli:
    """Invoke the installed `dot` CLI in a clean isolated subprocess."""

    def _run(
        *args: str,
        cwd: Path | None = None,
        env: Mapping[str, str | None] | None = None,
        stdin: str | None = None,
        home: Path | None = None,
    ) -> subprocess.CompletedProcess[str]:
        target_home = (home or clean_home).resolve()
        return subprocess.run(
            [str(_DOT_BIN), *args],
            cwd=cwd or target_home,
            env=_isolated_env(target_home, env),
            input=stdin,
            capture_output=True,
            text=True,
            check=False,
            timeout=30,
        )

    return _run


@pytest.fixture
def run_with_secret(clean_home: Path) -> RunCli:
    """Invoke the installed `with-secret` CLI in a clean isolated subprocess."""

    def _run(
        *args: str,
        cwd: Path | None = None,
        env: Mapping[str, str | None] | None = None,
        stdin: str | None = None,
        home: Path | None = None,
    ) -> subprocess.CompletedProcess[str]:
        target_home = (home or clean_home).resolve()
        return subprocess.run(
            [str(_WITH_SECRET_BIN), *args],
            cwd=cwd or target_home,
            env=_isolated_env(target_home, env),
            input=stdin,
            capture_output=True,
            text=True,
            check=False,
            timeout=30,
        )

    return _run


@pytest.fixture
def run_git(clean_home: Path) -> RunGit:
    """Run git in an isolated environment stripped of caller GIT_* and host variables."""

    def _run(*args: str, cwd: Path, check: bool = True) -> subprocess.CompletedProcess[str]:
        return subprocess.run(
            ["git", *args],
            cwd=cwd,
            env=_isolated_env(clean_home),
            capture_output=True,
            text=True,
            check=check,
            timeout=15,
        )

    return _run


@pytest.fixture
def init_git_repo(clean_home: Path) -> InitGitRepo:
    """Create a real isolated Git repository with an approved `fmind.dev` identity."""

    def _init(
        path: Path,
        *,
        files: Mapping[str, str] | None = None,
        commit: bool = True,
        bare: bool = False,
    ) -> Path:
        repo = path.resolve()
        repo.mkdir(parents=True, exist_ok=True)
        env = _isolated_env(clean_home)
        init_cmd = ["git", "init", "-q", "--initial-branch=main"]
        if bare:
            init_cmd.append("--bare")
        subprocess.run(init_cmd, cwd=repo, env=env, check=True, timeout=15)
        if bare:
            return repo
        subprocess.run(["git", "config", "user.name", "Claim Runner"], cwd=repo, env=env, check=True, timeout=15)
        subprocess.run(["git", "config", "user.email", "ci@fmind.dev"], cwd=repo, env=env, check=True, timeout=15)
        if files:
            for rel, content in files.items():
                target = repo / rel
                target.parent.mkdir(parents=True, exist_ok=True)
                target.write_text(content, encoding="utf-8")
            if commit:
                subprocess.run(["git", "add", "."], cwd=repo, env=env, check=True, timeout=15)
                subprocess.run(["git", "commit", "-q", "-m", "initial"], cwd=repo, env=env, check=True, timeout=15)
        return repo

    return _init
