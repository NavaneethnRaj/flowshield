"""Phase 5 integration steps (run by scripts/control-plane-test.sh inside a
container on the internal `management` network: control-plane:8090 and gateway:8080).

Each step prints PASS/FAIL lines and exits 1 if any check failed. State
shared between steps (session tokens, revisions) lives in /state/state.json.
"""

import json
import os
import sys
import time
import urllib.error
import urllib.request

CP = "http://control-plane:8090"
GW = "http://gateway:8080"
GW_ADMIN = "http://gateway:8081"
STATE = "/state/state.json"
failures = 0


def ok(name):
    print(f"  PASS  {name}", flush=True)


def bad(name, detail=""):
    global failures
    failures += 1
    print(f"  FAIL  {name} {detail}", flush=True)


def check(name, cond, detail=""):
    ok(name) if cond else bad(name, detail)
    return cond


def req(method, url, body=None, headers=None, timeout=10):
    data = json.dumps(body).encode() if body is not None else None
    h = {"Content-Type": "application/json", **(headers or {})}
    r = urllib.request.Request(url, data=data, method=method, headers=h)
    try:
        with urllib.request.urlopen(r, timeout=timeout) as resp:
            raw = resp.read()
            return resp.status, (json.loads(raw) if raw and resp.headers.get_content_type() == "application/json" else raw), resp.headers
    except urllib.error.HTTPError as e:
        raw = e.read()
        try:
            return e.code, json.loads(raw), e.headers
        except ValueError:
            return e.code, raw, e.headers
    except (urllib.error.URLError, TimeoutError, ConnectionError) as e:
        return 0, str(e), {}


def load():
    try:
        with open(STATE) as f:
            return json.load(f)
    except FileNotFoundError:
        return {}


def save(st):
    with open(STATE, "w") as f:
        json.dump(st, f)


def auth(st, who="admin"):
    return {"Authorization": f"Bearer {st[who]}"}


def wait(cond, timeout=40, interval=1.0):
    end = time.time() + timeout
    while time.time() < end:
        try:
            if cond():
                return True
        except Exception:  # noqa: BLE001 - keep polling
            pass
        time.sleep(interval)
    return False


def gw_config():
    tok = open("/secrets/gateway_admin_token").read().strip()
    _, body, _ = req("GET", GW_ADMIN + "/config", headers={"Authorization": f"Bearer {tok}"})
    return body


def gw_metrics():
    tok = open("/secrets/gateway_admin_token").read().strip()
    _, body, _ = req("GET", GW_ADMIN + "/metrics", headers={"Authorization": f"Bearer {tok}"})
    return body.decode() if isinstance(body, bytes) else str(body)


def instance(st):
    _, g, _ = req("GET", f"{CP}/api/v1/gateways/dev-gateway", headers=auth(st))
    return g, (g["instances"][0] if g.get("instances") else {})


def traffic(path="/api/light", host=None, n=1):
    codes = []
    for _ in range(n):
        code, _, _ = req("GET", GW + path, headers={"Host": host} if host else None)
        codes.append(code)
    return codes


DEMO = {  # the default application (no hostnames): receives everything unmatched
    "upstreams": [{"name": "backend", "url": "http://demo-backend:8000", "default": True, "request_timeout": "10s",
                   "max_concurrency": 128, "concurrency": {"algorithm": "gradient", "latency_target": "250ms"}}],
    "policies": [{"name": "interactive", "admission": "queue", "queue": {"max_length": 64, "max_wait": "250ms"},
                  "priority": "high"}],
    "workloads": [{"name": "web", "policy": "interactive", "default": True}],
    "routes": [{"name": "light", "path_prefix": "/api/light", "methods": ["GET", "HEAD"]},
               {"name": "booking", "path": "/api/bookings/events/{id}"}],
}
SHOP = {
    "hostnames": ["shop.local"],
    "upstreams": [{"name": "api", "url": "http://demo-backend:8000"}],
    "routes": [{"name": "slow", "path_prefix": "/api/slow"}],
}


# ---- steps ----------------------------------------------------------------------------

