"""Opt-in integration-test fixtures."""

from collections.abc import Generator

import pytest
from testcontainers.community.postgres import PostgresContainer

# Digest-pinned so integration runs are reproducible; refresh the tag and digest with upgrade-tools.
POSTGRES_IMAGE = "postgres:18.7-alpine@sha256:8b91ad9fee480dd9c050dd82285299bd6922db2a7cf19afb00fdb936ec561ce5"


@pytest.fixture(scope="session")
def postgres_database_url() -> Generator[str]:
    """Start PostgreSQL only for tests that request this fixture."""
    with PostgresContainer(POSTGRES_IMAGE, driver="asyncpg") as postgres:
        yield postgres.get_connection_url()
