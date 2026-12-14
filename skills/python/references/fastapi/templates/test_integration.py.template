import pytest
from fastapi.testclient import TestClient
from pydantic import SecretStr

from <package> import Settings, create_app


@pytest.mark.integration
def test_readiness_check(postgres_database_url: str) -> None:
    config = Settings(database_url=SecretStr(postgres_database_url), environment="test")

    with TestClient(create_app(config)) as client:
        response = client.get("/ready")

    assert response.status_code == 200
    assert response.json() == {"status": "ready", "database": "connected"}