def step_setup():
    st = {}
    pw = open("/secrets/cp_admin_password").read().strip()
    code, body, _ = req("POST", CP + "/api/v1/auth/login", {"username": os.environ.get("CP_ADMIN_USERNAME", "admin"), "password": pw})
    check("administrator login (bootstrap secret)", code == 200 and body.get("token", "").startswith("fss_"), code)
    st["admin"] = body["token"]
    save(st)
    for user, role in (("it-operator", "operator"), ("it-viewer", "viewer")):
        p = f"Pw-{role}-integration-2026"  # never contains the username (password policy)
        c, _, _ = req("POST", CP + "/api/v1/administrators", {"username": user, "password": p, "role": role}, auth(st))
        if c == 409:
            uid = next(a["id"] for a in req("GET", CP + "/api/v1/administrators", headers=auth(st))[1] if a["username"] == user)
            req("PATCH", f"{CP}/api/v1/administrators/{uid}", {"password": p, "is_active": True, "role": role}, auth(st))
        c, b, _ = req("POST", CP + "/api/v1/auth/login", {"username": user, "password": p})
        check(f"{role} account created and logged in", c == 200, c)
        st[role] = b["token"]
    # Clean slate for the test applications.
    req("PUT", CP + "/api/v1/gateways/dev-gateway/applications", [], auth(st))
    for a in ("demo", "shop"):
        req("DELETE", f"{CP}/api/v1/applications/{a}", headers=auth(st))
    save(st)


def step_authz():
    st = load()
    c, _, _ = req("GET", CP + "/api/v1/applications")
    check("unauthenticated request → 401", c == 401, c)
    c, _, _ = req("POST", CP + "/api/v1/applications", {"name": "nope", "display_name": "x"}, auth(st, "viewer"))
    check("viewer cannot register an application → 403", c == 403, c)
    c, _, _ = req("POST", CP + "/api/v1/gateways", {"name": "nope"}, auth(st, "operator"))
    check("operator cannot create gateway credentials → 403", c == 403, c)
    c, _, _ = req("GET", CP + "/api/v1/audit", headers=auth(st, "operator"))
    check("operator cannot read the audit log → 403", c == 403, c)
    c, _, _ = req("GET", CP + "/api/v1/gateway/config", headers=auth(st))
    check("administrator session cannot pull gateway configuration → 401", c == 401, c)
    c, _, _ = req("GET", CP + "/api/v1/applications", headers=auth(st, "viewer"))
    check("viewer can read", c == 200, c)


def step_register_publish():
    st = load()
    op = auth(st, "operator")
    for name, doc in (("demo", DEMO), ("shop", SHOP)):
        c, b, _ = req("POST", CP + "/api/v1/applications", {"name": name, "display_name": name.title(), "document": doc}, op)
        check(f"register application {name}", c == 201, (c, b))
        c, b, _ = req("POST", f"{CP}/api/v1/applications/{name}/validate", headers=op)
        check(f"validate {name}", c == 200 and b["valid"], b)
        c, b, _ = req("POST", f"{CP}/api/v1/applications/{name}/publish", {"comment": "integration v1"}, op)
        check(f"publish {name} v1", c == 201 and b["version"] == 1, (c, b))
    c, b, _ = req("PUT", CP + "/api/v1/gateways/dev-gateway/applications", ["demo", "shop"], auth(st))
    check("assign applications to dev-gateway", c == 200, (c, b))
    st["rev1"] = b["published_revision"]
    save(st)
    synced = wait(lambda: instance(st)[1].get("in_sync"))
    g, inst = instance(st)
    check("gateway applied the published revision (heartbeat in_sync)", synced, inst)
    check("gateway acknowledged 'applied'", inst.get("last_ack_result") == "applied", inst)
    cfg = gw_config()
    check("gateway /config: source control_plane, revision = published",
          cfg.get("active", {}).get("source") == "control_plane" and cfg["active"]["revision"] == st["rev1"], cfg.get("active"))
    check("default application serves unmatched hosts (/api/light 200)", traffic("/api/light") == [200])
    check("hostname mapping: shop.local /api/slow 200", traffic("/api/slow", host="shop.local") == [200])
    check("hostname mapping: shop.local catch-all /api/light 200", traffic("/api/light", host="shop.local") == [200])
    m = gw_metrics()
    check("routes are namespaced per application (metrics)",
          'route="demo.light"' in m and 'route="shop.slow"' in m and 'route="shop._default"' in m)


