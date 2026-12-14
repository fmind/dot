"""Scoped Secret Injection

Black-box verification of `with-secret` environment injection, presence checks, and fail-closed guards.
"""

from __future__ import annotations

import json
import sys
from pathlib import Path
from typing import TYPE_CHECKING

import pytest
from pytest_claims import claim, masked, record, step

if TYPE_CHECKING:
    from tests.claims.conftest import RunCli


def _write_secret(home: Path, name: str, payload: bytes, mode: int = 0o600, dir_mode: int = 0o700) -> Path:
    secrets_dir = home / ".config/dot/secrets"
    secrets_dir.mkdir(parents=True, exist_ok=True)
    secrets_dir.chmod(dir_mode)
    target = secrets_dir / name
    target.write_bytes(payload)
    target.chmod(mode)
    return target


@claim(id="SEC-INJECT", tags=("secrets", "security", "cli"))
def test_with_secret_injects_validated_secret_and_checks_presence(run_with_secret: RunCli, clean_home: Path) -> None:
    """`with-secret` injects a `0600` file or env secret into the child process only and checks presence without leaking values."""
    file_secret = "synth-file-secret-alpha-9182"
    env_secret = "synth-env-secret-beta-4471"
    _write_secret(clean_home, "DEMO_FILE_KEY", f"{file_secret}\n".encode(), mode=0o600)

    with step("Run child command with file-backed secret injected into env only, never argv"):
        child_script = (
            "import json, os, sys; print(json.dumps({'val': os.environ['DEMO_FILE_KEY'], 'argv': sys.argv[1:]}))"
        )
        proc = run_with_secret(
            "DEMO_FILE_KEY",
            "--",
            sys.executable,
            "-c",
            child_script,
            "--flag",
            "two words",
            env={"DEMO_FILE_KEY": None},
        )
        assert proc.returncode == 0, proc.stderr
        payload = json.loads(proc.stdout)
        assert payload["val"] == file_secret
        assert payload["argv"] == ["--flag", "two words"]
        assert file_secret not in proc.stderr

    with step("Verify --check reports file and env readiness without printing secret values"):
        check = run_with_secret(
            "--check",
            "DEMO_FILE_KEY",
            "DEMO_ENV_KEY",
            env={"DEMO_FILE_KEY": None, "DEMO_ENV_KEY": env_secret},
        )
        assert check.returncode == 0, check.stderr
        assert check.stdout == "DEMO_FILE_KEY: ok (file)\nDEMO_ENV_KEY: ok (env)\n"
        assert check.stderr == ""
        assert file_secret not in check.stdout
        assert env_secret not in check.stdout

    record(
        "Injected secret into child env and verified redacted presence check",
        file_secret=masked(file_secret),
        env_secret=masked(env_secret),
        check_exit_code=0,
    )


@claim(id="SEC-REFUSE", tags=("secrets", "security", "cli"))
@pytest.mark.parametrize(
    ("case", "expected_code", "err_fragment"),
    [
        ("invalid_name", 2, "uppercase environment variable name"),
        ("retired_pypi_token", 2, "Trusted Publishing"),
        ("loose_file_mode", 1, "chmod 600"),
        ("loose_dir_mode", 1, "chmod 700"),
        ("symlink_secret", 1, "chmod 600"),
        ("empty_env_no_fallback", 1, "no personal fallback"),
        ("multiline_payload", 1, "line break"),
        ("headless_set", 1, "interactive terminal required"),
    ],
)
def test_with_secret_refuses_unsafe_inputs_and_permissions(
    run_with_secret: RunCli,
    clean_home: Path,
    case: str,
    expected_code: int,
    err_fragment: str,
) -> None:
    """`with-secret` fails closed on invalid names, retired tokens, loose permissions, symlinks, malformed payloads, and headless `--set`."""
    secret_val = "synth-refused-secret-7731"

    if case == "invalid_name":
        res = run_with_secret("bad-name", sys.executable, "-V")
    elif case == "retired_pypi_token":
        res = run_with_secret("UV_PUBLISH_TOKEN", sys.executable, "-V")
    elif case == "loose_file_mode":
        _write_secret(clean_home, "DEMO_KEY", f"{secret_val}\n".encode(), mode=0o644)
        res = run_with_secret("DEMO_KEY", sys.executable, "-V", env={"DEMO_KEY": None})
    elif case == "loose_dir_mode":
        _write_secret(clean_home, "DEMO_KEY", f"{secret_val}\n".encode(), mode=0o600, dir_mode=0o755)
        res = run_with_secret("DEMO_KEY", sys.executable, "-V", env={"DEMO_KEY": None})
    elif case == "symlink_secret":
        outside = clean_home / "outside.txt"
        outside.write_text(f"{secret_val}\n", encoding="utf-8")
        secrets_dir = clean_home / ".config/dot/secrets"
        secrets_dir.mkdir(parents=True, exist_ok=True)
        secrets_dir.chmod(0o700)
        (secrets_dir / "DEMO_KEY").symlink_to(outside)
        res = run_with_secret("DEMO_KEY", sys.executable, "-V", env={"DEMO_KEY": None})
    elif case == "empty_env_no_fallback":
        _write_secret(clean_home, "DEMO_KEY", f"{secret_val}\n".encode(), mode=0o600)
        res = run_with_secret("DEMO_KEY", sys.executable, "-V", env={"DEMO_KEY": ""})
    elif case == "multiline_payload":
        _write_secret(clean_home, "DEMO_KEY", b"line-one\nline-two\n", mode=0o600)
        res = run_with_secret("DEMO_KEY", sys.executable, "-V", env={"DEMO_KEY": None})
    else:
        res = run_with_secret("--set", "DEMO_KEY")

    assert res.returncode == expected_code, res.stdout + res.stderr
    assert err_fragment in res.stderr
    assert secret_val not in res.stdout
    assert secret_val not in res.stderr

    record("Refused unsafe secret invocation without leaking value", secret=masked(secret_val))
