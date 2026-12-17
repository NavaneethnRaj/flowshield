"""Application registration and the configuration lifecycle (draft → validate → publish → rollback)."""

from sqlalchemy import func, select

from flowshield_cp import models as m

from .conftest import create_app_with, shop_document

A = "/api/v1/applications"


def test_register_configure_publish_and_history(client, operator, db):
    app = create_app_with(client, operator)
    assert app["active_version"] is None and app["unpublished_changes"] and app["hostnames"] == ["shop.example.com"]

    # Per-entity editing of the draft.
    r = client.post(f"{A}/shop/upstreams", headers=operator, json={"name": "reports", "url": "http://reports.internal:9000",
                                                                    "circuit_breaker": {"failure_ratio": 0.3}})
    assert r.status_code == 201, r.text
    r = client.post(f"{A}/shop/routes", headers=operator, json={"name": "reports", "path_prefix": "/reports/",
                                                                 "upstream": "reports", "rate_limit": {"rps": 5, "burst": 10}})
    assert r.status_code == 201, r.text
    assert [u["name"] for u in client.get(f"{A}/shop/upstreams", headers=operator).json()] == ["api", "reports"]

    v = client.post(f"{A}/shop/validate", headers=operator).json()
    assert v["valid"], v
    names = [r["name"] for r in v["compiled"]["routes"]]
    assert names == ["shop.checkout", "shop.event", "shop.reports", "shop._default"]
    assert all(r["hosts"] == ["shop.example.com"] for r in v["compiled"]["routes"])

    r = client.post(f"{A}/shop/publish", headers=operator, json={"comment": "first"})
    assert r.status_code == 201, r.text
    assert r.json()["version"] == 1 and r.json()["active"]
    assert client.get(f"{A}/shop", headers=operator).json()["unpublished_changes"] is False

    # Change → v2.
    r = client.put(f"{A}/shop/routes/reports", headers=operator, json={"name": "reports", "path_prefix": "/r/", "upstream": "reports"})
    assert r.status_code == 200, r.text
    assert client.get(f"{A}/shop", headers=operator).json()["unpublished_changes"] is True
    assert client.post(f"{A}/shop/publish", headers=operator, json={}).json()["version"] == 2

    hist = client.get(f"{A}/shop/versions", headers=operator).json()
    assert [(h["version"], h["active"]) for h in hist] == [(2, True), (1, False)]
    d = client.get(f"{A}/shop/versions/1/diff/2", headers=operator).json()["changes"]
    assert d == [{"path": "routes[reports].path_prefix", "change": "modified", "old": "/reports/", "new": "/r/"},
                 {"path": "routes[reports].rate_limit", "change": "removed", "old": {"rps": 5.0, "burst": 10}}]
    full = client.get(f"{A}/shop/versions/1", headers=operator).json()
    assert full["content"]["routes"][2]["path_prefix"] == "/reports/" and "upstreams" in full["compiled"]

    # Versions are immutable rows: exactly two, one active.
    assert db.scalar(select(func.count()).select_from(m.ConfigVersion)) == 2


def test_rollback_publishes_copy_and_restores_draft(client, operator):
    create_app_with(client, operator)
    client.post(f"{A}/shop/publish", headers=operator, json={})
    client.delete(f"{A}/shop/routes/event", headers=operator)
    v2 = client.post(f"{A}/shop/publish", headers=operator, json={}).json()
    assert v2["version"] == 2

    r = client.post(f"{A}/shop/rollback", headers=operator, json={"version": 1})
    assert r.status_code == 201, r.text
    v3 = r.json()
    assert v3["version"] == 3 and v3["rolled_back_from"] == 1 and v3["active"]
    assert v3["content_hash"] == client.get(f"{A}/shop/versions/1", headers=operator).json()["content_hash"]
    draft = client.get(f"{A}/shop/draft", headers=operator).json()
    assert [r["name"] for r in draft["document"]["routes"]] == ["checkout", "event"]
    assert draft["unpublished_changes"] is False
    assert client.post(f"{A}/shop/rollback", headers=operator, json={"version": 9}).status_code == 404


def test_invalid_configuration_is_rejected_before_activation(client, operator, admin, db):
    create_app_with(client, operator)
    assert client.post(f"{A}/shop/publish", headers=operator, json={}).status_code == 201
    # Semantic error only the snapshot rules catch: limits out of order.
    r = client.put(f"{A}/shop/upstreams/api", headers=operator, json={
        "name": "api", "url": "http://shop-api.internal:8000", "default": True,
        "concurrency": {"algorithm": "aimd", "min_limit": 50, "initial_limit": 10, "max_limit": 20}})
    assert r.status_code == 200
    v = client.post(f"{A}/shop/validate", headers=operator).json()
    assert not v["valid"] and any("min_limit" in e for e in v["errors"])
    r = client.post(f"{A}/shop/publish", headers=operator, json={})
    assert r.status_code == 422 and any("min_limit" in e for e in r.json()["detail"]["errors"])
    app = client.get(f"{A}/shop", headers=operator).json()
    assert app["active_version"] == 1, "the active version must not change"
    assert db.scalar(select(func.count()).select_from(m.ConfigVersion)) == 1
    ev = client.get("/api/v1/audit?action=config.publish", headers=admin).json()
    assert [e["outcome"] for e in ev] == ["failure", "success"]


