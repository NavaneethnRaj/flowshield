"""Request dependencies: authentication (administrators, gateways) and role checks."""

from collections.abc import Callable
from datetime import UTC, datetime, timedelta

from fastapi import Depends, HTTPException, Request, status
from sqlalchemy import select
from sqlalchemy.orm import Session

from . import audit
from . import models as m
from .db import get_db
from .security import GATEWAY_PREFIX, SESSION_PREFIX, token_hash

ROLE_ADMIN, ROLE_OPERATOR, ROLE_VIEWER = "admin", "operator", "viewer"
READ_ROLES = (ROLE_ADMIN, ROLE_OPERATOR, ROLE_VIEWER)
WRITE_ROLES = (ROLE_ADMIN, ROLE_OPERATOR)
ADMIN_ONLY = (ROLE_ADMIN,)


def now() -> datetime:
    return datetime.now(UTC)


def _bearer(request: Request, prefix: str) -> str | None:
    auth = request.headers.get("authorization", "")
    scheme, _, tok = auth.partition(" ")
    if scheme.lower() != "bearer" or not tok.startswith(prefix) or len(tok) > 200:
        return None
    return tok


def _unauthorized(detail: str = "authentication required") -> HTTPException:
    return HTTPException(status.HTTP_401_UNAUTHORIZED, detail=detail, headers={"WWW-Authenticate": "Bearer"})


def current_session(request: Request, db: Session = Depends(get_db)) -> m.AdminSession:
    tok = _bearer(request, SESSION_PREFIX)
    if tok is None:
        raise _unauthorized()
    s = db.scalars(select(m.AdminSession).where(m.AdminSession.token_hash == token_hash(tok))).first()
    t = now()
    if s is None or s.revoked_at is not None or s.expires_at <= t or not s.administrator.is_active:
        raise _unauthorized("invalid or expired session")
    if s.last_used_at is None or t - s.last_used_at > timedelta(minutes=1):  # throttled write
        s.last_used_at = t
        db.commit()
    request.state.actor_name = s.administrator.username  # a string: logged after the session closes
    return s


def current_admin(session: m.AdminSession = Depends(current_session)) -> m.Administrator:
    return session.administrator


def require(*roles: str) -> Callable:
    """Dependency: the caller must hold one of `roles`; denials are audited."""

    def dep(request: Request, admin: m.Administrator = Depends(current_admin), db: Session = Depends(get_db)) -> m.Administrator:
        if admin.role.name not in roles:
            audit.record(db, action="authz.denied", outcome="denied", actor=admin, request=request,
                         target_type="endpoint", target_id=f"{request.method} {request.url.path}",
                         details={"role": admin.role.name, "required": list(roles)}, commit=True)
            raise HTTPException(status.HTTP_403_FORBIDDEN, detail=f"requires role: {' or '.join(roles)}")
        return admin

    return dep


def current_gateway(request: Request, db: Session = Depends(get_db)) -> m.Gateway:
    tok = _bearer(request, GATEWAY_PREFIX)
    gw = None
    if tok is not None:
        gw = db.scalars(select(m.Gateway).where(m.Gateway.token_hash == token_hash(tok))).first()
    if gw is None or not gw.is_enabled:
        raise _unauthorized("invalid gateway credential")
    request.state.actor_name = f"gateway:{gw.name}"
    return gw
