"""Gateway registration, authentication, snapshot pull (ETag), heartbeats and acknowledgements."""

import hashlib
import json
import re

from flowshield_cp.snapshot.validate import validate_document

from .conftest import create_app_with, shop_document

A = "/api/v1/applications"
G = "/api/v1/gateway"


def _gateway(client, admin, apps=("shop",), name="edge"):
    r = client.post("/api/v1/gateways", headers=admin, json={"name": name, "applications": list(apps)})
    assert r.status_code == 201, r.text
    return {"Authorization": f"Bearer {r.json()['token']}"}, r.json()


def raw_config_bytes(body: bytes) -> bytes:
    """The exact bytes of the "config" member, as the gateway hashes them."""
    i = body.index(b'"config":') + len(b'"config":')
    return body[i:-1]


def test_full_distribution_protocol(client, admin, operator, db):
    create_app_with(client, operator)
    gw, created = _gateway(client, admin)
    assert created["token"].startswith("fsg_") and created["token_hint"] == created["token"][:8]

    r = client.post(f"{G}/register", headers=gw, json={"instance_id": "gw-1", "gateway_version": "dev", "schema_versions": ["1"]})
    assert r.status_code == 200 and r.json()["gateway"] == "edge"
    assert client.get(f"{G}/config", headers=gw).status_code == 204  # nothing published yet

    client.post(f"{A}/shop/publish", headers=operator, json={})
    r = client.get(f"{G}/config", headers=gw)
    assert r.status_code == 200
    env = json.loads(r.content)
    rev = env["revision"]
    assert r.headers["etag"] == f'"{rev}"'
    assert hashlib.sha256(raw_config_bytes(r.content)).hexdigest() == rev, "revision must be the hash of the exact bytes"
    assert env["schema_version"] == "1" and env["applications"] == [{"name": "shop", "version": 1}]
    cfg, errs = validate_document(env["config"])
    assert not errs, errs
    assert env["config"]["unmatched_route"] == "reject"  # no default application on this gateway

    assert client.get(f"{G}/config", headers={**gw, "If-None-Match": f'"{rev}"'}).status_code == 304
    client.post(f"{G}/ack", headers=gw, json={"instance_id": "gw-1", "revision": rev, "result": "applied"})
    client.post(f"{G}/heartbeat", headers=gw, json={"instance_id": "gw-1", "active_revision": rev, "config_source": "control_plane"})
    info = client.get("/api/v1/gateways/edge", headers=operator).json()
    inst = info["instances"][0]
    assert info["published_revision"] == rev
    assert inst["in_sync"] and inst["online"] and inst["last_ack_result"] == "applied" and inst["status"] == "ok"

    # A new version changes the revision; a rejection is recorded.
    client.post(f"{A}/shop/routes", headers=operator, json={"name": "new", "path_prefix": "/new/"})
    client.post(f"{A}/shop/publish", headers=operator, json={})
    r = client.get(f"{G}/config", headers={**gw, "If-None-Match": f'"{rev}"'})
    rev2 = json.loads(r.content)["revision"]
    assert r.status_code == 200 and rev2 != rev
    client.post(f"{G}/ack", headers=gw, json={"instance_id": "gw-1", "revision": rev2, "result": "rejected",
                                             "error": "upstream host not allowed"})
    inst = client.get("/api/v1/gateways/edge", headers=operator).json()["instances"][0]
    assert inst["last_ack_result"] == "rejected" and not inst["in_sync"]
    audit = client.get("/api/v1/audit?action=gateway.config_rejected", headers=admin).json()
    assert audit and audit[0]["outcome"] == "failure" and audit[0]["actor_type"] == "gateway"


