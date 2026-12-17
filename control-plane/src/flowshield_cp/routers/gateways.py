"""Gateway management (admin side): credentials, application assignment, instances."""

from datetime import datetime, timedelta

from fastapi import APIRouter, Depends, HTTPException, Request, status
from pydantic import BaseModel, Field
from sqlalchemy import delete, select
from sqlalchemy.exc import IntegrityError
from sqlalchemy.orm import Session

from .. import audit
from .. import models as m
from ..compiler import assemble
from ..db import get_db
from ..deps import ADMIN_ONLY, READ_ROLES, now, require
from ..security import GATEWAY_PREFIX, new_token, token_hash
from ..services import _active_fragments, gateway_snapshot
from ..settings import get_settings
from ..snapshot.validate import validate_document

router = APIRouter(prefix="/api/v1/gateways", tags=["gateways"])


class GatewayCreate(BaseModel):
    name: str = Field(pattern=m.GATEWAY_NAME_RE)
    description: str = Field("", max_length=2000)
    applications: list[str] = Field(default_factory=list, max_length=200)


class GatewayUpdate(BaseModel):
    description: str | None = Field(None, max_length=2000)
    is_enabled: bool | None = None


class InstanceOut(BaseModel):
    instance_id: str
    hostname: str
    gateway_version: str
    status: str
    online: bool
    active_revision: str
    config_source: str
    in_sync: bool
    last_error: str
    last_ack_revision: str | None
    last_ack_result: str | None
    last_ack_error: str | None
    last_ack_at: datetime | None
    registered_at: datetime
    last_seen_at: datetime


class GatewayOut(BaseModel):
    name: str
    description: str
    is_enabled: bool
    token_hint: str
    applications: list[str]
    published_revision: str | None
    instances: list[InstanceOut]
    created_at: datetime


class GatewayCreated(GatewayOut):
    token: str = Field(description="the gateway credential (FLOWSHIELD_CONTROL_PLANE_TOKEN); shown once, stored hashed")


def _get(db: Session, name: str, lock: bool = False) -> m.Gateway:
    q = select(m.Gateway).where(m.Gateway.name == name)
    gw = db.scalars(q.with_for_update() if lock else q).first()
    if gw is None:
        raise HTTPException(status.HTTP_404_NOT_FOUND, detail="gateway not found")
    return gw


def _out(db: Session, gw: m.Gateway, cls=GatewayOut, **extra) -> GatewayOut:
    apps = db.scalars(select(m.Application.name).join(m.GatewayApplication)
                      .where(m.GatewayApplication.gateway_id == gw.id).order_by(m.Application.name)).all()
    try:
        snap = gateway_snapshot(db, gw)
    except ValueError:
        snap = None
    rev = snap[1] if snap else None
    offline_after = timedelta(seconds=get_settings().gateway_offline_after_seconds)
    t = now()
    inst = db.scalars(select(m.GatewayInstance).where(m.GatewayInstance.gateway_id == gw.id)
                      .order_by(m.GatewayInstance.instance_id)).all()
    return cls(name=gw.name, description=gw.description, is_enabled=gw.is_enabled, token_hint=gw.token_hint,
               applications=list(apps), published_revision=rev, created_at=gw.created_at,
               instances=[InstanceOut(instance_id=i.instance_id, hostname=i.hostname, gateway_version=i.gateway_version,
                                      status=i.status, online=t - i.last_seen_at < offline_after,
                                      active_revision=i.active_revision, config_source=i.config_source,
                                      in_sync=rev is not None and i.active_revision == rev, last_error=i.last_error,
                                      last_ack_revision=i.last_ack_revision, last_ack_result=i.last_ack_result,
                                      last_ack_error=i.last_ack_error, last_ack_at=i.last_ack_at,
                                      registered_at=i.registered_at, last_seen_at=i.last_seen_at) for i in inst],
               **extra)


def _assign(db: Session, gw: m.Gateway, names: list[str]) -> None:
    apps = db.scalars(select(m.Application).where(m.Application.name.in_(names))).all() if names else []
    missing = sorted(set(names) - {a.name for a in apps})
    if missing:
        raise HTTPException(status.HTTP_422_UNPROCESSABLE_CONTENT, detail=f"unknown applications: {missing}")
    db.execute(delete(m.GatewayApplication).where(m.GatewayApplication.gateway_id == gw.id))
    for a in apps:
        db.add(m.GatewayApplication(gateway_id=gw.id, application_id=a.id))
    db.flush()
    # The combined snapshot must stay valid (e.g. at most one application without hostnames).
    frags = _active_fragments(db, gw.id)
    if frags:
        try:
            cfg = assemble([(n, f) for n, _, f in frags])
        except ValueError as e:
            raise HTTPException(status.HTTP_422_UNPROCESSABLE_CONTENT, detail=[str(e)]) from None
        _, errs = validate_document(cfg, allowed_upstream_hosts=get_settings().allowed_upstream_hosts)
        if errs:
            raise HTTPException(status.HTTP_422_UNPROCESSABLE_CONTENT, detail=errs)