def test_link_local_and_disallowed_upstreams_are_rejected(client, operator):
    doc = shop_document()
    doc["upstreams"][0]["url"] = "http://169.254.169.254/latest"
    create_app_with(client, operator, document=doc)
    r = client.post(f"{A}/shop/publish", headers=operator, json={})
    assert r.status_code == 422 and "link-local" in str(r.json())
    for bad in ("http://u:p@x.internal", "ftp://x.internal", "http://x.internal/?a=1"):
        doc["upstreams"][0]["url"] = bad
        client.put(f"{A}/shop/draft", headers=operator, json=doc)
        assert client.post(f"{A}/shop/publish", headers=operator, json={}).status_code == 422, bad


def test_upstream_allowlist(client, operator, monkeypatch):
    from flowshield_cp.settings import get_settings
    monkeypatch.setenv("CP_ALLOWED_UPSTREAM_HOSTS", "shop-api.internal")
    get_settings.cache_clear()
    create_app_with(client, operator)
    assert client.post(f"{A}/shop/publish", headers=operator, json={}).status_code == 201
    client.post(f"{A}/shop/upstreams", headers=operator, json={"name": "evil", "url": "http://evil.example"})
    client.post(f"{A}/shop/routes", headers=operator, json={"name": "x", "path_prefix": "/x/", "upstream": "evil"})
    r = client.post(f"{A}/shop/publish", headers=operator, json={})
    assert r.status_code == 422 and "allowed upstream hosts" in str(r.json())


def test_draft_referential_integrity_and_conflicts(client, operator):
    create_app_with(client, operator)
    r = client.delete(f"{A}/shop/budgets/db", headers=operator)
    assert r.status_code == 409 and "unknown budget" in str(r.json())
    r = client.post(f"{A}/shop/routes", headers=operator, json={"name": "x", "path_prefix": "/x", "upstream": "ghost"})
    assert r.status_code == 422
    assert client.post(f"{A}/shop/routes", headers=operator, json={"name": "checkout", "path_prefix": "/c"}).status_code == 409
    r = client.post(f"{A}/shop/routes", headers=operator, json={"name": "both", "path": "/a", "path_prefix": "/a"})
    assert r.status_code == 422
    # Hostnames belong to exactly one application.
    r = client.post(A, headers=operator, json={"name": "other", "display_name": "Other",
                                               "document": shop_document()})
    assert r.status_code == 409 and "hostname" in r.json()["detail"]
    # Optimistic concurrency on the draft and on publish.
    rev = client.get(f"{A}/shop/draft", headers=operator).json()["draft_revision"]
    assert client.put(f"{A}/shop/draft?expected_draft_revision={rev + 5}", headers=operator,
                      json=shop_document()).status_code == 409
    assert client.post(f"{A}/shop/publish", headers=operator, json={"expected_draft_revision": rev + 5}).status_code == 409
    assert client.post(f"{A}/shop/publish", headers=operator, json={"expected_draft_revision": rev}).status_code == 201


def test_draft_roundtrip_preserves_document(client, operator):
    doc = shop_document(protection_mode="observe")
    doc["upstreams"].append({"name": "slow", "url": "https://slow.internal", "dial_timeout": "1500ms",
                             "tls_server_name": "slow.example", "rate_limit": {"rps": 10, "burst": 20}})
    doc["routes"].append({"name": "big", "path_prefix": "/upload/", "upstream": "slow", "max_request_body_bytes": "1MiB",
                          "headers": {"X-Tier": "partner"}, "header_source": "trusted_proxy"})
    create_app_with(client, operator, document=doc)
    got = client.get(f"{A}/shop/draft", headers=operator).json()["document"]
    assert got["protection_mode"] == "observe"
    assert got["upstreams"][1] == {"name": "slow", "url": "https://slow.internal", "default": False, "preserve_host": False,
                                   "dial_timeout": "1500ms", "tls_server_name": "slow.example",
                                   "rate_limit": {"rps": 10.0, "burst": 20}}
    assert got["routes"][2]["max_request_body_bytes"] == 1 << 20
    v = client.post(f"{A}/shop/validate", headers=operator).json()
    assert v["valid"], v
    # Observe mode reaches every concurrency scope.
    assert v["compiled"]["upstreams"][0]["concurrency"]["mode"] == "observe"


def test_application_without_upstream_cannot_publish(client, operator):
    r = client.post(A, headers=operator, json={"name": "empty", "display_name": "Empty"})
    assert r.status_code == 201
    r = client.post(f"{A}/empty/publish", headers=operator, json={})
    assert r.status_code == 422 and "at least one upstream" in str(r.json())


def test_delete_application_rules(client, operator, admin):
    create_app_with(client, operator)
    client.post(f"{A}/shop/publish", headers=operator, json={})
    assert client.delete(f"{A}/shop", headers=operator).status_code == 403
    client.post("/api/v1/gateways", headers=admin, json={"name": "edge", "applications": ["shop"]})
    assert client.delete(f"{A}/shop", headers=admin).status_code == 409
    client.put("/api/v1/gateways/edge/applications", headers=admin, json=[])
    assert client.delete(f"{A}/shop", headers=admin).status_code == 204
    assert client.get(f"{A}/shop", headers=admin).status_code == 404
