"""Opt-in integration-test fixtures."""

from collections.abc import Generator

import pytest
from testcontainers.community.postgres import PostgresContainer

# Digest-pinned so integration runs are reproducible. Refresh the tag and digest with upgrade-tools.
POSTGRES_IMAGE = "pgvector/pgvector:0.8.7-pg18@sha256:38681dc6eaf55308e2a4c6de392d131652dcfac70e1263e35cd9b5ea3fe39782"


@pytest.fixture(scope="session")
def postgres_database_url() -> Generator[str]:
    """Start PostgreSQL only for tests that request this fixture."""
    with PostgresContainer(POSTGRES_IMAGE, driver="asyncpg") as postgres:
        yield postgres.get_connection_url()
