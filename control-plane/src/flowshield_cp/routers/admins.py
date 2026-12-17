"""Administrator and role management (admin role only)."""

from fastapi import APIRouter, Depends, HTTPException, Request, status
from pydantic import BaseModel, Field
from sqlalchemy import func, select, update
from sqlalchemy.exc import IntegrityError
from sqlalchemy.orm import Session

from .. import audit
from .. import models as m
from ..db import get_db
from ..deps import ADMIN_ONLY, READ_ROLES, now, require
from ..security import hash_password, password_problems
from ..settings import get_settings
from .auth import AdminOut, admin_out

router = APIRouter(prefix="/api/v1", tags=["administrators"])


class RoleOut(BaseModel):
    name: str
    description: str


@router.get("/roles", response_model=list[RoleOut], summary="List roles")
def roles(_=Depends(require(*READ_ROLES)), db: Session = Depends(get_db)):
    return [RoleOut(name=r.name, description=r.description) for r in db.scalars(select(m.Role).order_by(m.Role.id))]


class AdminCreate(BaseModel):
    username: str = Field(pattern=m.USERNAME_RE)
    password: str = Field(max_length=256)
    role: str = Field(pattern="^(admin|operator|viewer)$")


class AdminUpdate(BaseModel):
    role: str | None = Field(None, pattern="^(admin|operator|viewer)$")
    is_active: bool | None = None
    password: str | None = Field(None, max_length=256)


def _role(db: Session, name: str) -> m.Role:
    return db.scalars(select(m.Role).where(m.Role.name == name)).one()


@router.get("/administrators", response_model=list[AdminOut], summary="List administrators")
def list_admins(_=Depends(require(*ADMIN_ONLY)), db: Session = Depends(get_db)):
    return [admin_out(a) for a in db.scalars(select(m.Administrator).order_by(m.Administrator.id))]


@router.post("/administrators", response_model=AdminOut, status_code=201, summary="Create an administrator")
def create_admin(body: AdminCreate, request: Request, actor=Depends(require(*ADMIN_ONLY)), db: Session = Depends(get_db)):
    problems = password_problems(body.password, body.username, get_settings().password_min_length)
    if problems:
        raise HTTPException(status.HTTP_422_UNPROCESSABLE_CONTENT, detail=problems)
    a = m.Administrator(username=body.username, password_hash=hash_password(body.password), role_id=_role(db, body.role).id)
    db.add(a)
    try:
        db.flush()
    except IntegrityError:
        db.rollback()
        raise HTTPException(status.HTTP_409_CONFLICT, detail="username already exists") from None
    audit.record(db, action="administrator.create", actor=actor, request=request, target_type="administrator", target_id=a.id,
                 details={"username": a.username, "role": body.role})
    db.commit()
    db.refresh(a)
    return admin_out(a)


@router.patch("/administrators/{admin_id}", response_model=AdminOut, summary="Change role, activation or password")
def update_admin(admin_id: int, body: AdminUpdate, request: Request, actor=Depends(require(*ADMIN_ONLY)),
                 db: Session = Depends(get_db)):
    a = db.get(m.Administrator, admin_id, with_for_update=True)
    if a is None:
        raise HTTPException(status.HTTP_404_NOT_FOUND, detail="administrator not found")
    changes: dict = {}
    revoke = False
    if body.role is not None and body.role != a.role.name:
        changes["role"] = [a.role.name, body.role]
        a.role_id = _role(db, body.role).id
        revoke = True
    if body.is_active is not None and body.is_active != a.is_active:
        changes["is_active"] = [a.is_active, body.is_active]
        a.is_active = body.is_active
        revoke = revoke or not body.is_active
    if body.password is not None:
        problems = password_problems(body.password, a.username, get_settings().password_min_length)
        if problems:
            raise HTTPException(status.HTTP_422_UNPROCESSABLE_CONTENT, detail=problems)
        a.password_hash, a.password_changed_at, a.locked_until, a.failed_login_count = hash_password(body.password), now(), None, 0
        changes["password"] = "reset"
        revoke = True
    db.flush()
    # Never leave the system without an active administrator.
    n_admins = db.scalar(select(func.count()).select_from(m.Administrator).join(m.Role)
                         .where(m.Role.name == "admin", m.Administrator.is_active.is_(True)))
    if n_admins == 0:
        db.rollback()
        raise HTTPException(status.HTTP_409_CONFLICT, detail="at least one active administrator with role admin is required")
    if revoke:
        db.execute(update(m.AdminSession).where(m.AdminSession.administrator_id == a.id, m.AdminSession.revoked_at.is_(None))
                   .values(revoked_at=now()))
    a.updated_at = now()
    audit.record(db, action="administrator.update", actor=actor, request=request, target_type="administrator", target_id=a.id,
                 details=changes)
    db.commit()
    db.refresh(a)
    return admin_out(a)
