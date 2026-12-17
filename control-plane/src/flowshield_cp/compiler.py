"""Compile application documents into gateway snapshot configs (schema v1).

- Names are namespaced "<application>.<name>" so applications never collide.
- Every route of an application with hostnames is bound to those hostnames,
  and the application gets a catch-all route "<application>._default".
- At most one application per gateway has no hostnames: the *default
  application*, which receives unmatched requests. Without one, unmatched
  requests are refused by the gateway (unmatched_route: reject, 404 no_route).
- protection_mode "observe" switches every concurrency scope of the
  application to observe mode.
- Upstream concurrency is made explicit (algorithm, max_limit), so a
  snapshot does not depend on a gateway's local defaults for its limits.
"""

import hashlib
import json
from datetime import UTC, datetime

from .snapshot import SCHEMA_VERSION
from .spec import ApplicationDocument

DEFAULT_MAX_CONCURRENCY = 256
UNMATCHED_WORKLOAD = "_unmatched"


def _clean(d: dict) -> dict:
    return {k: v for k, v in d.items() if v is not None and v != [] and v != {}}


def _cc(block, mode: str, defaults: dict | None = None) -> dict | None:
    if block is None and defaults is None:
        return None
    out = dict(defaults or {})
    if block is not None:
        out.update(block.model_dump(exclude_none=True))
    if mode == "observe":
        out["mode"] = "observe"
    return out


def _dump(m) -> dict | None:
    return None if m is None else m.model_dump(exclude_none=True)


def compile_application(app: str, doc: ApplicationDocument) -> dict:
    """The application's fragment: namespaced entities plus routing metadata."""
    ns = lambda n: f"{app}.{n}"  # noqa: E731
    mode = doc.protection_mode
    if not doc.upstreams:
        raise ValueError("an application needs at least one upstream")
    default_up = next((u for u in doc.upstreams if u.default), doc.upstreams[0])
    default_wl = next((w for w in doc.workloads if w.default), None)
    if default_wl is None:
        default_wl = next((w for w in doc.workloads if w.name == "default"), None)
    default_wl_name = ns(default_wl.name if default_wl else "default")

    upstreams = []
    for u in doc.upstreams:
        upstreams.append(_clean({
            "name": ns(u.name), "url": u.url, "preserve_host": u.preserve_host or None,
            "request_timeout": u.request_timeout, "response_header_timeout": u.response_header_timeout,
            "dial_timeout": u.dial_timeout,
            "concurrency": _cc(u.concurrency, mode, {"algorithm": "gradient",
                                                     "max_limit": u.max_concurrency or DEFAULT_MAX_CONCURRENCY}),
            "rate_limit": _dump(u.rate_limit), "circuit_breaker": _dump(u.circuit_breaker),
            "tls": {"server_name": u.tls_server_name} if u.tls_server_name else None,
        }))
    policies = []
    for p in doc.policies:
        d = p.model_dump(exclude_none=True)
        d["name"] = ns(p.name)
        if "concurrency" in d:
            d["concurrency"] = _cc(p.concurrency, mode)
        policies.append(d)
    budgets = [_clean({"name": ns(b.name), "max_concurrency": b.max_concurrency, "concurrency": _cc(b.concurrency, mode)})
               for b in doc.budgets]
    workloads = []
    for w in doc.workloads:
        d = w.model_dump(exclude_none=True, exclude={"default"})
        d["name"] = ns(w.name)
        if w.policy:
            d["policy"] = ns(w.policy)
        if w.budgets:
            d["budgets"] = [_clean({"name": ns(b.name), "cost": b.cost}) for b in w.budgets]
        if "concurrency" in d:
            d["concurrency"] = _cc(w.concurrency, mode)
        workloads.append(d)
    if default_wl is None:
        workloads.append({"name": default_wl_name})

    hosts = list(doc.hostnames) or None
    routes = []
    for r in doc.routes:
        routes.append(_clean({
            "name": ns(r.name), "path_prefix": r.path_prefix, "path": r.path, "hosts": hosts,
            "methods": r.methods, "headers": r.headers, "header_source": r.header_source,
            "upstream": ns(r.upstream or default_up.name), "workload": ns(r.workload) if r.workload else default_wl_name,
            "max_concurrency": r.max_concurrency, "concurrency": _cc(r.concurrency, mode),
            "rate_limit": _dump(r.rate_limit), "max_request_body_bytes": r.max_request_body_bytes,
        }))
    if hosts:
        routes.append({"name": ns("_default"), "path_prefix": "/", "hosts": hosts, "upstream": ns(default_up.name),
                       "workload": default_wl_name})
    return {"hostnames": list(doc.hostnames), "default_upstream": ns(default_up.name), "default_workload": default_wl_name,
            "upstreams": upstreams, "policies": policies, "budgets": budgets, "workloads": workloads, "routes": routes}


def assemble(fragments: list[tuple[str, dict]]) -> dict:
    """Merge application fragments (name, fragment) into one snapshot config."""
    fragments = sorted(fragments, key=lambda f: f[0])
    defaults = [name for name, f in fragments if not f["hostnames"]]
    if len(defaults) > 1:
        raise ValueError(f"at most one application without hostnames per gateway (found: {', '.join(defaults)})")
    cfg: dict = {k: [] for k in ("upstreams", "routes", "workloads", "policies", "budgets")}
    default_app = defaults[0] if defaults else None
    for name, f in fragments:
        ups = f["upstreams"]
        if name == default_app:  # the gateway's fallback route uses the first upstream
            ups = sorted(ups, key=lambda u: u["name"] != f["default_upstream"])
            cfg["upstreams"] = ups + cfg["upstreams"]
        else:
            cfg["upstreams"] += ups
        for k in ("routes", "workloads", "policies", "budgets"):
            cfg[k] += f[k]
    if default_app:
        cfg["default_workload"] = dict(fragments)[default_app]["default_workload"]
        cfg["unmatched_route"] = "default"
    else:
        cfg["default_workload"] = UNMATCHED_WORKLOAD
        cfg["unmatched_route"] = "reject"
    return {k: v for k, v in cfg.items() if v != []}


def canonical(obj) -> bytes:
    return json.dumps(obj, sort_keys=True, separators=(",", ":"), ensure_ascii=True).encode()


def revision_of(config_bytes: bytes) -> str:
    return hashlib.sha256(config_bytes).hexdigest()


def envelope(config: dict, applications: list[dict]) -> tuple[bytes, str]:
    """The exact bytes served to gateways, and the revision (= ETag).

    The body is written here rather than re-serialised by the web framework:
    the gateway verifies the SHA-256 of the raw `config` bytes.
    """
    cfg = canonical(config)
    rev = revision_of(cfg)
    head = canonical({"applications": applications, "generated_at": datetime.now(UTC).strftime("%Y-%m-%dT%H:%M:%SZ"),
                      "revision": rev, "schema_version": SCHEMA_VERSION})
    return head[:-1] + b',"config":' + cfg + b"}", rev
