"""Authentication, sessions, lockout, password policy and RBAC."""

import json
from datetime import UTC, datetime, timedelta

import pytest
from sqlalchemy import select, update

from flowshield_cp import models as m
from flowshield_cp.security import hash_password, verify_password

from .conftest import PASSWORD, create_app_with, login, make_admin

L = "/api/v1/auth/login"


def test_password_hashing_is_argon2id():
    h = hash_password("s3cret-passphrase")
    assert h.startswith("$argon2id$") and "s3cret" not in h
    assert verify_password(h, "s3cret-passphrase") and not verify_password(h, "wrong") and not verify_password(None, "x")


def test_login_me_logout(client, db):
    make_admin("alice", "operator")
    r = client.post(L, json={"username": "ALICE", "password": PASSWORD})  # usernames are case-insensitive
    assert r.status_code == 200
    tok = r.json()["token"]
    assert tok.startswith("fss_") and r.json()["administrator"]["role"] == "operator"
    h = {"Authorization": f"Bearer {tok}"}
    assert client.get("/api/v1/auth/me", headers=h).json()["username"] == "alice"
    stored = db.scalars(select(m.AdminSession)).one()
    assert stored.token_hash != tok and tok not in stored.token_hash
    assert client.post("/api/v1/auth/logout", headers=h).status_code == 204
    assert client.get("/api/v1/auth/me", headers=h).status_code == 401


def test_bad_credentials_and_lockout(client, admin):
    make_admin("bob", "viewer")
    for _ in range(5):
        assert client.post(L, json={"username": "bob", "password": "nope-nope-nope"}).status_code == 401
    # Locked now, even with the right password.
    assert client.post(L, json={"username": "bob", "password": PASSWORD}).status_code == 401
    assert client.post(L, json={"username": "nobody", "password": PASSWORD}).status_code == 401
    ev = client.get("/api/v1/audit?action=auth.login", headers=admin).json()
    reasons = [e["details"].get("reason") for e in ev if e["actor_name"] == "bob"]
    assert reasons[0] == "locked" and reasons.count("bad_credentials") == 5
    assert all(PASSWORD not in json.dumps(e) for e in ev)
    # An administrator reset unlocks.
    bob = next(a for a in client.get("/api/v1/administrators", headers=admin).json() if a["username"] == "bob")
    client.patch(f"/api/v1/administrators/{bob['id']}", headers=admin, json={"password": "a-new-long-passphrase"})
    assert client.post(L, json={"username": "bob", "password": "a-new-long-passphrase"}).status_code == 200


def test_session_expiry_and_deactivation(client, db):
    make_admin("carol", "viewer")
    h = login(client, "carol")
    db.execute(update(m.AdminSession).values(expires_at=datetime.now(UTC) - timedelta(seconds=1)))
    db.commit()
    assert client.get("/api/v1/auth/me", headers=h).status_code == 401
    make_admin("dave", "viewer", active=False)
    assert client.post(L, json={"username": "dave", "password": PASSWORD}).status_code == 401


def test_password_change_revokes_other_sessions(client):
    make_admin("erin", "operator")
    h1, h2 = login(client, "erin"), login(client, "erin")
    r = client.post("/api/v1/auth/password", headers=h1, json={"current_password": PASSWORD, "new_password": "short"})
    assert r.status_code == 422
    r = client.post("/api/v1/auth/password", headers=h1, json={"current_password": "wrong", "new_password": "x" * 20})
    assert r.status_code == 400
    r = client.post("/api/v1/auth/password", headers=h1, json={"current_password": PASSWORD,
                                                                "new_password": "another-long-passphrase"})
    assert r.status_code == 204
    assert client.get("/api/v1/auth/me", headers=h1).status_code == 200
    assert client.get("/api/v1/auth/me", headers=h2).status_code == 401


