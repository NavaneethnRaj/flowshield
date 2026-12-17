"""Authentication: login (sessions), logout, current administrator, password change."""

from datetime import datetime, timedelta

from fastapi import APIRouter, Depends, HTTPException, Request, status
from pydantic import BaseModel, Field
from sqlalchemy import func, select, update
from sqlalchemy.orm import Session

from .. import audit
from .. import models as m
from ..db import get_db
from ..deps import current_admin, current_session, now
from ..security import SESSION_PREFIX, hash_password, needs_rehash, new_token, password_problems, token_hash, verify_password
from ..settings import get_settings

router = APIRouter(prefix="/api/v1/auth", tags=["auth"])


class LoginRequest(BaseModel):
    username: str = Field(min_length=1, max_length=64)
    password: str = Field(min_length=1, max_length=256)


class AdminOut(BaseModel):
    id: int
    username: str
    role: str
    is_active: bool
    last_login_at: datetime | None = None
    created_at: datetime | None = None


def admin_out(a: m.Administrator) -> AdminOut:
    return AdminOut(id=a.id, username=a.username, role=a.role.name, is_active=a.is_active, last_login_at=a.last_login_at,
                    created_at=a.created_at)


class LoginResponse(BaseModel):
    token: str = Field(description="Bearer token for the Authorization header; shown once")
    token_type: str = "bearer"
    expires_at: datetime
    administrator: AdminOut


@router.post("/login", response_model=LoginResponse, summary="Log in and obtain a session token")
def login(body: LoginRequest, request: Request, db: Session = Depends(get_db)):
    s = get_settings()
    admin = db.scalars(select(m.Administrator).where(func.lower(m.Administrator.username) == body.username.lower())
                       .with_for_update(of=m.Administrator)).first()
    t = now()
    failure = HTTPException(status.HTTP_401_UNAUTHORIZED, detail="invalid username or password")
    if admin is not None and admin.locked_until is not None and admin.locked_until > t:
        verify_password(None, body.password)  # same cost as a real check
        audit.record(db, action="auth.login", outcome="denied", actor_type="anonymous", actor_name=body.username,
                     request=request, details={"reason": "locked"}, commit=True)
        raise failure
    ok = verify_password(admin.password_hash if admin else None, body.password)
    if not ok or admin is None or not admin.is_active:
        if admin is not None and ok is False:
            admin.failed_login_count += 1
            if admin.failed_login_count >= s.login_max_failures:
                admin.locked_until = t + timedelta(minutes=s.lockout_minutes)
                admin.failed_login_count = 0
        audit.record(db, action="auth.login", outcome="failure", actor_type="anonymous", actor_name=body.username,
                     request=request, details={"reason": "inactive" if ok else "bad_credentials"})
        db.commit()
        raise failure
    admin.failed_login_count, admin.locked_until, admin.last_login_at = 0, None, t
    if needs_rehash(admin.password_hash):
        admin.password_hash = hash_password(body.password)
    # Bound concurrent sessions per administrator: revoke the oldest beyond the limit.
    active = db.scalars(select(m.AdminSession).where(m.AdminSession.administrator_id == admin.id,
                                                     m.AdminSession.revoked_at.is_(None), m.AdminSession.expires_at > t)
                        .order_by(m.AdminSession.created_at.desc())).all()
    for old in active[s.max_sessions_per_admin - 1:]:
        old.revoked_at = t
    tok = new_token(SESSION_PREFIX)
    expires = t + timedelta(minutes=s.session_ttl_minutes)
    db.add(m.AdminSession(administrator_id=admin.id, token_hash=token_hash(tok), expires_at=expires,
                          client_ip=audit.client_ip(request)))
    audit.record(db, action="auth.login", actor=admin, request=request, target_type="administrator", target_id=admin.id)
    db.commit()
    return LoginResponse(token=tok, expires_at=expires, administrator=admin_out(admin))


@router.post("/logout", status_code=204, summary="Revoke the current session")
def logout(request: Request, session: m.AdminSession = Depends(current_session), db: Session = Depends(get_db)):
    session.revoked_at = now()
    audit.record(db, action="auth.logout", actor=session.administrator, request=request)
    db.merge(session)
    db.commit()


@router.get("/me", response_model=AdminOut, summary="The authenticated administrator")
def me(admin: m.Administrator = Depends(current_admin)):
    return admin_out(admin)


class PasswordChange(BaseModel):
    current_password: str = Field(max_length=256)
    new_password: str = Field(max_length=256)


@router.post("/password", status_code=204, summary="Change your password (revokes your other sessions)")
def change_password(body: PasswordChange, request: Request, session: m.AdminSession = Depends(current_session),
                    db: Session = Depends(get_db)):
    admin = db.get(m.Administrator, session.administrator_id)
    if not verify_password(admin.password_hash, body.current_password):
        audit.record(db, action="auth.password_change", outcome="failure", actor=admin, request=request, commit=True)
        raise HTTPException(status.HTTP_400_BAD_REQUEST, detail="current password is wrong")
    problems = password_problems(body.new_password, admin.username, get_settings().password_min_length)
    if problems:
        raise HTTPException(status.HTTP_422_UNPROCESSABLE_CONTENT, detail=problems)
    admin.password_hash = hash_password(body.new_password)
    admin.password_changed_at = now()
    db.execute(update(m.AdminSession).where(m.AdminSession.administrator_id == admin.id, m.AdminSession.id != session.id,
                                            m.AdminSession.revoked_at.is_(None)).values(revoked_at=now()))
    audit.record(db, action="auth.password_change", actor=admin, request=request, target_type="administrator", target_id=admin.id)
    db.commit()
