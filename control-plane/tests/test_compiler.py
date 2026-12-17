"""Compiler: namespacing, host binding, default application, observe mode, canonical envelope."""

import hashlib
import json

import pytest

from flowshield_cp.compiler import assemble, compile_application, envelope
from flowshield_cp.snapshot.validate import validate_document
from flowshield_cp.spec import ApplicationDocument

from .conftest import shop_document


def test_fragment_is_namespaced_and_host_bound():
    f = compile_application("shop", ApplicationDocument.model_validate(shop_document()))
    assert [u["name"] for u in f["upstreams"]] == ["shop.api"]
    assert f["upstreams"][0]["concurrency"] == {"algorithm": "gradient", "max_limit": 100, "latency_target": "250ms"}
    routes = {r["name"]: r for r in f["routes"]}
    assert routes["shop.checkout"]["workload"] == "shop.checkout" and routes["shop.event"]["workload"] == "shop.web"
    assert routes["shop._default"] == {"name": "shop._default", "path_prefix": "/", "hosts": ["shop.example.com"],
                                       "upstream": "shop.api", "workload": "shop.web"}
    assert {w["name"] for w in f["workloads"]} == {"shop.web", "shop.checkout"}
    assert f["workloads"][1]["budgets"] == [{"name": "shop.db", "cost": 2}]
    assert not validate_document(assemble([("shop", f)]))[1]


def test_implicit_default_workload_and_default_application():
    doc = ApplicationDocument.model_validate({"upstreams": [{"name": "a", "url": "http://a.internal"}],
                                              "routes": [{"name": "x", "path_prefix": "/x/"}]})
    f = compile_application("legacy", doc)
    assert f["default_workload"] == "legacy.default" and {"name": "legacy.default"} in f["workloads"]
    cfg = assemble([("legacy", f)])
    assert cfg["unmatched_route"] == "default" and cfg["default_workload"] == "legacy.default"
    assert "hosts" not in cfg["routes"][0]


def test_two_default_applications_conflict():
    doc = ApplicationDocument.model_validate({"upstreams": [{"name": "a", "url": "http://a.internal"}]})
    with pytest.raises(ValueError, match="at most one application without hostnames"):
        assemble([("a", compile_application("a", doc)), ("b", compile_application("b", doc))])


def test_observe_mode_rejects_fixed_algorithm():
    doc = shop_document(protection_mode="observe")
    doc["upstreams"][0]["concurrency"] = {"algorithm": "fixed"}
    cfg = assemble([("shop", compile_application("shop", ApplicationDocument.model_validate(doc)))])
    assert any("observe mode needs an adaptive algorithm" in e for e in validate_document(cfg)[1])


def test_envelope_hash_covers_exact_config_bytes():
    cfg = {"upstreams": [{"name": "a", "url": "http://a.internal"}]}
    body, rev = envelope(cfg, [{"name": "a", "version": 1}])
    raw = body[body.index(b'"config":') + 9:-1]
    assert hashlib.sha256(raw).hexdigest() == rev
    assert json.loads(body)["config"] == cfg and json.loads(body)["revision"] == rev
    assert envelope(cfg, [])[1] == rev, "the revision depends only on the configuration"
