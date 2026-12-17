"""FastAPI application: middleware (network restriction, rate limits, request IDs), routers, health."""

import ipaddress
import logging
import re
import secrets
import time

from fastapi import FastAPI, Request
from fastapi.responses import JSONResponse

from . import __version__
from .db import ping
from .ratelimit import KeyedLimiter
from .routers import admins, applications, audit_log, auth, distribution, gateways
from .settings import Settings, get_settings

log = logging.getLogger("flowshield_cp")
_REQUEST_ID = re.compile(r"^[A-Za-z0-9._-]{1,128}$")


def _client_ip(request: Request, s: Settings) -> str:
    peer = request.client.host if request.client else "0.0.0.0"  # noqa: S104 - placeholder address, never bound
    try:
        peer_ip = ipaddress.ip_address(peer)
    except ValueError:
        return peer
    if s.trusted_proxies and any(peer_ip in n for n in s.trusted_proxies):
        fwd = request.headers.get("x-forwarded-for", "")
        # Right-most address not belonging to a trusted proxy.
        for hop in reversed([h.strip() for h in fwd.split(",") if h.strip()]):
            try:
                ip = ipaddress.ip_address(hop)
            except ValueError:
                break
            if not any(ip in n for n in s.trusted_proxies):
                return str(ip)
    return peer


def create_app(settings: Settings | None = None) -> FastAPI:
    s = settings or get_settings()
    app = FastAPI(
        title="FlowShield Control Plane API",
        version=__version__,
        description=("Management API of FlowShield: applications, protection policies, versioned configuration "
                     "(draft → validate → publish → rollback), gateway credentials and configuration distribution, "
                     "administrators and audit log. Administrators authenticate with `POST /api/v1/auth/login` and send "
                     "`Authorization: Bearer <token>`; gateways use their own credential on `/api/v1/gateway/*` only."),
        docs_url="/api/docs" if s.docs_enabled else None,
        redoc_url=None,
        openapi_url="/api/openapi.json" if s.docs_enabled else None,
    )
    api_limiter = KeyedLimiter(s.api_rate_per_sec, s.api_burst)
    login_limiter = KeyedLimiter(s.login_rate_per_min / 60.0, max(1, int(s.login_rate_per_min)))
    gateway_limiter = KeyedLimiter(s.gateway_rate_per_sec, s.gateway_burst)

    @app.middleware("http")
    async def guard(request: Request, call_next):
        start = time.monotonic()
        rid = request.headers.get("x-request-id", "")
        request.state.request_id = rid if _REQUEST_ID.match(rid) else secrets.token_hex(8)
        ip = _client_ip(request, s)
        request.state.client_ip = ip
        path = request.url.path
        try:
            ip_obj = ipaddress.ip_address(ip)
            allowed = any(ip_obj in n for n in s.allowed_client_cidrs)
        except ValueError:
            allowed = False
        if not allowed:  # restricted management network (FR: never exposed publicly by default)
            resp = JSONResponse({"detail": "client network not allowed"}, status_code=403)
        else:
            limiter = (login_limiter if path == "/api/v1/auth/login" else
                       gateway_limiter if path.startswith("/api/v1/gateway/") else
                       api_limiter if path.startswith("/api/") else None)
            ok, wait = limiter.allow(ip) if limiter is not None else (True, 0.0)
            if not ok:
                resp = JSONResponse({"detail": "rate limit exceeded"}, status_code=429,
                                    headers={"Retry-After": str(max(1, int(wait + 0.999)))})
            else:
                resp = await call_next(request)
        resp.headers["X-Request-Id"] = request.state.request_id
        resp.headers.setdefault("Cache-Control", "no-store")
        resp.headers["X-Content-Type-Options"] = "nosniff"
        resp.headers["X-Frame-Options"] = "DENY"
        resp.headers["Referrer-Policy"] = "no-referrer"
        if not path.startswith("/api/docs"):
            resp.headers["Content-Security-Policy"] = "default-src 'none'; frame-ancestors 'none'"
        log.info("request method=%s path=%s status=%d ms=%.1f ip=%s actor=%s request_id=%s", request.method, path,
                 resp.status_code, (time.monotonic() - start) * 1000, ip,
                 getattr(request.state, "actor_name", "-"), request.state.request_id)
        return resp

    @app.get("/healthz", tags=["health"], summary="Liveness")
    def healthz():
        return {"status": "ok", "version": __version__}

    @app.get("/readyz", tags=["health"], summary="Readiness (database reachable)")
    def readyz():
        if not ping():
            return JSONResponse({"status": "database_unavailable"}, status_code=503)
        return {"status": "ready"}

    for r in (auth.router, admins.router, applications.router, gateways.router, distribution.router, audit_log.router):
        app.include_router(r)
    return app


def app_factory() -> FastAPI:
    logging.basicConfig(level=logging.INFO, format='{"level":"%(levelname)s","logger":"%(name)s","msg":"%(message)s"}')
    return create_app()
