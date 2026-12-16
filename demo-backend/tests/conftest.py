from __future__ import annotations

import httpx
import pytest

from demo_backend.app import Runtime, create_app
from demo_backend.config import Settings


@pytest.fixture
def anyio_backend() -> str:
    return "asyncio"


FAST = dict(light_ms=0, slow_ms=1, db_query_ms=1, contention_ms=1, downstream_ms=1,
            booking_write_ms=0, cpu_iterations=10)


@pytest.fixture
def make_client():
    """Factory: build an app with settings overrides and return (client, runtime)."""
    runtimes: list[Runtime] = []

    def factory(**overrides) -> tuple[httpx.AsyncClient, Runtime]:
        settings = Settings(**{"env": "development", **FAST, **overrides})
        rt = Runtime(settings)
        app = create_app(settings, rt)
        client = httpx.AsyncClient(transport=httpx.ASGITransport(app=app), base_url="http://test")
        runtimes.append(rt)
        return client, rt

    yield factory
    for rt in runtimes:
        rt.executor.shutdown(wait=True)
