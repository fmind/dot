"""Optional black-box boundary guard for tests/claims/."""

from __future__ import annotations

import pytest


@pytest.fixture
def monkeypatch() -> None:
    pytest.fail("Do not use monkeypatch in black-box claim tests; exercise public boundaries instead.")