def test_session_count_is_bounded(client, db, monkeypatch):
    from flowshield_cp.settings import get_settings
    monkeypatch.setenv("CP_MAX_SESSIONS_PER_ADMIN", "3")
    get_settings.cache_clear()
    make_admin("frank", "viewer")
    hs = [login(client, "frank") for _ in range(5)]
    alive = [client.get("/api/v1/auth/me", headers=h).status_code for h in hs]
    assert alive == [401, 401, 200, 200, 200]


@pytest.mark.parametrize("method,path,body,allowed", [
    ("GET", "/api/v1/applications", None, {"admin", "operator", "viewer"}),
    ("GET", "/api/v1/applications/shop/draft", None, {"admin", "operator", "viewer"}),
    ("GET", "/api/v1/gateways", None, {"admin", "operator", "viewer"}),
    ("POST", "/api/v1/applications/shop/publish", {}, {"admin", "operator"}),
    ("POST", "/api/v1/applications/shop/routes", {"name": "z", "path_prefix": "/z/"}, {"admin", "operator"}),
    ("PUT", "/api/v1/applications/shop/draft", "doc", {"admin", "operator"}),
    ("DELETE", "/api/v1/applications/shop", None, {"admin"}),
    ("POST", "/api/v1/gateways", {"name": "g1"}, {"admin"}),
    ("GET", "/api/v1/administrators", None, {"admin"}),
    ("POST", "/api/v1/administrators", {"username": "newbie", "password": "long-enough-pass-1", "role": "viewer"}, {"admin"}),
    ("GET", "/api/v1/audit", None, {"admin"}),
])
def test_role_matrix(client, method, path, body, allowed):
    from .conftest import shop_document
    make_admin("root", "admin")
    root = login(client, "root")
    create_app_with(client, root)
    for role in ("viewer", "operator", "admin"):
        if role != "admin":
            make_admin(f"u-{role}", role)
        h = root if role == "admin" else login(client, f"u-{role}")
        payload = shop_document() if body == "doc" else body
        r = client.request(method, path, headers=h, json=payload)
        if role in allowed:
            assert r.status_code not in (401, 403), (role, method, path, r.status_code, r.text)
        else:
            assert r.status_code == 403, (role, method, path, r.status_code)
        if r.status_code == 204 and method == "DELETE":  # recreate for the next role
            create_app_with(client, root)
    denied = client.get("/api/v1/audit?action=authz.denied", headers=root).json()
    assert len(denied) == 3 - len(allowed)


def test_unauthenticated_is_401(client):
    for path in ("/api/v1/applications", "/api/v1/gateways", "/api/v1/audit", "/api/v1/auth/me"):
        r = client.get(path)
        assert r.status_code == 401 and r.headers["www-authenticate"] == "Bearer"
    assert client.get("/api/v1/applications", headers={"Authorization": "Bearer fss_forged"}).status_code == 401


def test_last_admin_cannot_be_removed(client, admin, db):
    me = client.get("/api/v1/auth/me", headers=admin).json()
    r = client.patch(f"/api/v1/administrators/{me['id']}", headers=admin, json={"role": "viewer"})
    assert r.status_code == 409
    r = client.patch(f"/api/v1/administrators/{me['id']}", headers=admin, json={"is_active": False})
    assert r.status_code == 409


def test_password_policy_on_create(client, admin):
    r = client.post("/api/v1/administrators", headers=admin, json={"username": "gina", "password": "gina-gina-gina-1",
                                                                    "role": "viewer"})
    assert r.status_code == 422 and "username" in str(r.json())
    r = client.post("/api/v1/administrators", headers=admin, json={"username": "gina", "password": "aaaaaaaaaaaaaa",
                                                                    "role": "viewer"})
    assert r.status_code == 422
    r = client.post("/api/v1/administrators", headers=admin, json={"username": "gina", "password": "plenty-of-entropy-42",
                                                                    "role": "viewer"})
    assert r.status_code == 201
    assert client.post("/api/v1/administrators", headers=admin, json={"username": "GINA", "password": "plenty-of-entropy-42",
                                                                       "role": "viewer"}).status_code == 409