@router.get("", response_model=list[GatewayOut], summary="List gateways with their instances and sync state")
def list_gateways(_=Depends(require(*READ_ROLES)), db: Session = Depends(get_db)):
    return [_out(db, g) for g in db.scalars(select(m.Gateway).order_by(m.Gateway.name))]


@router.post("", response_model=GatewayCreated, status_code=201, summary="Register a gateway and issue its credential")
def create_gateway(body: GatewayCreate, request: Request, actor=Depends(require(*ADMIN_ONLY)), db: Session = Depends(get_db)):
    tok = new_token(GATEWAY_PREFIX)
    gw = m.Gateway(name=body.name, description=body.description, token_hash=token_hash(tok), token_hint=tok[:8],
                   created_by_id=actor.id)
    db.add(gw)
    try:
        db.flush()
    except IntegrityError:
        db.rollback()
        raise HTTPException(status.HTTP_409_CONFLICT, detail="gateway name already exists") from None
    _assign(db, gw, body.applications)
    audit.record(db, action="gateway.create", actor=actor, request=request, target_type="gateway", target_id=gw.name,
                 details={"applications": body.applications})
    db.commit()
    return _out(db, gw, GatewayCreated, token=tok)


@router.get("/{name}", response_model=GatewayOut, summary="Get a gateway")
def get_gateway(name: str, _=Depends(require(*READ_ROLES)), db: Session = Depends(get_db)):
    return _out(db, _get(db, name))


@router.patch("/{name}", response_model=GatewayOut, summary="Update description or enable/disable the credential")
def update_gateway(name: str, body: GatewayUpdate, request: Request, actor=Depends(require(*ADMIN_ONLY)),
                   db: Session = Depends(get_db)):
    gw = _get(db, name, lock=True)
    changes = body.model_dump(exclude_none=True)
    for k, v in changes.items():
        setattr(gw, k, v)
    audit.record(db, action="gateway.update", actor=actor, request=request, target_type="gateway", target_id=name, details=changes)
    db.commit()
    return _out(db, gw)


@router.put("/{name}/applications", response_model=GatewayOut, summary="Set the applications this gateway serves")
def set_applications(name: str, applications: list[str], request: Request, actor=Depends(require(*ADMIN_ONLY)),
                     db: Session = Depends(get_db)):
    gw = _get(db, name, lock=True)
    _assign(db, gw, applications)
    audit.record(db, action="gateway.assign", actor=actor, request=request, target_type="gateway", target_id=name,
                 details={"applications": applications})
    db.commit()
    return _out(db, gw)


@router.post("/{name}/rotate-token", response_model=GatewayCreated, summary="Issue a new credential (the old one stops working)")
def rotate(name: str, request: Request, actor=Depends(require(*ADMIN_ONLY)), db: Session = Depends(get_db)):
    gw = _get(db, name, lock=True)
    tok = new_token(GATEWAY_PREFIX)
    gw.token_hash, gw.token_hint, gw.token_rotated_at = token_hash(tok), tok[:8], now()
    audit.record(db, action="gateway.rotate_token", actor=actor, request=request, target_type="gateway", target_id=name)
    db.commit()
    return _out(db, gw, GatewayCreated, token=tok)


@router.delete("/{name}", status_code=204, summary="Delete a gateway and its credential")
def delete_gateway(name: str, request: Request, actor=Depends(require(*ADMIN_ONLY)), db: Session = Depends(get_db)):
    gw = _get(db, name, lock=True)
    db.delete(gw)
    audit.record(db, action="gateway.delete", actor=actor, request=request, target_type="gateway", target_id=name)
    db.commit()


@router.get("/{name}/snapshot", summary="Preview the snapshot this gateway receives")
def preview(name: str, _=Depends(require(*READ_ROLES)), db: Session = Depends(get_db)):
    import json

    snap = gateway_snapshot(db, _get(db, name))
    if snap is None:
        raise HTTPException(status.HTTP_404_NOT_FOUND, detail="nothing published for this gateway")
    return json.loads(snap[0])
