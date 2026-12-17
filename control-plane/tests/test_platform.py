"""Migrations, audit immutability, schema drift, management network restriction, rate limits, headers."""

import json
import os

import pytest
from alembic.autogenerate import compare_metadata
from alembic.migration import MigrationContext
from fastapi.testclient import TestClient
from sqlalchemy import text
from sqlalchemy.exc import DBAPIError

from flowshield_cp import audit
from flowshield_cp.db import get_engine
from flowshield_cp.main import create_app
from flowshield_cp.models import Base
from flowshield_cp.settings import get_settings
from flowshield_cp.snapshot.validate import validate_document

from .conftest import PASSWORD, make_admin

SCHEMA_DIR = os.environ.get("CP_SCHEMA_DIR", os.path.join(os.path.dirname(__file__), "..", "..", "configs", "schema", "v1"))


def test_models_match_migrations():
    with get_engine().connect() as c:
        diff = compare_metadata(MigrationContext.configure(c, opts={"compare_type": True}), Base.metadata)
    assert diff == [], diff


def test_roles_seeded(db):
    assert [r[0] for r in db.execute(text("SELECT name FROM roles ORDER BY id"))] == ["admin", "operator", "viewer"]


def test_audit_log_is_append_only(db):
    audit.record(db, action="test.event", actor_type="system", details={"password": "p", "nested": {"api_token": "t"}})
    db.commit()
    row = db.execute(text("SELECT details FROM audit_events")).scalar_one()
    assert row == {"password": "[REDACTED]", "nested": {"api_token": "[REDACTED]"}}
    for stmt in ("UPDATE audit_events SET action = 'x'", "DELETE FROM audit_events"):
        with pytest.raises(DBAPIError, match="append-only"):
            db.execute(text(stmt))
        db.rollback()


def test_check_constraints(db):
    with pytest.raises(DBAPIError):
        db.execute(text("INSERT INTO applications (name, display_name) VALUES ('Bad.Name', 'x')"))
    db.rollback()
    with pytest.raises(DBAPIError):
        db.execute(text("INSERT INTO application_hostnames (application_id, hostname) VALUES (1, 'UPPER.example')"))
    db.rollback()


def _fixtures(kind):
    d = os.path.join(SCHEMA_DIR, "fixtures", kind)
    return sorted(os.path.join(d, f) for f in os.listdir(d) if f.endswith(".json"))


@pytest.mark.parametrize("path", _fixtures("valid"), ids=os.path.basename)
def test_shared_valid_fixtures(path):
    with open(path) as f:
        _, errs = validate_document(json.load(f))
    assert not errs, errs


@pytest.mark.parametrize("path", _fixtures("invalid"), ids=os.path.basename)
def test_shared_invalid_fixtures(path):
    with open(path) as f:
        _, errs = validate_document(json.load(f))
    assert errs, "expected the fixture to be rejected"


def test_committed_json_schema_is_current(tmp_path):
    from flowshield_cp.cli import export_schema
    out = tmp_path / "s.json"
    export_schema(str(out))
    with open(os.path.join(SCHEMA_DIR, "gateway-snapshot.schema.json")) as f:
        committed = json.load(f)
    assert json.loads(out.read_text()) == committed, "run `make schema` to regenerate configs/schema/v1"


def test_management_network_restriction(monkeypatch):
    monkeypatch.setenv("CP_ALLOWED_CLIENT_CIDRS", "10.0.0.0/8")
    get_settings.cache_clear()
    with TestClient(create_app(), client=("203.0.113.7", 1234)) as c:
        assert c.get("/healthz").status_code == 403
    with TestClient(create_app(), client=("10.1.2.3", 1234)) as c:
        assert c.get("/healthz").status_code == 200


def test_forwarded_for_only_from_trusted_proxies(monkeypatch):
    monkeypatch.setenv("CP_ALLOWED_CLIENT_CIDRS", "10.0.0.0/8")
    monkeypatch.setenv("CP_TRUSTED_PROXIES", "10.9.9.9/32")
    get_settings.cache_clear()
    with TestClient(create_app(), client=("10.9.9.9", 1)) as c:
        assert c.get("/healthz", headers={"X-Forwarded-For": "203.0.113.5"}).status_code == 403
        assert c.get("/healthz", headers={"X-Forwarded-For": "10.0.0.5"}).status_code == 200
    with TestClient(create_app(), client=("10.1.1.1", 1)) as c:  # untrusted peer: header ignored
        assert c.get("/healthz", headers={"X-Forwarded-For": "203.0.113.5"}).status_code == 200


def test_login_rate_limit(monkeypatch):
    monkeypatch.setenv("CP_LOGIN_RATE_PER_MIN", "3")
    get_settings.cache_clear()
    make_admin("henry", "viewer")
    with TestClient(create_app(), client=("127.0.0.1", 1)) as c:
        codes = [c.post("/api/v1/auth/login", json={"username": "henry", "password": "x" * 12}).status_code for _ in range(5)]
        assert codes[:3] == [401, 401, 401] and codes[3:] == [429, 429]
        r = c.post("/api/v1/auth/login", json={"username": "henry", "password": PASSWORD})
        assert r.status_code == 429 and int(r.headers["retry-after"]) >= 1


def test_api_rate_limit_and_headers(monkeypatch):
    monkeypatch.setenv("CP_API_RATE_PER_SEC", "1")
    monkeypatch.setenv("CP_API_BURST", "2")
    get_settings.cache_clear()
    with TestClient(create_app(), client=("127.0.0.1", 1)) as c:
        codes = [c.get("/api/v1/applications").status_code for _ in range(4)]
        assert codes[:2] == [401, 401] and 429 in codes[2:]
        r = c.get("/healthz", headers={"X-Request-Id": "abc-123"})
        assert r.headers["x-request-id"] == "abc-123"
        assert r.headers["x-content-type-options"] == "nosniff" and r.headers["cache-control"] == "no-store"
        assert c.get("/healthz", headers={"X-Request-Id": "bad id\n"}).headers["x-request-id"] != "bad id\n"


def test_readiness_reports_database(client):
    assert client.get("/readyz").json() == {"status": "ready"}


def test_bootstrap_is_idempotent(monkeypatch, db):
    from flowshield_cp.cli import bootstrap
    monkeypatch.setenv("CP_BOOTSTRAP_ADMIN_USERNAME", "boot")
    monkeypatch.setenv("CP_BOOTSTRAP_ADMIN_PASSWORD", "Startup-Passphrase-77")
    monkeypatch.setenv("CP_BOOTSTRAP_GATEWAY_NAME", "dev-gateway")
    monkeypatch.setenv("CP_BOOTSTRAP_GATEWAY_TOKEN", "fsg_" + "x" * 40)
    get_settings.cache_clear()
    assert bootstrap() == 0 and bootstrap() == 0
    assert db.execute(text("SELECT count(*) FROM administrators")).scalar_one() == 1
    assert db.execute(text("SELECT count(*) FROM gateways")).scalar_one() == 1
    monkeypatch.setenv("CP_BOOTSTRAP_ADMIN_USERNAME", "weak")
    monkeypatch.setenv("CP_BOOTSTRAP_ADMIN_PASSWORD", "short")
    get_settings.cache_clear()
    assert bootstrap() == 2
