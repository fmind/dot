"""Shared repository helpers and pytest isolation fixtures across test suites."""

from __future__ import annotations

import importlib.util
import json
import os
import shlex
import shutil
import subprocess
import sys
import tomllib
from collections.abc import Iterator, Mapping
from pathlib import Path
from types import ModuleType

import pytest

ROOT = Path(__file__).resolve().parents[1]
_REAL_HOME = os.environ.get("HOME")


def _workflow_paths() -> list[Path]:
    config = tomllib.loads((ROOT / "mise.toml").read_text(encoding="utf-8"))
    templates = [
        path
        for pattern in shlex.split(str(config["vars"]["workflow_templates"]))
        for path in sorted(ROOT.glob(pattern))
    ]
    return [*sorted((ROOT / ".github/workflows").glob("*.yml")), *templates]


# Repository workflows and shipped workflow templates (derived from mise.toml).
WORKFLOWS = _workflow_paths()


def toml_value(value: object) -> str:
    """Serialize a Python scalar, list, or dict to inline TOML syntax."""
    if isinstance(value, dict):
        pairs = ", ".join(f"{json.dumps(k)} = {toml_value(v)}" for k, v in value.items())
        return "{ " + pairs + " }"
    if isinstance(value, list):
        return "[" + ", ".join(toml_value(item) for item in value) + "]"
    return json.dumps(value)


def load_script(name: str, path: Path) -> ModuleType:
    """Load a standalone Python script file as an isolated module."""
    spec = importlib.util.spec_from_file_location(name, path)
    assert spec is not None
    assert spec.loader is not None
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def run_script(
    script: Path,
    *args: str,
    input_text: str | None = None,
    cwd: Path | None = None,
    env: Mapping[str, str] | None = None,
    timeout: int = 30,
) -> subprocess.CompletedProcess[str]:
    """Run a standalone skill script under `python3 -I` with bounded timeout."""
    return subprocess.run(
        [sys.executable, "-I", str(script), *args],
        input=input_text,
        cwd=cwd,
        env=env,
        capture_output=True,
        text=True,
        check=False,
        timeout=timeout,
    )


def write_fake_chrome(path: Path, *, png_bytes: bytes = b"png", copy_source: bool = False) -> Path:
    """Create a fake Chromium script that enforces isolation flags and writes a screenshot."""
    write_stmt = (
        "Path(shot).write_text(Path(args[-1].removeprefix('file://')).read_text())"
        if copy_source
        else f"Path(shot).write_bytes({png_bytes!r})"
    )
    path.write_text(
        f"#!{sys.executable}\n"
        "import json, sys\nfrom pathlib import Path\n"
        "args = sys.argv[1:]\n"
        "assert '--password-store=basic' in args\n"
        "assert '--host-resolver-rules=MAP * ^NOTFOUND' in args\n"
        "assert '--no-proxy-server' in args\n"
        "profile = Path(next(a.split('=', 1)[1] for a in args if a.startswith('--user-data-dir=')))\n"
        "prefs = json.loads((profile / 'Default' / 'Preferences').read_text())\n"
        "assert prefs['profile']['default_content_setting_values']['javascript'] == 2\n"
        "shot = next(a.split('=', 1)[1] for a in args if a.startswith('--screenshot='))\n"
        f"{write_stmt}\n",
        encoding="utf-8",
    )
    path.chmod(0o700)
    return path


def native_binary(name: str) -> Path | None:
    """Resolve a command, unwrapping a mise shim against the real HOME before isolated_home replaces it."""
    if not (executable := shutil.which(name)):
        return None
    if (resolved := Path(executable).resolve()).name != "mise":
        return Path(executable)
    env = os.environ | ({"HOME": _REAL_HOME} if _REAL_HOME else {})
    try:
        out = subprocess.run(
            [str(resolved), "which", name], env=env, capture_output=True, text=True, timeout=30, check=True
        ).stdout
    except subprocess.CalledProcessError, subprocess.TimeoutExpired:
        return None
    return p if (p := Path(out.strip())).is_absolute() and p.is_file() else None


def chezmoi(
    source: Path, *arguments: str, config: Path | None = None, stdin: str = "", env: Mapping[str, str] | None = None
) -> str:
    """Run chezmoi against a synthetic source and return stdout."""
    command = [shutil.which("chezmoi") or "chezmoi", "--source", str(source), "--config", str(config or os.devnull)]
    command += ["--config-format", "toml", *arguments]
    result = subprocess.run(
        command, input=stdin, env=env, capture_output=True, encoding="utf-8", timeout=30, check=False
    )
    if result.returncode or result.stderr:
        message = f"chezmoi failed (exit {result.returncode}): {shlex.join(command)}"
        raise RuntimeError(f"{message}\nstdout: {result.stdout}\nstderr: {result.stderr}")
    return result.stdout


