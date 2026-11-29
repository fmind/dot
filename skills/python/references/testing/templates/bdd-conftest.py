# Copy to tests/bdd/conftest.py alongside tests/bdd/test_features.py (`scenarios(".")`).
from typing import Protocol

import allure
import pytest


class _Named(Protocol):
    name: str


class _Scenario(Protocol):
    rule: _Named | None


# Run after allure-pytest-bdd registers the scenario so dynamic.story attaches to it.
@pytest.hookimpl(trylast=True)
def pytest_bdd_before_scenario(scenario: _Scenario) -> None:
    if scenario.rule:
        allure.dynamic.story(scenario.rule.name)


def pytest_bdd_step_func_lookup_error(request: pytest.FixtureRequest, step: _Named) -> None:
    if request.node.get_closest_marker("wip"):
        pytest.skip(f"WIP step not yet implemented: {step.name}")
