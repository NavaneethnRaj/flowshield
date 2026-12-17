"""Semantic validation of a snapshot config: the gateway's rules, mirrored.

Mirrors gateway/internal/config (validate.go, concurrency.go, traffic.go,
template.go, remote.go) for the routing part of the configuration. Defaults
that the gateway takes from its *local* configuration are assumed to be the
gateway's built-in defaults (limits.max_concurrency 256, queue max_total
10000, allowed methods GET HEAD POST PUT PATCH DELETE OPTIONS, production
mode). Every published snapshot is validated again by each gateway against
its actual local settings before it is applied (double validation, ADR-0017).

Drift between the two validators is caught by the shared fixtures in
configs/schema/v1/fixtures, run by both test suites.
"""

import ipaddress
import re
from dataclasses import dataclass, field
from urllib.parse import urlsplit

from pydantic import ValidationError

from .durations import parse_duration
from .schema import Concurrency, ProtectionFields, SnapshotConfig, parse_byte_size

GATEWAY_DEFAULT_MAX_CONCURRENCY = 256
GATEWAY_DEFAULT_QUEUE_MAX_TOTAL = 10_000
MAX_CONCURRENCY_CEILING = 100_000
MAX_TIMEOUT_CEILING = 24 * 3600.0
MAX_BODY_CEILING = 1 << 30
MAX_BUDGET_COST = 1000
DEFAULT_WORKLOAD = "default"
_HEADER_NAME = re.compile(r"^[A-Za-z0-9_-]{1,128}$")
_PARAM = re.compile(r"^[A-Za-z0-9_]{1,64}$")
_NAME = re.compile(r"^[A-Za-z0-9._-]{1,64}$")
_LINK_LOCAL = (ipaddress.ip_network("169.254.0.0/16"), ipaddress.ip_network("fe80::/10"))


@dataclass
class Result:
    errors: list[str] = field(default_factory=list)

    @property
    def ok(self) -> bool:
        return not self.errors

    def add(self, msg: str) -> None:
        self.errors.append(msg)


def parse_route_template(t: str) -> None:
    """Raises ValueError for templates the gateway refuses."""
    if not t.startswith("/"):
        raise ValueError(f"template {t!r} must start with /")
    if len(t) > 1024:
        raise ValueError("template is longer than 1024 bytes")
    if t == "/":
        return
    body = t[1:]
    if body.endswith("/"):
        body = body[:-1]
    parts = body.split("/")
    for i, p in enumerate(parts):
        if p == "":
            raise ValueError(f"template {t!r} has an empty segment")
        if p in (".", ".."):
            raise ValueError(f"template {t!r} has a dot segment")
        if p.startswith("{*") and p.endswith("}"):
            if i != len(parts) - 1:
                raise ValueError(f"template {t!r}: catch-all must be the last segment")
            name = p[2:-1]
            if name and not _PARAM.match(name):
                raise ValueError(f"template {t!r}: invalid parameter name {name!r}")
        elif p.startswith("{") and p.endswith("}"):
            if not _PARAM.match(p[1:-1]):
                raise ValueError(f"template {t!r}: invalid parameter name {p[1:-1]!r}")
        elif "{" in p or "}" in p:
            raise ValueError(f"template {t!r}: braces are only allowed around a whole segment")


# ---- concurrency resolution (gateway: resolve / DefaultConcurrency) ---------------

_CC_DEFAULTS = {
    "mode": "protect", "latency_target": 1.0, "latency_percentile": 0.9, "max_error_ratio": 0.05, "min_samples": 20,
    "min_duration": 0.25, "max_duration": 5.0, "cooldown": 1.0, "stale_after": 30.0, "idle_reset_after": 300.0,
}