@pytest.fixture(autouse=True)
def isolated_git(monkeypatch: pytest.MonkeyPatch) -> None:
    """Drop Git hook variables so fixture git commands cannot mutate this checkout."""
    for key in tuple(os.environ):
        if key.startswith("GIT_"):
            monkeypatch.delenv(key)


ISOLATED_ENV_VARS = frozenset(
    {
        "ANTIGRAVITY_CLOUD_PROJECT",
        "CHEZMOI_SOURCE_DIR",
        "CLICOLOR_FORCE",
        "CLOUDSDK_AUTH_ACCESS_TOKEN",
        "CLOUDSDK_AUTH_CREDENTIAL_FILE_OVERRIDE",
        "CLOUDSDK_BILLING_QUOTA_PROJECT",
        "CLOUDSDK_CONFIG",
        "CLOUDSDK_CORE_PROJECT",
        "DATABRICKS_HOST",
        "DBUS_SESSION_BUS_ADDRESS",
        "DOT_CONFIG_PATH",
        "EMAIL",
        "FORCE_COLOR",
        "GH_TOKEN",
        "GITHUB_TOKEN",
        "GOOGLE_APPLICATION_CREDENTIALS",
        "GOOGLE_CLOUD_PROJECT",
        "GOOGLE_CLOUD_QUOTA_PROJECT",
        "GOOGLE_WORKSPACE_CLI_CONFIG_DIR",
        "GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE",
        "GOOGLE_WORKSPACE_CLI_TOKEN",
        "GWS_PROJECT",
        "HF_HOME",
        "HF_HUB_CACHE",
        "HUGGINGFACE_HUB_CACHE",
        "MISE_STATE_DIR",
        "PYTHON_COLORS",
        "SONARQUBE_CLI_KEYCHAIN_FILE",
        "SSH_CONNECTION",
        "SSH_TTY",
        "XDG_CACHE_HOME",
        "XDG_CONFIG_HOME",
        "XDG_DATA_HOME",
        "XDG_RUNTIME_DIR",
        "XDG_STATE_HOME",
        "ZELLIJ",
        "ZELLIJ_PANE_ID",
        "ZELLIJ_SESSION_NAME",
        "_DOT_COMPLETE",
    }
)


@pytest.fixture(autouse=True)
def isolated_terminal(monkeypatch: pytest.MonkeyPatch) -> None:
    """Drop desktop, cloud, identity, multiplexer, and XDG variables during isolated tests."""
    for key in ISOLATED_ENV_VARS:
        monkeypatch.delenv(key, raising=False)


@pytest.fixture(autouse=True)
def plain_terminal(monkeypatch: pytest.MonkeyPatch) -> None:
    """Force plain uncolored output from CLI helpers under test."""
    monkeypatch.setenv("NO_COLOR", "1")
    for key in ("FORCE_COLOR", "PYTHON_COLORS"):
        monkeypatch.delenv(key, raising=False)


@pytest.fixture(autouse=True)
def isolated_home(request: pytest.FixtureRequest, monkeypatch: pytest.MonkeyPatch) -> None:
    """Isolate HOME unless marked with `real_home` for mise shim execution."""
    if request.node.get_closest_marker("real_home") is None:
        monkeypatch.setenv("HOME", str(request.getfixturevalue("tmp_path")))


@pytest.fixture(autouse=True)
def isolated_dot_config(monkeypatch: pytest.MonkeyPatch) -> None:
    """Clear DOT_CONFIG_PATH so tests do not inherit caller config."""
    monkeypatch.delenv("DOT_CONFIG_PATH", raising=False)


@pytest.fixture(scope="session", autouse=True)
def native_chezmoi() -> Iterator[None]:
    """Resolve a mise shim before synthetic homes alter PATH/HOME lookups."""
    executable = native_binary("chezmoi")
    if executable is None:
        yield
        return
    with pytest.MonkeyPatch.context() as patch:
        patch.setenv("PATH", str(executable.parent) + os.pathsep + os.environ["PATH"])
        yield


@pytest.fixture(scope="session")
def dot_binary(tmp_path_factory: pytest.TempPathFactory) -> Path:
    """Compile dot/cmd/dot once per pytest session using the real workstation HOME."""
    go = native_binary("go")
    if go is None:
        pytest.fail("`go` toolchain not found; run mise install")
    out = tmp_path_factory.mktemp("dot-bin") / "dot"
    env = dict(os.environ)
    if _REAL_HOME:
        env["HOME"] = _REAL_HOME
    env["GOTOOLCHAIN"] = "local"
    subprocess.run(
        [str(go), "-C", str(ROOT / "dot"), "build", "-o", str(out), "./cmd/dot"],
        env=env,
        check=True,
        capture_output=True,
        text=True,
        timeout=120,
    )
    return out