def test_gateway_authentication(client, admin, operator):
    create_app_with(client, operator)
    gw, _ = _gateway(client, admin)
    assert client.get(f"{G}/config").status_code == 401
    assert client.get(f"{G}/config", headers={"Authorization": "Bearer fsg_wrong"}).status_code == 401
    # Administrator sessions cannot pull configuration and gateway credentials cannot use the admin API.
    assert client.get(f"{G}/config", headers=admin).status_code == 401
    assert client.get(A, headers=gw).status_code == 401
    # Rotation invalidates the old credential; disabling blocks the gateway.
    new = client.post("/api/v1/gateways/edge/rotate-token", headers=admin).json()["token"]
    assert client.get(f"{G}/config", headers=gw).status_code == 401
    gw2 = {"Authorization": f"Bearer {new}"}
    assert client.get(f"{G}/config", headers=gw2).status_code == 204
    client.patch("/api/v1/gateways/edge", headers=admin, json={"is_enabled": False})
    assert client.get(f"{G}/config", headers=gw2).status_code == 401


def test_credentials_are_stored_hashed(client, admin, db):
    from sqlalchemy import select

    from flowshield_cp import models as m
    _, created = _gateway(client, admin, apps=())
    row = db.scalars(select(m.Gateway)).one()
    assert row.token_hash == hashlib.sha256(created["token"].encode()).hexdigest()
    assert created["token"] not in json.dumps(client.get("/api/v1/gateways", headers=admin).json())
    for e in client.get("/api/v1/audit", headers=admin).json():
        assert created["token"] not in json.dumps(e)


def test_multi_application_gateway(client, admin, operator):
    create_app_with(client, operator)
    blog = {"hostnames": ["blog.example.com"], "upstreams": [{"name": "web", "url": "http://blog.internal:80"}]}
    create_app_with(client, operator, name="blog", document=blog)
    default = {"upstreams": [{"name": "legacy", "url": "http://legacy.internal:8080"}],
               "routes": [{"name": "api", "path_prefix": "/api/"}]}
    create_app_with(client, operator, name="legacy", document=default)
    for a in ("shop", "blog", "legacy"):
        assert client.post(f"{A}/{a}/publish", headers=operator, json={}).status_code == 201
    gw, _ = _gateway(client, admin, apps=("shop", "blog", "legacy"))
    env = json.loads(client.get(f"{G}/config", headers=gw).content)
    cfg = env["config"]
    assert cfg["unmatched_route"] == "default" and cfg["default_workload"] == "legacy.default"
    assert cfg["upstreams"][0]["name"] == "legacy.legacy", "the default application's upstream receives unmatched requests"
    assert {r["name"] for r in cfg["routes"]} >= {"shop._default", "blog._default", "legacy.api"}
    assert not validate_document(cfg)[1]
    assert [a["name"] for a in env["applications"]] == ["blog", "legacy", "shop"]

    # A second application without hostnames on the same gateway is refused.
    create_app_with(client, operator, name="other", document={"upstreams": [{"name": "x", "url": "http://x.internal"}]})
    client.post(f"{A}/other/publish", headers=operator, json={})
    r = client.put("/api/v1/gateways/edge/applications", headers=admin, json=["shop", "blog", "legacy", "other"])
    assert r.status_code == 422 and "at most one application without hostnames" in str(r.json())
    # ... and so is publishing a version that would create that conflict.
    client.put("/api/v1/gateways/edge/applications", headers=admin, json=["shop", "blog", "legacy"])
    doc = shop_document(hostnames=[])
    client.put(f"{A}/shop/draft", headers=operator, json=doc)
    r = client.post(f"{A}/shop/publish", headers=operator, json={})
    assert r.status_code == 422 and "gateway edge" in str(r.json())


def test_instances_bounded_and_validated(client, admin, operator):
    gw, _ = _gateway(client, admin, apps=())
    assert client.post(f"{G}/register", headers=gw, json={"instance_id": "bad id"}).status_code == 422
    assert client.post(f"{G}/register", headers=gw, json={"instance_id": "x", "schema_versions": ["2"]}).status_code == 422
    for i in range(5):
        client.post(f"{G}/heartbeat", headers=gw, json={"instance_id": f"gw-{i}"})
    assert len(client.get("/api/v1/gateways/edge", headers=operator).json()["instances"]) == 5
    snap = client.get("/api/v1/gateways/edge/snapshot", headers=operator)
    assert snap.status_code == 404
    assert re.match(r"^fsg_", client.post("/api/v1/gateways/edge/rotate-token", headers=admin).json()["token"])