def resolve_concurrency(src: Concurrency | None, max_limit: int) -> dict:
    c = src.model_dump(exclude_none=True) if src else {}
    out: dict = {}
    out["max_limit"] = c.get("max_limit") or max_limit
    out["algorithm"] = c.get("algorithm") or "gradient"
    d_initial = min(8, out["max_limit"])
    d_min = min(2, d_initial)
    if out["algorithm"] == "fixed":
        out["initial_limit"] = out["min_limit"] = out["max_limit"]
    else:
        out["initial_limit"] = c.get("initial_limit") or min(d_initial, out["max_limit"])
        out["min_limit"] = c.get("min_limit") or min(d_min, out["initial_limit"])
    for k, dv in _CC_DEFAULTS.items():
        v = c.get(k)
        if v is None:
            out[k] = dv
        elif k in ("latency_target", "min_duration", "max_duration", "cooldown", "stale_after", "idle_reset_after"):
            # Go treats a zero duration as "unset" (default).
            out[k] = parse_duration(v) or dv
        else:
            out[k] = v
    return out


def validate_concurrency(p: str, c: dict, r: Result) -> None:
    if c["algorithm"] == "fixed" and c["mode"] == "observe":
        r.add(f"{p}: observe mode needs an adaptive algorithm (aimd or gradient)")
    if not (1 <= c["min_limit"] <= c["initial_limit"] <= c["max_limit"] <= MAX_CONCURRENCY_CEILING):
        r.add(f"{p}: need 1 <= min_limit ({c['min_limit']}) <= initial_limit ({c['initial_limit']}) "
              f"<= max_limit ({c['max_limit']}) <= {MAX_CONCURRENCY_CEILING}")
    if c["algorithm"] == "fixed":
        return
    if not (0 < c["latency_target"] <= 3600):
        r.add(f"{p}: latency_target must be in (0, 1h]")
    if not (0 < c["min_duration"] <= c["max_duration"] <= 3600):
        r.add(f"{p}: need 0 < min_duration <= max_duration <= 1h")
    if c["stale_after"] <= c["max_duration"] or (0 < c["idle_reset_after"] < c["stale_after"]):
        r.add(f"{p}: need cooldown >= 0, stale_after > max_duration, idle_reset_after = 0 or >= stale_after")


# ---- upstreams ---------------------------------------------------------------------


def validate_upstream_url(p: str, url: str, allowed_hosts: list[str], r: Result) -> None:
    try:
        u = urlsplit(url)
        host = (u.hostname or "").lower()
        _ = u.port  # raises on an invalid port
    except ValueError:
        r.add(f"{p}: url {url!r} is not a valid URL")
        return
    if u.scheme not in ("http", "https"):
        r.add(f"{p}: url scheme must be http or https")
    if u.username is not None or u.password is not None or "@" in u.netloc:
        r.add(f"{p}: url must not contain credentials")
    if not host:
        r.add(f"{p}: url must include a host")
    if u.query or u.fragment or url.endswith("?") or url.endswith("#"):
        r.add(f"{p}: url must not contain a query or fragment")
    try:
        ip = ipaddress.ip_address(host)
        if isinstance(ip, ipaddress.IPv6Address) and ip.ipv4_mapped:
            ip = ip.ipv4_mapped
        if any(ip in n for n in _LINK_LOCAL if n.version == ip.version):
            r.add(f"{p}: link-local upstream {host} is blocked (cloud metadata protection)")
    except ValueError:
        pass
    if allowed_hosts:
        netloc = u.netloc.rsplit("@", 1)[-1].lower()
        if not any(a.lower() in (host, netloc) for a in allowed_hosts):
            r.add(f"{p}: upstream host {host!r} is not in the control plane's allowed upstream hosts")


def _durations_in_range(p: str, obj, names: list[str], r: Result) -> None:
    for n in names:
        v = getattr(obj, n)
        if v is not None and not (0 < parse_duration(v) <= MAX_TIMEOUT_CEILING):
            r.add(f"{p}: {n} must be in (0, 24h]")


# ---- policies / workloads ------------------------------------------------------------