def step_invalid_publish():
    st = load()
    op = auth(st, "operator")
    bad_doc = json.loads(json.dumps(DEMO))
    bad_doc["upstreams"][0]["url"] = "http://169.254.169.254/latest"
    req("PUT", f"{CP}/api/v1/applications/demo/draft", bad_doc, op)
    c, b, _ = req("POST", f"{CP}/api/v1/applications/demo/publish", {}, op)
    check("invalid configuration rejected by the control plane (422)", c == 422 and "link-local" in json.dumps(b), (c, b))
    _, a, _ = req("GET", f"{CP}/api/v1/applications/demo", headers=op)
    check("active version unchanged after rejection", a["active_version"] == 1, a)
    bad_doc["upstreams"][0]["url"] = "http://demo-backend:8000"
    bad_doc["upstreams"][0]["concurrency"] = {"algorithm": "aimd", "min_limit": 50, "initial_limit": 5}
    req("PUT", f"{CP}/api/v1/applications/demo/draft", bad_doc, op)
    c, b, _ = req("POST", f"{CP}/api/v1/applications/demo/publish", {}, op)
    check("semantically invalid limits rejected (422)", c == 422, (c, b))
    req("PUT", f"{CP}/api/v1/applications/demo/draft", DEMO, op)
    check("gateway still on revision 1", gw_config()["active"]["revision"] == st["rev1"])


def step_publish_v2():
    """v2 adds a tight route rate limit: visible as 429s through the gateway."""
    st = load()
    op = auth(st, "operator")
    doc = json.loads(json.dumps(DEMO))
    doc["routes"][0]["rate_limit"] = {"rps": 1, "burst": 2}
    req("PUT", f"{CP}/api/v1/applications/demo/draft", doc, op)
    c, b, _ = req("POST", f"{CP}/api/v1/applications/demo/publish", {"comment": "rate limit"}, op)
    check("publish demo v2", c == 201 and b["version"] == 2, (c, b))
    _, g, _ = req("GET", f"{CP}/api/v1/gateways/dev-gateway", headers=op)
    st["rev2"] = g["published_revision"]
    save(st)
    check("gateway applied v2", wait(lambda: gw_config()["active"]["revision"] == st["rev2"]))
    codes = traffic("/api/light", n=8)
    check("v2 rate limit enforced (429 after burst)", codes.count(429) >= 4 and codes[0] == 200, codes)


def step_gateway_rejects():
    """The control plane (allowlist widened for this step) accepts an upstream the
    gateway's local allowlist forbids: the gateway rejects it, keeps v2, reports it."""
    st = load()
    op = auth(st, "operator")
    doc = json.loads(json.dumps(DEMO))
    doc["routes"][0]["rate_limit"] = {"rps": 1, "burst": 2}
    doc["upstreams"].append({"name": "other", "url": "http://other-backend:8000"})
    doc["routes"].append({"name": "other", "path_prefix": "/other/", "upstream": "other"})
    req("PUT", f"{CP}/api/v1/applications/demo/draft", doc, op)
    c, b, _ = req("POST", f"{CP}/api/v1/applications/demo/publish", {"comment": "gateway will reject"}, op)
    check("control plane accepted v3 (its own allowlist permits it)", c == 201 and b["version"] == 3, (c, b))
    check("gateway rejected v3 (ack rejected, local allowlist)",
          wait(lambda: instance(st)[1].get("last_ack_result") == "rejected"), instance(st)[1])
    inst = instance(st)[1]
    check("rejection reason reported", "allowed_upstream_hosts" in (inst.get("last_ack_error") or ""), inst.get("last_ack_error"))
    check("gateway keeps serving v2", gw_config()["active"]["revision"] == st["rev2"] and traffic("/api/light")[0] in (200, 429))
    check("instance reported degraded / not in sync",
          wait(lambda: instance(st)[1].get("status") == "degraded") and not instance(st)[1].get("in_sync"), instance(st)[1])
    _, ev, _ = req("GET", CP + "/api/v1/audit?action=gateway.config_rejected", headers=auth(st))
    check("rejection recorded in the audit log", len(ev) >= 1)


