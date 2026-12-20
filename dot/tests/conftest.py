"""Expose shared test isolation fixtures for CLI package tests."""

import os
import sys

sys.dont_write_bytecode = True

from pathlib import Path  # noqa: E402

import pytest  # noqa: E402
from hypothesis import settings as hypothesis_settings  # noqa: E402

from fmind_dot import auth_probes as _auth_probes  # noqa: E402
from repo_helpers import (  # noqa: E402
    isolated_dot_config,
    isolated_git,
    isolated_home,
    isolated_terminal,
    native_chezmoi,
    plain_terminal,
)

hypothesis_settings.register_profile("ci", max_examples=50, database=None, deadline=None, derandomize=True)
hypothesis_settings.register_profile("dev", max_examples=50, database=None, deadline=None, derandomize=False)
hypothesis_settings.load_profile(os.getenv("HYPOTHESIS_PROFILE", "ci" if os.getenv("CI") else "dev"))


@pytest.fixture(autouse=True)
def isolated_gce(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    """Point GCE DMI detection at an isolated missing path unless a test overrides it."""
    monkeypatch.setattr(_auth_probes, "GCE_DMI_PRODUCT_PATH", tmp_path / "no-dmi")


__all__ = [
    "isolated_dot_config",
    "isolated_gce",
    "isolated_git",
    "isolated_home",
    "isolated_terminal",
    "native_chezmoi",
    "plain_terminal",
]