def _validate_policy(p: str, pp: ProtectionFields, r: Result) -> None:
    if pp.queue and pp.queue.max_wait is not None and parse_duration(pp.queue.max_wait) > 300:
        r.add(f"{p}: queue.max_wait must be in (0, 5m]")
    if pp.deadline is not None and parse_duration(pp.deadline) > MAX_TIMEOUT_CEILING:
        r.add(f"{p}: deadline must be in [0, 24h]")
    if pp.long_lived and pp.long_lived.max_duration is not None and parse_duration(pp.long_lived.max_duration) > MAX_TIMEOUT_CEILING:
        r.add(f"{p}: long_lived.max_duration must be in (0, 24h]")


def _overlay(dst: dict, src: ProtectionFields) -> None:
    for k in ("admission", "priority", "weight", "deadline", "rate_limit", "client_rate_limit", "concurrency", "long_lived"):
        v = getattr(src, k)
        if v is not None and v != 0:
            dst[k] = v
    if src.queue is not None:
        q = dict(dst.get("queue") or {})
        for k, v in src.queue.model_dump(exclude_none=True).items():
            q[k] = v
        dst["queue"] = q


def validate_config(cfg: SnapshotConfig, *, allowed_upstream_hosts: list[str] | None = None) -> Result:
    """Semantic checks of a structurally valid snapshot config."""
    r = Result()
    allowed = allowed_upstream_hosts or []
    routes, workloads = cfg.routes or [], cfg.workloads or []
    policies, budgets = cfg.policies or [], cfg.budgets or []

    if not cfg.upstreams:
        r.add("at least one upstream is required")
    names: set[str] = set()
    for i, u in enumerate(cfg.upstreams):
        p = f"upstreams[{i}] ({u.name})"
        if u.name in names:
            r.add(f"{p}: duplicate upstream name")
        names.add(u.name)
        validate_upstream_url(p, u.url, allowed, r)
        _durations_in_range(p, u, ["dial_timeout", "tls_handshake_timeout", "response_header_timeout", "request_timeout",
                                   "idle_conn_timeout"], r)
        max_limit = u.max_concurrency or GATEWAY_DEFAULT_MAX_CONCURRENCY
        validate_concurrency(f"{p}.concurrency", resolve_concurrency(u.concurrency, max_limit), r)
        cb = u.circuit_breaker
        if cb:
            if cb.window is not None and parse_duration(cb.window) != 0 and not (1 <= parse_duration(cb.window) <= 3600):
                r.add(f"{p}.circuit_breaker.window must be in [1s, 1h]")
            if cb.open_duration is not None and parse_duration(cb.open_duration) > 3600:
                r.add(f"{p}.circuit_breaker.open_duration must be in (0, 1h]")

    policy_names: set[str] = set()
    for i, pol in enumerate(policies):
        pp = f"policies[{i}] ({pol.name})"
        if pol.name in policy_names:
            r.add(f"{pp}: name is required, unique, and [A-Za-z0-9._-]{{1,64}}")
        policy_names.add(pol.name)
        _validate_policy(pp, pol, r)

    budget_max: dict[str, int] = {}
    for i, b in enumerate(budgets):
        pb = f"budgets[{i}] ({b.name})"
        if b.name in budget_max:
            r.add(f"{pb}: name is required, unique, and [A-Za-z0-9._-]{{1,64}}")
        if b.concurrency is None:
            if not b.max_concurrency or b.max_concurrency < 1:
                r.add(f"{pb}: max_concurrency must be in [1, {MAX_CONCURRENCY_CEILING}]")
            cc = resolve_concurrency(Concurrency(algorithm="fixed"), b.max_concurrency or 0)
        else:
            cc = resolve_concurrency(b.concurrency, b.max_concurrency or GATEWAY_DEFAULT_MAX_CONCURRENCY)
            validate_concurrency(f"{pb}.concurrency", cc, r)
        budget_max[b.name] = cc["max_limit"]

    default_wl = cfg.default_workload or DEFAULT_WORKLOAD
    wl_names = {w.name for w in workloads} | {default_wl}
    seen_wl: set[str] = set()
    pol_by_name = {p.name: p for p in policies}
    for i, w in enumerate(workloads):
        pw = f"workloads[{i}] ({w.name})"
        if w.name in seen_wl:
            r.add(f"{pw}: name is required, unique, and [A-Za-z0-9._-]{{1,64}}")
        seen_wl.add(w.name)
        if w.policy and w.policy not in policy_names:
            r.add(f"{pw}: unknown policy {w.policy!r}")
        seen_b: set[str] = set()
        for b in w.budgets or []:
            if b.name not in budget_max:
                r.add(f"{pw}: unknown budget {b.name!r}")
            if b.name in seen_b:
                r.add(f"{pw}: budget {b.name!r} listed twice")
            seen_b.add(b.name)
        _validate_policy(pw, w, r)
        # Resolved workload (policy, then overrides).
        eff: dict = {}
        if w.policy and w.policy in pol_by_name:
            _overlay(eff, pol_by_name[w.policy])
        _overlay(eff, w)
        if eff.get("concurrency") is not None:
            validate_concurrency(f"workload {w.name}.concurrency",
                                 resolve_concurrency(eff["concurrency"], w.max_concurrency or GATEWAY_DEFAULT_MAX_CONCURRENCY), r)
        for b in w.budgets or []:
            cost = b.cost or 1
            if b.name in budget_max and cost > budget_max[b.name]:
                r.add(f"workload {w.name}: budget {b.name!r} cost {cost} exceeds the budget's max_limit")
        if eff.get("admission") == "queue" and GATEWAY_DEFAULT_QUEUE_MAX_TOTAL == 0:
            r.add(f"workload {w.name}: admission 'queue' requires limits.queue.max_total > 0")

    route_names: set[str] = {"default"}
    for i, rt in enumerate(routes):
        p = f"routes[{i}] ({rt.name})"
        if rt.name in route_names:
            r.add(f"{p}: name is required, unique, not \"default\", and [A-Za-z0-9._-]{{1,64}}")
        route_names.add(rt.name)
        if rt.path is not None and rt.path_prefix is not None:
            r.add(f"{p}: set either path or path_prefix, not both")
        elif rt.path is not None:
            try:
                parse_route_template(rt.path)
            except ValueError as e:
                r.add(f"{p}: path: {e}")
        elif not (rt.path_prefix or "").startswith("/"):
            r.add(f"{p}: path_prefix must start with /")
        for h in rt.hosts or []:
            if any(c in h for c in " /:@"):
                r.add(f"{p}: invalid host {h!r} (hostname only, no port)")
        for k in (rt.headers or {}):
            if not _HEADER_NAME.match(k):
                r.add(f"{p}: invalid header name {k!r}")
        if rt.workload and rt.workload not in wl_names:
            r.add(f"{p}: unknown workload {rt.workload!r}")
        if rt.upstream and rt.upstream not in names:
            r.add(f"{p}: unknown upstream {rt.upstream!r}")
        if rt.concurrency is not None:
            validate_concurrency(f"{p}.concurrency",
                                 resolve_concurrency(rt.concurrency, rt.max_concurrency or GATEWAY_DEFAULT_MAX_CONCURRENCY), r)
        if rt.max_request_body_bytes is not None and parse_byte_size(rt.max_request_body_bytes) > MAX_BODY_CEILING:
            r.add(f"{p}: max_request_body_bytes must be in [0, {MAX_BODY_CEILING}]")

    if not _NAME.match(default_wl):
        r.add(f"default_workload {default_wl!r} is not a valid name")
    return r


def validate_document(doc: dict, *, allowed_upstream_hosts: list[str] | None = None) -> tuple[SnapshotConfig | None, list[str]]:
    """Structure + semantics. Returns (parsed config or None, error messages)."""
    try:
        cfg = SnapshotConfig.model_validate(doc)
    except ValidationError as e:
        return None, [f"{'.'.join(str(x) for x in err['loc']) or 'config'}: {err['msg']}" for err in e.errors()]
    res = validate_config(cfg, allowed_upstream_hosts=allowed_upstream_hosts)
    return (cfg if res.ok else None), res.errors