def step_rollback():
    st = load()
    op = auth(st, "operator")
    c, b, _ = req("POST", f"{CP}/api/v1/applications/demo/rollback", {"version": 1, "comment": "integration rollback"}, op)
    check("rollback to v1 creates v4", c == 201 and b["version"] == 4 and b["rolled_back_from"] == 1, (c, b))
    check("gateway back on the v1 configuration (same revision)",
          wait(lambda: gw_config()["active"]["revision"] == st["rev1"]), gw_config().get("active"))
    codes = traffic("/api/light", n=8)
    check("rate limit gone after rollback", codes == [200] * 8, codes)
    _, d, _ = req("GET", f"{CP}/api/v1/applications/demo/draft", headers=op)
    check("draft restored to v1", not d["unpublished_changes"] and len(d["document"]["routes"]) == 2)
    check("instance in sync again", wait(lambda: instance(st)[1].get("in_sync")), instance(st)[1])


def step_publish_many():
    """Publish 6 versions while k6 drives traffic (reload under load)."""
    st = load()
    op = auth(st, "operator")
    revs = []
    for i in range(6):
        doc = json.loads(json.dumps(DEMO))
        doc["upstreams"][0]["request_timeout"] = f"{10 + i}s"
        req("PUT", f"{CP}/api/v1/applications/demo/draft", doc, op)
        c, _, _ = req("POST", f"{CP}/api/v1/applications/demo/publish", {"comment": f"load {i}"}, op)
        _, g, _ = req("GET", f"{CP}/api/v1/gateways/dev-gateway", headers=op)
        revs.append(g["published_revision"])
        check(f"publish under load #{i + 1}", c == 201 and wait(lambda: gw_config()["active"]["revision"] == revs[-1], 20, 0.5))
    st["rev_last"] = revs[-1]
    save(st)


def step_traffic_ok():
    check("traffic served (200)", traffic("/api/light", n=5) == [200] * 5)
    check("hostname traffic served (200)", traffic("/api/slow", host="shop.local", n=2) == [200] * 2)


def step_gateway_status(expect_source):
    cfg = gw_config()
    check(f"gateway configuration source = {expect_source}", cfg.get("active", {}).get("source") == expect_source, cfg)
    if expect_source != "cache":
        return
    st = load()
    check("restarted gateway runs the last-known-good revision", cfg["active"]["revision"] == st["rev_last"], cfg["active"])


def step_sync_failing():
    cfg = gw_config()
    s = cfg.get("sync", {})
    check("gateway reports control-plane sync failures", s.get("consecutive_failures", 0) >= 1 and s.get("last_error"), s)
    c, _, _ = req("GET", GW_ADMIN + "/readyz")
    check("gateway stays ready while the control plane is down", c == 200, c)


def step_resynced():
    st = load()
    check("gateway resynchronised with the control plane",
          wait(lambda: gw_config()["active"]["source"] == "control_plane" or gw_config()["sync"]["consecutive_failures"] == 0, 60),
          gw_config())
    check("instance in sync after recovery", wait(lambda: instance(st)[1].get("in_sync"), 60), instance(st)[1])


def step_audit():
    st = load()
    _, ev, _ = req("GET", CP + "/api/v1/audit?limit=1000", headers=auth(st))
    actions = {e["action"] for e in ev}
    for a in ("auth.login", "application.create", "config.publish", "config.rollback", "gateway.assign", "authz.denied",
              "gateway.register", "gateway.config_applied", "gateway.config_rejected"):
        check(f"audit contains {a}", a in actions)
    blob = json.dumps(ev)
    secrets = [open(f"/secrets/{f}").read().strip() for f in ("cp_admin_password", "cp_gateway_token")]
    check("no password or credential in the audit log", not any(s in blob for s in secrets))


def step_cleanup():
    st = load()
    req("PUT", CP + "/api/v1/gateways/dev-gateway/applications", [], auth(st))
    for a in ("demo", "shop"):
        req("DELETE", f"{CP}/api/v1/applications/{a}", headers=auth(st))


if __name__ == "__main__":
    name, args = sys.argv[1], sys.argv[2:]
    globals()["step_" + name](*args)
    sys.exit(1 if failures else 0)
