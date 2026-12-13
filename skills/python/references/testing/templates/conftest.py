"""Optional black-box boundary guard for tests/claims/."""

import pytest


@pytest.fixture
def monkeypatch() -> None:
    """Block internal monkeypatching inside black-box claim tests."""
    pytest.fail("Do not use monkeypatch in black-box claim tests; exercise public boundaries instead.")
