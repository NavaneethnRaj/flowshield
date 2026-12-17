"""Test fixtures. The suite runs against a real PostgreSQL (CP_TEST_DATABASE_URL):
migrations, constraints, triggers and row locks are part of what is tested."""

import os

import pytest

DB_URL = os.environ.get("CP_TEST_DATABASE_URL")
if not DB_URL:
    raise RuntimeError("CP_TEST_DATABASE_URL is required (run `make test-control-plane`)")
os.environ["CP_DATABASE_URL"] = DB_URL
os.environ.setdefault("CP_API_RATE_PER_SEC", "10000")
os.environ.setdefault("CP_API_BURST", "10000")
os.environ.setdefault("CP_LOGIN_RATE_PER_MIN", "100000")
os.environ.setdefault("CP_GATEWAY_RATE_PER_SEC", "10000")
os.environ.setdefault("CP_GATEWAY_BURST", "10000")
os.environ.setdefault("CP_ENV", "test")

from alembic import command  # noqa: E402
from alembic.config import Config  # noqa: E402
from fastapi.testclient import TestClient  # noqa: E402
from sqlalchemy import select, text  # noqa: E402

from flowshield_cp import models as m  # noqa: E402
from flowshield_cp import services  # noqa: E402
from flowshield_cp.db import _factory, get_engine  # noqa: E402
from flowshield_cp.main import create_app  # noqa: E402
from flowshield_cp.security import hash_password  # noqa: E402
from flowshield_cp.settings import get_settings  # noqa: E402

HERE = os.path.dirname(__file__)
ALEMBIC_INI = os.path.join(HERE, "..", "alembic.ini")
PASSWORD = "correct-horse-battery-staple"
TABLES = ["audit_events", "gateway_sync_events", "gateway_instances", "gateway_applications", "gateways", "routes",
          "workload_budgets", "workloads", "budgets", "protection_policies", "upstreams", "application_hostnames",
          "config_versions", "applications", "admin_sessions", "administrators"]


def alembic_cfg() -> Config:
    cfg = Config(ALEMBIC_INI)
    cfg.attributes["database_url"] = DB_URL
    return cfg


@pytest.fixture(scope="session", autouse=True)
def migrated():
    cfg = alembic_cfg()
    command.downgrade(cfg, "base")
    command.upgrade(cfg, "head")
    yield


@pytest.fixture(autouse=True)
def clean(migrated):
    with get_engine().begin() as c:
        c.execute(text(f"TRUNCATE {', '.join(TABLES)} RESTART IDENTITY CASCADE"))
    services._cache = services._SnapshotCache()
    get_settings.cache_clear()
    yield


@pytest.fixture
def db():
    s = _factory()()
    yield s
    s.close()


@pytest.fixture
def client():
    with TestClient(create_app(), client=("127.0.0.1", 50000)) as c:
        yield c


def make_admin(username: str, role: str, password: str = PASSWORD, active: bool = True) -> int:
    with _factory()() as s:
        r = s.scalars(select(m.Role).where(m.Role.name == role)).one()
        a = m.Administrator(username=username, password_hash=hash_password(password), role_id=r.id, is_active=active)
        s.add(a)
        s.commit()
        return a.id


def login(client, username: str, password: str = PASSWORD) -> dict:
    r = client.post("/api/v1/auth/login", json={"username": username, "password": password})
    assert r.status_code == 200, r.text
    return {"Authorization": f"Bearer {r.json()['token']}"}


@pytest.fixture
def admin(client):
    make_admin("root", "admin")
    return login(client, "root")


@pytest.fixture
def operator(client):
    make_admin("ops", "operator")
    return login(client, "ops")


@pytest.fixture
def viewer(client):
    make_admin("watcher", "viewer")
    return login(client, "watcher")


def shop_document(**over) -> dict:
    doc = {
        "hostnames": ["shop.example.com"],
        "upstreams": [{"name": "api", "url": "http://shop-api.internal:8000", "default": True, "request_timeout": "15s",
                       "max_concurrency": 100, "concurrency": {"algorithm": "gradient", "latency_target": "250ms"}}],
        "policies": [{"name": "interactive", "admission": "queue", "queue": {"max_length": 100, "max_wait": "250ms"},
                      "priority": "high"}],
        "budgets": [{"name": "db", "max_concurrency": 20}],
        "workloads": [{"name": "web", "policy": "interactive", "default": True},
                      {"name": "checkout", "policy": "interactive", "budgets": [{"name": "db", "cost": 2}]}],
        "routes": [{"name": "checkout", "path_prefix": "/checkout/", "methods": ["POST"], "workload": "checkout"},
                   {"name": "event", "path": "/events/{id}", "upstream": "api"}],
    }
    doc.update(over)
    return doc


def create_app_with(client, headers, name="shop", document=None) -> dict:
    r = client.post("/api/v1/applications", headers=headers,
                    json={"name": name, "display_name": name.title(), "document": document or shop_document()})
    assert r.status_code == 201, r.text
    return r.json()
